package java

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"pi/internal/netx"
)

// RuntimeIndex lists the Java builds Mojang publishes for its own launcher,
// per platform and "component" (jre-legacy is Java 8, java-runtime-delta
// is 21 and so on). Each build is a list of files with SHA-1 hashes.
const RuntimeIndex = "https://piston-meta.mojang.com/v1/products/java-runtime/2ec0cc96c44e5a76b9c8b7c39df7210883d12871/all.json"

// Runtime is one Java build that can be installed.
type Runtime struct {
	Component string    // e.g. "java-runtime-delta"
	Platform  string    // e.g. "windows-x64"
	Version   string    // e.g. "21.0.13.1-1"
	Major     int       // e.g. 21
	Released  time.Time //
	manifest  netx.Job
}

type indexEntry struct {
	Availability struct{ Progress int } `json:"availability"`
	Manifest     struct {
		SHA1 string `json:"sha1"`
		Size int64  `json:"size"`
		URL  string `json:"url"`
	} `json:"manifest"`
	Version struct {
		Name     string    `json:"name"`
		Released time.Time `json:"released"`
	} `json:"version"`
}

// platforms lists the index keys for this machine, best first: Windows on
// ARM also runs x64 Java (Java 8 has no ARM build).
func platforms() []string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return []string{"windows-x64"}
	case "windows/arm64":
		return []string{"windows-arm64", "windows-x64"}
	case "windows/386":
		return []string{"windows-x86"}
	case "darwin/arm64":
		return []string{"mac-os-arm64", "mac-os"}
	case "darwin/amd64":
		return []string{"mac-os"}
	case "linux/amd64":
		return []string{"linux"}
	case "linux/386":
		return []string{"linux-i386"}
	}
	return nil
}

// Runtimes lists the newest installable build of every Java major version
// for this machine, newest major first.
func Runtimes(ctx context.Context) ([]Runtime, error) {
	var idx map[string]map[string][]indexEntry
	if err := netx.GetJSON(ctx, RuntimeIndex, nil, &idx); err != nil {
		return nil, err
	}
	return pickRuntimes(idx, platforms()), nil
}

func pickRuntimes(idx map[string]map[string][]indexEntry, plats []string) []Runtime {
	best := map[int]Runtime{}
	for pi, plat := range plats {
		for comp, list := range idx[plat] {
			// minecraft-java-exe is the old launcher; snapshots get the same
			// builds as their release component
			if comp == "minecraft-java-exe" || strings.HasSuffix(comp, "-snapshot") {
				continue
			}
			for _, e := range list {
				if e.Manifest.URL == "" || e.Availability.Progress < 100 {
					continue
				}
				r := Runtime{Component: comp, Platform: plat, Version: e.Version.Name, Major: runtimeMajor(e.Version.Name),
					Released: e.Version.Released, manifest: netx.Job{URL: e.Manifest.URL, SHA1: e.Manifest.SHA1, Size: e.Manifest.Size}}
				if r.Major == 0 {
					continue
				}
				cur, ok := best[r.Major]
				switch {
				case !ok:
				case pi > 0 && cur.Platform != plat:
					continue // the native platform has this major already
				case r.Released.Before(cur.Released):
					continue
				case r.Released.Equal(cur.Released) && r.Component < cur.Component:
					continue // same build twice (beta and gamma): take gamma, like Mojang's launcher
				}
				best[r.Major] = r
			}
		}
	}
	var out []Runtime
	for _, r := range best {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Major > out[j].Major })
	return out
}

// RuntimeFor returns the build for a Java major version.
func RuntimeFor(ctx context.Context, major int) (*Runtime, error) {
	list, err := Runtimes(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		if r.Major == major {
			return &r, nil
		}
	}
	return nil, fmt.Errorf("no Java %d download for this computer", major)
}

type runtimeManifest struct {
	Files map[string]struct {
		Type       string `json:"type"` // file, directory, link
		Executable bool   `json:"executable"`
		Target     string `json:"target"`
		Downloads  struct {
			Raw struct {
				SHA1 string `json:"sha1"`
				Size int64  `json:"size"`
				URL  string `json:"url"`
			} `json:"raw"`
		} `json:"downloads"`
	} `json:"files"`
}

// versionFile in an installed runtime holds the build's version; it is
// written last, so a folder without it is an unfinished install.
const versionFile = ".pi-version"

// Dir is where the runtime goes inside root.
func (r Runtime) Dir(root string) string { return filepath.Join(root, r.Component) }

// Installed reports whether this exact build is in root already.
func (r Runtime) Installed(root string) bool {
	v, err := os.ReadFile(filepath.Join(r.Dir(root), versionFile))
	return err == nil && strings.TrimSpace(string(v)) == r.Version && exists(r.Executable(root))
}

// Executable is the java binary of the installed runtime.
func (r Runtime) Executable(root string) string {
	if strings.HasPrefix(r.Platform, "mac-os") {
		return filepath.Join(r.Dir(root), "jre.bundle", "Contents", "Home", "bin", "java")
	}
	return filepath.Join(r.Dir(root), "bin", exeName())
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Install downloads the runtime into root/<component> and returns its java
// executable. A different build in that folder is replaced; an unfinished
// download of this one is resumed.
func (r Runtime) Install(ctx context.Context, root string, workers int, progress netx.Progress) (string, error) {
	dir := r.Dir(root)
	if r.Installed(root) {
		return r.Executable(root), nil
	}
	start := time.Now()
	slog.Info("installing java", "version", r.Version, "component", r.Component, "platform", r.Platform, "dir", dir)
	if v, err := os.ReadFile(filepath.Join(dir, versionFile)); err == nil && strings.TrimSpace(string(v)) != r.Version {
		// an older build: start over so no stale files are left behind
		if err := os.RemoveAll(dir); err != nil {
			return "", err
		}
	}
	data, err := netx.Request(ctx, "GET", r.manifest.URL, nil, nil)
	if err != nil {
		return "", err
	}
	if sum := sha1.Sum(data); r.manifest.SHA1 != "" && !strings.EqualFold(hex.EncodeToString(sum[:]), r.manifest.SHA1) {
		return "", errors.New("java runtime manifest: sha1 mismatch")
	}
	var m runtimeManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return "", err
	}
	var jobs []netx.Job
	var execs, links []string
	for name, f := range m.Files {
		p, err := within(dir, name)
		if err != nil {
			return "", err
		}
		switch f.Type {
		case "directory":
			if err := os.MkdirAll(p, 0o755); err != nil {
				return "", err
			}
		case "file":
			raw := f.Downloads.Raw
			jobs = append(jobs, netx.Job{URL: raw.URL, Path: p, SHA1: raw.SHA1, Size: raw.Size})
			if f.Executable {
				execs = append(execs, p)
			}
		case "link":
			links = append(links, name+"\x00"+f.Target)
		}
	}
	if err := netx.DownloadAll(ctx, jobs, workers, progress); err != nil {
		return "", err
	}
	for _, p := range execs {
		os.Chmod(p, 0o755)
	}
	for _, l := range links { // only the macOS and Linux builds have links
		name, target, _ := strings.Cut(l, "\x00")
		p, _ := within(dir, name)
		if _, err := within(dir, filepath.Join(filepath.Dir(name), target)); err != nil {
			return "", err
		}
		os.Remove(p)
		if err := os.Symlink(target, p); err != nil {
			return "", err
		}
	}
	exe := r.Executable(root)
	if !exists(exe) {
		return "", fmt.Errorf("java runtime %s has no %s", r.Version, exe)
	}
	if err := os.WriteFile(filepath.Join(dir, versionFile), []byte(r.Version), 0o644); err != nil {
		return "", err
	}
	slog.Info("java installed", "version", r.Version, "files", len(jobs), "took", time.Since(start).Round(time.Millisecond))
	return exe, nil
}

// within joins a manifest path to dir, refusing paths that leave it.
func within(dir, name string) (string, error) {
	p := filepath.Join(dir, filepath.FromSlash(name))
	if rel, err := filepath.Rel(dir, p); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(name) {
		return "", fmt.Errorf("java runtime: bad path %q", name)
	}
	return p, nil
}

// runtimeMajor reads the major version from a build name such as
// "21.0.13.1-1" or "8u51-cacert462b08".
func runtimeMajor(name string) int {
	n := 0
	for _, c := range name {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	if n == 1 { // 1.8.0_x
		return MajorOf(name)
	}
	return n
}
