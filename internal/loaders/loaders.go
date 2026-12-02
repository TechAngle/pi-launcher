// Package loaders installs mod loaders (Fabric, Quilt, Forge, NeoForge) on top
// of a vanilla version inside a mojang.Dirs runtime folder.
package loaders

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"pi/internal/java"
	"pi/internal/mojang"
	"pi/internal/netx"
)

const (
	Vanilla  = "vanilla"
	Fabric   = "fabric"
	Quilt    = "quilt"
	Forge    = "forge"
	NeoForge = "neoforge"
)

var All = []string{Vanilla, Fabric, Quilt, Forge, NeoForge}

// DisplayName returns a pretty name.
func DisplayName(l string) string {
	switch l {
	case Fabric:
		return "Fabric"
	case Quilt:
		return "Quilt"
	case Forge:
		return "Forge"
	case NeoForge:
		return "NeoForge"
	default:
		return "Vanilla"
	}
}

// Versions lists loader versions compatible with a minecraft version (newest first).
func Versions(ctx context.Context, loader, mc string) ([]string, error) {
	switch loader {
	case Fabric:
		return fabricLike(ctx, "https://meta.fabricmc.net/v2/versions/loader/"+url.PathEscape(mc))
	case Quilt:
		return fabricLike(ctx, "https://meta.quiltmc.org/v3/versions/loader/"+url.PathEscape(mc))
	case Forge:
		vs, err := mavenVersions(ctx, "https://maven.minecraftforge.net/net/minecraftforge/forge/maven-metadata.xml")
		if err != nil {
			return nil, err
		}
		var out []string
		for _, v := range vs {
			if strings.HasPrefix(v, mc+"-") {
				out = append(out, strings.TrimPrefix(v, mc+"-"))
			}
		}
		reverse(out)
		return out, nil
	case NeoForge:
		vs, err := mavenVersions(ctx, "https://maven.neoforged.net/releases/net/neoforged/neoforge/maven-metadata.xml")
		if err != nil {
			return nil, err
		}
		prefix := neoPrefix(mc)
		var out []string
		for _, v := range vs {
			if strings.HasPrefix(v, prefix) {
				out = append(out, v)
			}
		}
		reverse(out)
		return out, nil
	}
	return nil, nil
}

// neoPrefix maps "1.21.1" -> "21.1.", "1.20" -> "20.0.", "26.1" -> "26.1.".
func neoPrefix(mc string) string {
	parts := strings.Split(mc, ".")
	if len(parts) >= 2 && parts[0] == "1" {
		minor := "0"
		if len(parts) > 2 {
			minor = parts[2]
		}
		return parts[1] + "." + minor + "."
	}
	return mc + "."
}

func reverse(s []string) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

func fabricLike(ctx context.Context, u string) ([]string, error) {
	var list []struct {
		Loader struct {
			Version string `json:"version"`
			Stable  *bool  `json:"stable"`
		} `json:"loader"`
	}
	if err := netx.GetJSON(ctx, u, nil, &list); err != nil {
		return nil, err
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Loader.Version)
	}
	return out, nil
}

func mavenVersions(ctx context.Context, u string) ([]string, error) {
	data, err := netx.Request(ctx, "GET", u, nil, nil)
	if err != nil {
		return nil, err
	}
	var meta struct {
		Versioning struct {
			Versions []string `xml:"versions>version"`
		} `xml:"versioning"`
	}
	if err := xml.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return meta.Versioning.Versions, nil
}

// Install installs the loader and returns the version id to launch.
func Install(ctx context.Context, d mojang.Dirs, m *mojang.Manifest, loader, mc, loaderVersion, javaPath string, log func(string)) (string, error) {
	if log == nil {
		log = func(string) {}
	}
	if err := d.EnsureVanillaJSON(ctx, m, mc); err != nil {
		return "", err
	}
	switch loader {
	case "", Vanilla:
		return mc, nil
	case Fabric, Quilt:
		if loaderVersion == "" {
			vs, err := Versions(ctx, loader, mc)
			if err != nil || len(vs) == 0 {
				return "", fmt.Errorf("no %s loader for %s: %v", loader, mc, err)
			}
			loaderVersion = vs[0]
		}
		base := "https://meta.fabricmc.net/v2/versions/loader/"
		if loader == Quilt {
			base = "https://meta.quiltmc.org/v3/versions/loader/"
		}
		u := base + url.PathEscape(mc) + "/" + url.PathEscape(loaderVersion) + "/profile/json"
		raw, err := netx.Request(ctx, "GET", u, nil, nil)
		if err != nil {
			return "", err
		}
		var v struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return "", err
		}
		log(fmt.Sprintf("Installed %s %s profile %s", DisplayName(loader), loaderVersion, v.ID))
		return v.ID, d.WriteVersion(v.ID, raw)
	case Forge, NeoForge:
		return installForgeLike(ctx, d, loader, mc, loaderVersion, javaPath, log)
	}
	return "", fmt.Errorf("unknown loader %q", loader)
}

func installForgeLike(ctx context.Context, d mojang.Dirs, loader, mc, ver, javaPath string, log func(string)) (string, error) {
	if ver == "" {
		vs, err := Versions(ctx, loader, mc)
		if err != nil || len(vs) == 0 {
			return "", fmt.Errorf("no %s versions for %s: %v", loader, mc, err)
		}
		ver = vs[0]
	}
	if javaPath == "" {
		return "", fmt.Errorf("%s installer needs Java: scan for Java first", DisplayName(loader))
	}
	var installerURL string
	if loader == Forge {
		full := mc + "-" + ver
		installerURL = fmt.Sprintf("https://maven.minecraftforge.net/net/minecraftforge/forge/%s/forge-%s-installer.jar", full, full)
	} else {
		installerURL = fmt.Sprintf("https://maven.neoforged.net/releases/net/neoforged/neoforge/%s/neoforge-%s-installer.jar", ver, ver)
	}
	tmpDir, err := os.MkdirTemp("", "pi-installer-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)
	installer := filepath.Join(tmpDir, "installer.jar")
	log("Downloading " + installerURL)
	if err := netx.Download(ctx, netx.Job{URL: installerURL, Path: installer}); err != nil {
		return "", err
	}
	// the installer insists on a launcher_profiles.json in the target dir
	os.MkdirAll(d.Root, 0o755)
	lp := filepath.Join(d.Root, "launcher_profiles.json")
	if _, err := os.Stat(lp); err != nil {
		os.WriteFile(lp, []byte(`{"profiles":{},"selectedProfile":"","clientToken":"","authenticationDatabase":{}}`), 0o644)
	}
	before := listVersions(d)
	cmd := exec.CommandContext(ctx, javaPath, "-jar", installer, "--installClient", d.Root)
	cmd.Dir = tmpDir
	java.Hide(cmd)
	out, err := cmd.CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			log(s)
		}
	}
	if err != nil {
		return "", fmt.Errorf("%s installer failed: %w", DisplayName(loader), err)
	}
	after := listVersions(d)
	var created []string
	for id := range after {
		if !before[id] {
			created = append(created, id)
		}
	}
	sort.Strings(created)
	// pick the most likely id
	guesses := []string{
		mc + "-forge-" + ver, "neoforge-" + ver, mc + "-forge" + mc + "-" + ver, "forge-" + ver,
	}
	for _, g := range guesses {
		if after[g] {
			return g, nil
		}
	}
	for _, id := range created {
		if strings.Contains(strings.ToLower(id), loader) {
			return id, nil
		}
	}
	if len(created) > 0 {
		return created[0], nil
	}
	return "", fmt.Errorf("%s installer finished but no version was created", DisplayName(loader))
}

func listVersions(d mojang.Dirs) map[string]bool {
	out := map[string]bool{}
	ents, _ := os.ReadDir(d.Versions())
	for _, e := range ents {
		if e.IsDir() {
			if _, err := os.Stat(d.VersionJSON(e.Name())); err == nil {
				out[e.Name()] = true
			}
		}
	}
	return out
}

// FromDependency parses loader names used by modpack formats.
// Modrinth: "fabric-loader", "quilt-loader", "forge", "neoforge".
// CurseForge: "forge-47.2.0", "fabric-0.15.0", "neoforge-21.1.1".
func FromDependency(key string) string {
	k := strings.ToLower(key)
	switch {
	case strings.HasPrefix(k, "fabric"):
		return Fabric
	case strings.HasPrefix(k, "quilt"):
		return Quilt
	case strings.HasPrefix(k, "neoforge"):
		return NeoForge
	case strings.HasPrefix(k, "forge"):
		return Forge
	}
	return Vanilla
}
