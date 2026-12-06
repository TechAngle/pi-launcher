// Package instance manages launcher instances.
//
// There are two formats which are fixed at creation time:
//
//   - full:     the instance folder contains its own versions/, libraries/ and
//     assets/ — a completely standalone copy of the version.
//   - instance: only the game files (mods, configs, saves…) live in the
//     instance folder; the version runtime is shared in <root>/shared.
package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"pi/internal/config"
	"pi/internal/mojang"
)

const (
	FormatFull     = "full"
	FormatInstance = "instance"
)

const (
	SourceManual     = "manual"
	SourceModrinth   = "modrinth"
	SourceCurseForge = "curseforge"
)

// ManagedFile is a file installed from a mod platform, tracked for updates.
type ManagedFile struct {
	Path      string `json:"path"` // relative to game dir
	Source    string `json:"source"`
	ProjectID string `json:"projectId"`
	VersionID string `json:"versionId"`
	Title     string `json:"title,omitempty"`
	// FromPack is true when the file came from the modpack (removed on pack update).
	FromPack bool `json:"fromPack,omitempty"`
}

type Instance struct {
	Name          string `json:"name"`
	Format        string `json:"format"`
	MCVersion     string `json:"mcVersion"`
	Loader        string `json:"loader"`
	LoaderVersion string `json:"loaderVersion"`
	// VersionID is the id inside versions/ that gets launched (e.g. fabric-loader-0.15-1.20.1).
	VersionID string `json:"versionId"`

	Source        string `json:"source"`
	PackProjectID string `json:"packProjectId,omitempty"`
	PackVersionID string `json:"packVersionId,omitempty"`
	PackVersion   string `json:"packVersionName,omitempty"`
	CheckUpdates  bool   `json:"checkUpdates"`

	// Group is the ID of a config.Group ("" = ungrouped).
	Group string `json:"group,omitempty"`

	JavaPath    string `json:"javaPath,omitempty"`
	MaxMemoryMB int    `json:"maxMemoryMB,omitempty"`
	JVMArgs     string `json:"jvmArgs,omitempty"`
	// NoSkins turns the launcher's skins off for this instance.
	NoSkins bool `json:"noSkins,omitempty"`

	Files []ManagedFile `json:"files,omitempty"`

	Created    time.Time `json:"created"`
	LastPlayed time.Time `json:"lastPlayed,omitempty"`
	Installed  bool      `json:"installed"`

	dir string
}

var badChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// SafeName converts a display name to a folder name.
func SafeName(name string) string {
	s := strings.TrimSpace(badChars.ReplaceAllString(name, "_"))
	s = strings.TrimRight(s, ". ")
	if s == "" {
		s = "instance"
	}
	return s
}

func (i *Instance) Dir() string     { return i.dir }
func (i *Instance) GameDir() string { return filepath.Join(i.dir, "minecraft") }
func (i *Instance) ModsDir() string { return filepath.Join(i.GameDir(), "mods") }
func (i *Instance) LogsDir() string { return filepath.Join(config.LogsDir(), filepath.Base(i.dir)) }

// Runtime returns the directories holding versions/libraries/assets for this instance.
func (i *Instance) Runtime() mojang.Dirs {
	if i.Format == FormatFull {
		return mojang.Dirs{Root: i.dir}
	}
	return mojang.Dirs{Root: config.SharedDir()}
}

// NativesDir is per instance so that two shared-runtime instances don't clash.
func (i *Instance) NativesDir() string { return filepath.Join(i.dir, "natives") }

func (i *Instance) Save() error {
	if err := i.save(); err != nil {
		slog.Warn("can't save instance", "instance", i.Name, "dir", i.dir, "err", err)
		return err
	}
	return nil
}

func (i *Instance) save() error {
	if err := os.MkdirAll(i.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(i.dir, "instance.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(i.dir, "instance.json"))
}

// LoaderLabel is a short description such as "Fabric 0.15.11".
func (i *Instance) LoaderLabel() string {
	switch i.Loader {
	case "", "vanilla":
		return "Vanilla"
	}
	l := strings.ToUpper(i.Loader[:1]) + i.Loader[1:]
	if i.Loader == "neoforge" {
		l = "NeoForge"
	}
	if i.LoaderVersion != "" {
		l += " " + i.LoaderVersion
	}
	return l
}

// Load reads one instance from its directory.
func Load(dir string) (*Instance, error) {
	data, err := os.ReadFile(filepath.Join(dir, "instance.json"))
	if err != nil {
		return nil, err
	}
	var i Instance
	if err := json.Unmarshal(data, &i); err != nil {
		return nil, err
	}
	i.dir = dir
	if i.Format != FormatFull {
		i.Format = FormatInstance
	}
	return &i, nil
}

// List returns all instances sorted by last played / name.
func List() []*Instance {
	ents, _ := os.ReadDir(config.InstancesDir())
	var out []*Instance
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		if in, err := Load(filepath.Join(config.InstancesDir(), e.Name())); err == nil {
			out = append(out, in)
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if !out[a].LastPlayed.Equal(out[b].LastPlayed) {
			return out[a].LastPlayed.After(out[b].LastPlayed)
		}
		return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name)
	})
	return out
}

// Find looks an instance up by display name or folder name (case insensitive).
func Find(name string) *Instance {
	for _, in := range List() {
		if strings.EqualFold(in.Name, name) || strings.EqualFold(filepath.Base(in.dir), name) {
			return in
		}
	}
	return nil
}

// New creates (but does not install) a new instance.
func New(name, format, mc, loader, loaderVersion string) (*Instance, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("instance name is empty")
	}
	if format != FormatFull && format != FormatInstance {
		return nil, fmt.Errorf("unknown format %q", format)
	}
	if mc == "" {
		return nil, errors.New("no minecraft version selected")
	}
	folder := SafeName(name)
	dir := filepath.Join(config.InstancesDir(), folder)
	for n := 2; ; n++ {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			break
		}
		dir = filepath.Join(config.InstancesDir(), fmt.Sprintf("%s (%d)", folder, n))
	}
	if loader == "" {
		loader = "vanilla"
	}
	in := &Instance{
		Name: name, Format: format, MCVersion: mc, Loader: loader, LoaderVersion: loaderVersion,
		Source: SourceManual, Created: time.Now(), dir: dir,
	}
	if err := os.MkdirAll(in.GameDir(), 0o755); err != nil {
		return nil, err
	}
	if err := in.Save(); err != nil {
		return in, err
	}
	slog.Info("instance created", "instance", name, "format", format, "mc", mc, "loader", loader, "loaderVersion", loaderVersion, "dir", dir)
	return in, nil
}

// Delete removes the instance folder (and its logs are kept).
func (i *Instance) Delete() error {
	if i.dir == "" || !strings.HasPrefix(filepath.Clean(i.dir), filepath.Clean(config.InstancesDir())) {
		slog.Error("refusing to delete a folder outside the instances directory", "dir", i.dir)
		return errors.New("refusing to delete a folder outside the instances directory")
	}
	if err := os.RemoveAll(i.dir); err != nil {
		slog.Error("instance delete failed", "instance", i.Name, "dir", i.dir, "err", err)
		return err
	}
	slog.Info("instance deleted", "instance", i.Name, "dir", i.dir)
	return nil
}

// TrackFile records (or replaces) a managed file entry.
func (i *Instance) TrackFile(f ManagedFile) {
	f.Path = filepath.ToSlash(f.Path)
	for k := range i.Files {
		if i.Files[k].Path == f.Path || (f.ProjectID != "" && i.Files[k].ProjectID == f.ProjectID && i.Files[k].Source == f.Source && !i.Files[k].FromPack && !f.FromPack) {
			i.Files[k] = f
			return
		}
	}
	i.Files = append(i.Files, f)
}

// UntrackFile removes entries for a path.
func (i *Instance) UntrackFile(rel string) {
	rel = filepath.ToSlash(rel)
	out := i.Files[:0]
	for _, f := range i.Files {
		if f.Path != rel && f.Path+".disabled" != rel && f.Path != rel+".disabled" {
			out = append(out, f)
		}
	}
	i.Files = out
}

// FileFor finds managed info for a relative path (handles .disabled).
func (i *Instance) FileFor(rel string) *ManagedFile {
	rel = filepath.ToSlash(rel)
	base := strings.TrimSuffix(rel, ".disabled")
	for k := range i.Files {
		if i.Files[k].Path == base || i.Files[k].Path == rel {
			return &i.Files[k]
		}
	}
	return nil
}
