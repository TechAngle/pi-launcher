// Package mojang understands Mojang's version manifest / version JSON format
// (also used by Fabric, Quilt, Forge and NeoForge profiles) and can install
// and build launch commands for any such version.
package mojang

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"pi/internal/netx"
)

const ManifestURL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"

type ManifestEntry struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	URL         string    `json:"url"`
	SHA1        string    `json:"sha1"`
	ReleaseTime time.Time `json:"releaseTime"`
}

type Manifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []ManifestEntry `json:"versions"`
}

// FetchManifest downloads the version manifest, caching it in cacheDir.
func FetchManifest(ctx context.Context, cacheDir string) (*Manifest, error) {
	var m Manifest
	cache := filepath.Join(cacheDir, "version_manifest_v2.json")
	err := netx.GetJSON(ctx, ManifestURL, nil, &m)
	if err == nil {
		if data, e := json.Marshal(&m); e == nil {
			os.MkdirAll(cacheDir, 0o755)
			os.WriteFile(cache, data, 0o644)
		}
		return &m, nil
	}
	if data, e := os.ReadFile(cache); e == nil && json.Unmarshal(data, &m) == nil {
		return &m, nil
	}
	return nil, err
}

func (m *Manifest) Find(id string) *ManifestEntry {
	for i := range m.Versions {
		if m.Versions[i].ID == id {
			return &m.Versions[i]
		}
	}
	return nil
}

type Artifact struct {
	Path string `json:"path,omitempty"`
	SHA1 string `json:"sha1,omitempty"`
	Size int64  `json:"size,omitempty"`
	URL  string `json:"url,omitempty"`
}

type OSRule struct {
	Name    string `json:"name,omitempty"`
	Arch    string `json:"arch,omitempty"`
	Version string `json:"version,omitempty"`
}

type Rule struct {
	Action   string          `json:"action"`
	OS       *OSRule         `json:"os,omitempty"`
	Features map[string]bool `json:"features,omitempty"`
}

type Library struct {
	Name      string `json:"name"`
	URL       string `json:"url,omitempty"` // maven repository base (fabric/quilt style)
	SHA1      string `json:"sha1,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Downloads *struct {
		Artifact    *Artifact           `json:"artifact,omitempty"`
		Classifiers map[string]Artifact `json:"classifiers,omitempty"`
	} `json:"downloads,omitempty"`
	Natives map[string]string `json:"natives,omitempty"`
	Rules   []Rule            `json:"rules,omitempty"`
	Extract *struct {
		Exclude []string `json:"exclude,omitempty"`
	} `json:"extract,omitempty"`
}

// Argument is either a plain string or a conditional {rules, value}.
type Argument struct {
	Rules  []Rule
	Values []string
}

func (a *Argument) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		a.Values = []string{s}
		return nil
	}
	var obj struct {
		Rules []Rule          `json:"rules"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	a.Rules = obj.Rules
	if json.Unmarshal(obj.Value, &s) == nil {
		a.Values = []string{s}
		return nil
	}
	return json.Unmarshal(obj.Value, &a.Values)
}

func (a Argument) MarshalJSON() ([]byte, error) {
	if len(a.Rules) == 0 && len(a.Values) == 1 {
		return json.Marshal(a.Values[0])
	}
	return json.Marshal(map[string]any{"rules": a.Rules, "value": a.Values})
}

type Version struct {
	ID                 string `json:"id"`
	InheritsFrom       string `json:"inheritsFrom,omitempty"`
	Type               string `json:"type,omitempty"`
	MainClass          string `json:"mainClass,omitempty"`
	MinecraftArguments string `json:"minecraftArguments,omitempty"`
	Arguments          *struct {
		Game []Argument `json:"game,omitempty"`
		JVM  []Argument `json:"jvm,omitempty"`
	} `json:"arguments,omitempty"`
	AssetIndex *struct {
		ID        string `json:"id"`
		SHA1      string `json:"sha1"`
		Size      int64  `json:"size"`
		TotalSize int64  `json:"totalSize"`
		URL       string `json:"url"`
	} `json:"assetIndex,omitempty"`
	Assets      string              `json:"assets,omitempty"`
	Downloads   map[string]Artifact `json:"downloads,omitempty"`
	Libraries   []Library           `json:"libraries,omitempty"`
	JavaVersion *struct {
		Component    string `json:"component"`
		MajorVersion int    `json:"majorVersion"`
	} `json:"javaVersion,omitempty"`
	// Jar is used by some old modded profiles to point to another version's jar.
	Jar string `json:"jar,omitempty"`
}

// Dirs groups the directories that hold the shared game runtime files.
type Dirs struct {
	Root string // contains versions/, libraries/, assets/
}

func (d Dirs) Versions() string  { return filepath.Join(d.Root, "versions") }
func (d Dirs) Libraries() string { return filepath.Join(d.Root, "libraries") }
func (d Dirs) Assets() string    { return filepath.Join(d.Root, "assets") }
func (d Dirs) VersionJSON(id string) string {
	return filepath.Join(d.Versions(), id, id+".json")
}
func (d Dirs) VersionJar(id string) string {
	return filepath.Join(d.Versions(), id, id+".jar")
}

// ReadVersion reads a version JSON from the versions dir.
func (d Dirs) ReadVersion(id string) (*Version, error) {
	data, err := os.ReadFile(d.VersionJSON(id))
	if err != nil {
		return nil, err
	}
	var v Version
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("parse %s: %w", id, err)
	}
	return &v, nil
}

// WriteVersion stores a raw version JSON.
func (d Dirs) WriteVersion(id string, raw []byte) error {
	p := d.VersionJSON(id)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o644)
}

// Resolve reads a version and merges all of its parents (inheritsFrom).
func (d Dirs) Resolve(id string) (*Version, error) {
	v, err := d.ReadVersion(id)
	if err != nil {
		return nil, err
	}
	depth := 0
	for v.InheritsFrom != "" {
		depth++
		if depth > 8 {
			return nil, fmt.Errorf("inheritsFrom chain too deep for %s", id)
		}
		parent, err := d.ReadVersion(v.InheritsFrom)
		if err != nil {
			return nil, fmt.Errorf("parent of %s: %w", v.ID, err)
		}
		v = merge(parent, v)
	}
	return v, nil
}

func merge(parent, child *Version) *Version {
	out := *parent
	out.ID = child.ID
	out.InheritsFrom = parent.InheritsFrom
	if child.Type != "" {
		out.Type = child.Type
	}
	if child.MainClass != "" {
		out.MainClass = child.MainClass
	}
	if child.MinecraftArguments != "" {
		out.MinecraftArguments = child.MinecraftArguments
	}
	if child.AssetIndex != nil {
		out.AssetIndex = child.AssetIndex
	}
	if child.Assets != "" {
		out.Assets = child.Assets
	}
	if child.JavaVersion != nil {
		out.JavaVersion = child.JavaVersion
	}
	if len(child.Downloads) > 0 {
		out.Downloads = child.Downloads
	}
	if child.Jar != "" {
		out.Jar = child.Jar
	} else if out.Jar == "" {
		out.Jar = parent.ID
	}
	// child libraries take precedence over parent libraries with the same group:artifact(:classifier)
	seen := map[string]bool{}
	var libs []Library
	for _, l := range child.Libraries {
		seen[libKey(l.Name)] = true
		libs = append(libs, l)
	}
	for _, l := range parent.Libraries {
		if seen[libKey(l.Name)] {
			continue
		}
		libs = append(libs, l)
	}
	out.Libraries = libs
	if child.Arguments != nil {
		if out.Arguments == nil {
			out.Arguments = child.Arguments
		} else {
			args := *out.Arguments
			args.Game = append(append([]Argument{}, args.Game...), child.Arguments.Game...)
			args.JVM = append(append([]Argument{}, args.JVM...), child.Arguments.JVM...)
			out.Arguments = &args
		}
	}
	return &out
}

// libKey returns group:artifact[:classifier] (without version).
func libKey(name string) string {
	parts := strings.Split(strings.SplitN(name, "@", 2)[0], ":")
	if len(parts) < 3 {
		return name
	}
	key := parts[0] + ":" + parts[1]
	if len(parts) > 3 {
		key += ":" + parts[3]
	}
	return key
}

// MavenPath converts group:artifact:version[:classifier][@ext] to a relative path.
func MavenPath(name string) string {
	ext := "jar"
	if i := strings.Index(name, "@"); i >= 0 {
		ext = name[i+1:]
		name = name[:i]
	}
	parts := strings.Split(name, ":")
	if len(parts) < 3 {
		return name
	}
	group, artifact, ver := parts[0], parts[1], parts[2]
	file := artifact + "-" + ver
	if len(parts) > 3 {
		file += "-" + parts[3]
	}
	file += "." + ext
	return filepath.ToSlash(filepath.Join(strings.ReplaceAll(group, ".", "/"), artifact, ver, file))
}

// ---- rules ----

func osName() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "osx"
	default:
		return "linux"
	}
}

func osArch() string {
	switch runtime.GOARCH {
	case "386":
		return "x86"
	case "arm64":
		return "arm64"
	default:
		return "x86_64"
	}
}

// Features passed to argument rules.
type Features map[string]bool

func rulesAllow(rules []Rule, feats Features) bool {
	if len(rules) == 0 {
		return true
	}
	allowed := false
	for _, r := range rules {
		match := true
		if r.OS != nil {
			if r.OS.Name != "" && r.OS.Name != osName() {
				match = false
			}
			if r.OS.Arch != "" && r.OS.Arch != osArch() && !(r.OS.Arch == "x86" && runtime.GOARCH == "386") {
				match = false
			}
		}
		for f, want := range r.Features {
			if feats[f] != want {
				match = false
			}
		}
		if match {
			allowed = r.Action == "allow"
		}
	}
	return allowed
}

// nativeClassifier returns the classifier for legacy "natives" libraries, or "".
func (l Library) nativeClassifier() string {
	if l.Natives == nil {
		return ""
	}
	c := l.Natives[osName()]
	bits := "64"
	if runtime.GOARCH == "386" {
		bits = "32"
	}
	return strings.ReplaceAll(c, "${arch}", bits)
}
