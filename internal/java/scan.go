// Package java finds Java installations on the machine, similar to what Prism
// Launcher does: it looks at JAVA_HOME, PATH, the Windows registry, well known
// vendor install folders, Minecraft launcher runtimes and other launchers'
// managed runtimes, then probes each candidate to learn its version and arch.
package java

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Install is a probed java installation.
type Install struct {
	Path    string `json:"path"` // java executable
	Version string `json:"version"`
	Major   int    `json:"major"`
	Arch    string `json:"arch"`
	Vendor  string `json:"vendor"`
	Source  string `json:"source"`
	Home    string `json:"home,omitempty"`
}

func (i Install) Is64() bool {
	return strings.Contains(i.Arch, "64")
}

func exeName() string {
	if runtime.GOOS == "windows" {
		return "java.exe"
	}
	return "java"
}

type candidate struct {
	path   string
	source string
}

// Scan finds and probes java installations. extraRoots are additional
// directories to search (e.g. the launcher's own runtime folder).
func Scan(ctx context.Context, extraRoots ...string) []Install {
	cands := candidates(extraRoots)

	// de-duplicate
	uniq := map[string]candidate{}
	var order []string
	for _, c := range cands {
		p := c.path
		if rp, err := filepath.EvalSymlinks(p); err == nil {
			p = rp
		}
		p, _ = filepath.Abs(p)
		key := p
		if runtime.GOOS == "windows" {
			key = strings.ToLower(p)
		}
		if _, ok := uniq[key]; ok {
			continue
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			continue
		}
		uniq[key] = candidate{p, c.source}
		order = append(order, key)
	}

	results := make([]*Install, len(order))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i, k := range order {
		wg.Add(1)
		go func(i int, c candidate) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if in, err := Probe(ctx, c.path); err == nil {
				in.Source = c.source
				results[i] = in
			}
		}(i, uniq[k])
	}
	wg.Wait()
	// several paths (PATH shims, javapath wrappers, symlinks) can point to the
	// same runtime: keep one entry per java.home, preferring its own bin/java
	var out []Install
	byHome := map[string]int{}
	for _, r := range results {
		if r == nil {
			continue
		}
		in := *r
		if in.Home != "" {
			real := filepath.Join(in.Home, "bin", exeName())
			if _, err := os.Stat(real); err == nil {
				in.Path = real
			}
		}
		key := strings.ToLower(filepath.Clean(in.Home))
		if in.Home == "" {
			key = strings.ToLower(in.Path)
		}
		if i, ok := byHome[key]; ok {
			if strings.HasPrefix(out[i].Source, "PATH") && !strings.HasPrefix(in.Source, "PATH") {
				out[i].Source = in.Source
			}
			continue
		}
		byHome[key] = len(out)
		out = append(out, in)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Major != out[b].Major {
			return out[a].Major > out[b].Major
		}
		return out[a].Path < out[b].Path
	})
	return out
}

// Probe runs the java binary and parses its system properties.
func Probe(ctx context.Context, path string) (*Install, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-XshowSettings:properties", "-version")
	hideWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil && buf.Len() == 0 {
		return nil, err
	}
	in := &Install{Path: path}
	sc := bufio.NewScanner(&buf)
	firstLine := ""
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if k, v, ok := strings.Cut(line, " = "); ok {
			switch strings.TrimSpace(k) {
			case "java.version":
				in.Version = v
			case "os.arch":
				in.Arch = v
			case "java.vendor":
				in.Vendor = v
			case "java.home":
				in.Home = v
			}
		} else if firstLine == "" && (strings.Contains(line, "version \"")) {
			firstLine = line
		}
	}
	if in.Version == "" && firstLine != "" {
		if i := strings.Index(firstLine, "\""); i >= 0 {
			rest := firstLine[i+1:]
			if j := strings.Index(rest, "\""); j >= 0 {
				in.Version = rest[:j]
			}
		}
	}
	if in.Version == "" {
		return nil, os.ErrInvalid
	}
	in.Major = MajorOf(in.Version)
	if in.Arch == "" {
		in.Arch = "unknown"
	}
	return in, nil
}

// MajorOf converts "1.8.0_392" -> 8, "17.0.9" -> 17, "21" -> 21.
func MajorOf(v string) int {
	v = strings.TrimSpace(v)
	parts := strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '_' || r == '-' || r == '+' })
	if len(parts) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(parts[0])
	if n == 1 && len(parts) > 1 {
		n, _ = strconv.Atoi(parts[1])
	}
	return n
}

// Pick chooses the best install for the required major version: exact match
// first, then the closest newer 64-bit one, then anything newer.
func Pick(installs []Install, required int) *Install {
	var best *Install
	score := func(i Install) int {
		s := 0
		if i.Major == required {
			s += 1000
		} else if i.Major > required {
			// java 8 era versions (<1.17) often break with very new java
			if required <= 8 {
				return -1
			}
			s += 500 - (i.Major - required)
		} else {
			return -1
		}
		if i.Is64() {
			s += 50
		}
		return s
	}
	bestScore := -1
	for k := range installs {
		if s := score(installs[k]); s > bestScore {
			bestScore = s
			best = &installs[k]
		}
	}
	return best
}

func addBinIn(list *[]candidate, home, source string) {
	if home == "" {
		return
	}
	*list = append(*list, candidate{filepath.Join(home, "bin", exeName()), source})
	if runtime.GOOS == "darwin" {
		*list = append(*list, candidate{filepath.Join(home, "Contents", "Home", "bin", exeName()), source})
	}
}

// findJavaUnder walks root (bounded depth) looking for bin/java executables.
func findJavaUnder(list *[]candidate, root, source string, maxDepth int) {
	root = filepath.Clean(root)
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return
	}
	base := strings.Count(root, string(os.PathSeparator))
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			depth := strings.Count(p, string(os.PathSeparator)) - base
			if depth > maxDepth {
				return filepath.SkipDir
			}
			name := strings.ToLower(d.Name())
			// skip big irrelevant trees
			if name == "lib" || name == "legal" || name == "include" || name == "jmods" || name == "man" || name == "conf" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(d.Name(), exeName()) && strings.EqualFold(filepath.Base(filepath.Dir(p)), "bin") {
			*list = append(*list, candidate{p, source})
		}
		return nil
	})
}

func candidates(extra []string) []candidate {
	var list []candidate
	addBinIn(&list, os.Getenv("JAVA_HOME"), "JAVA_HOME")
	addBinIn(&list, os.Getenv("JDK_HOME"), "JDK_HOME")
	addBinIn(&list, os.Getenv("JRE_HOME"), "JRE_HOME")
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		p := filepath.Join(dir, exeName())
		if _, err := os.Stat(p); err == nil {
			list = append(list, candidate{p, "PATH"})
		}
	}
	for _, r := range extra {
		findJavaUnder(&list, r, "PI Launcher", 6)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		list = append(list, registryCandidates()...)
		var pf []string
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
			if v := os.Getenv(env); v != "" {
				pf = append(pf, v)
			}
		}
		vendors := []string{"Java", "Eclipse Adoptium", "Eclipse Foundation", "AdoptOpenJDK", "Zulu", "Azul",
			"Microsoft", "BellSoft", "Amazon Corretto", "Semeru", "IBM", "ojdkbuild", "RedHat", "Liberica",
			"SapMachine", "GraalVM", "Oracle", "Temurin", "Dragonwell"}
		for _, p := range pf {
			for _, v := range vendors {
				findJavaUnder(&list, filepath.Join(p, v), v, 3)
			}
			// official Minecraft launcher runtimes
			findJavaUnder(&list, filepath.Join(p, "Minecraft Launcher", "runtime"), "Minecraft Launcher", 6)
			findJavaUnder(&list, filepath.Join(p, "Minecraft", "runtime"), "Minecraft Launcher", 6)
		}
		appdata := os.Getenv("APPDATA")
		local := os.Getenv("LOCALAPPDATA")
		findJavaUnder(&list, filepath.Join(appdata, ".minecraft", "runtime"), "Minecraft Launcher", 6)
		findJavaUnder(&list, filepath.Join(local, "Packages", "Microsoft.4297127D64EC6_8wekyb3d8bbwe", "LocalCache", "Local", "runtime"), "Minecraft (Store)", 6)
		findJavaUnder(&list, filepath.Join(appdata, "PrismLauncher", "java"), "Prism Launcher", 4)
		findJavaUnder(&list, filepath.Join(appdata, "PolyMC", "java"), "PolyMC", 4)
		findJavaUnder(&list, filepath.Join(appdata, ".tlauncher", "jvms"), "TLauncher", 4)
		findJavaUnder(&list, filepath.Join(appdata, ".minecraft", "jvms"), "TLauncher", 4)
		findJavaUnder(&list, filepath.Join(appdata, "ATLauncher", "runtimes"), "ATLauncher", 4)
		findJavaUnder(&list, filepath.Join(local, "Programs", "Eclipse Adoptium"), "Eclipse Adoptium", 3)
		findJavaUnder(&list, filepath.Join(home, "scoop", "apps"), "Scoop", 4)
		findJavaUnder(&list, filepath.Join(home, ".jdks"), "IntelliJ", 3)
		findJavaUnder(&list, filepath.Join(home, ".gradle", "jdks"), "Gradle", 3)
	case "darwin":
		findJavaUnder(&list, "/Library/Java/JavaVirtualMachines", "System", 5)
		findJavaUnder(&list, "/System/Library/Java/JavaVirtualMachines", "System", 5)
		findJavaUnder(&list, filepath.Join(home, "Library", "Java", "JavaVirtualMachines"), "User", 5)
		findJavaUnder(&list, "/opt/homebrew/opt", "Homebrew", 5)
		findJavaUnder(&list, "/usr/local/opt", "Homebrew", 5)
		findJavaUnder(&list, filepath.Join(home, "Library", "Application Support", "minecraft", "runtime"), "Minecraft Launcher", 7)
		findJavaUnder(&list, filepath.Join(home, "Library", "Application Support", "PrismLauncher", "java"), "Prism Launcher", 5)
		findJavaUnder(&list, filepath.Join(home, ".sdkman", "candidates", "java"), "SDKMAN", 3)
		findJavaUnder(&list, filepath.Join(home, ".jdks"), "IntelliJ", 3)
	default:
		for _, d := range []string{"/usr/lib/jvm", "/usr/lib64/jvm", "/usr/lib32/jvm", "/usr/java", "/opt/java", "/opt/jdk", "/opt/jdks", "/app/jdk", "/usr/local/java"} {
			findJavaUnder(&list, d, "System", 3)
		}
		findJavaUnder(&list, "/opt", "System", 3)
		findJavaUnder(&list, filepath.Join(home, ".sdkman", "candidates", "java"), "SDKMAN", 3)
		findJavaUnder(&list, filepath.Join(home, ".jdks"), "IntelliJ", 3)
		findJavaUnder(&list, filepath.Join(home, ".minecraft", "runtime"), "Minecraft Launcher", 6)
		findJavaUnder(&list, filepath.Join(home, ".local", "share", "PrismLauncher", "java"), "Prism Launcher", 4)
		findJavaUnder(&list, filepath.Join(home, ".var", "app", "org.prismlauncher.PrismLauncher", "data", "PrismLauncher", "java"), "Prism Launcher (Flatpak)", 4)
	}
	return list
}
