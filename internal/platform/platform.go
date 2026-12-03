// Package platform talks to Modrinth and CurseForge: searching modpacks and
// mods, listing their versions, installing modpacks as instances and mods
// into instances, and checking for updates.
package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/instance"
	"pi/internal/netx"
)

// Kind of project to search.
type Kind int

const (
	KindModpack Kind = iota
	KindMod
	KindResourcePack
	KindShader
)

// Project is a search hit.
type Project struct {
	Source      string
	ID          string
	Slug        string
	Title       string
	Author      string
	Description string
	Downloads   int64
	Categories  []string
	IconURL     string
}

// Details is the full page of a project: its long description and pictures.
type Details struct {
	Body    string // Markdown (Modrinth) or HTML (CurseForge)
	HTML    bool
	IconURL string
	Gallery []string
	WebURL  string
}

// Dependency of a file.
type Dependency struct {
	ProjectID string
	VersionID string
	Required  bool
}

// File is a version / file of a project.
type File struct {
	Source        string
	ProjectID     string
	ID            string
	Name          string
	VersionNumber string
	GameVersions  []string
	Loaders       []string
	FileName      string
	URL           string
	SHA1          string
	Size          int64
	Published     time.Time
	Deps          []Dependency
	ReleaseType   string
}

// Label is a short description for lists.
func (f File) Label() string {
	name := f.Name
	if name == "" {
		name = f.VersionNumber
	}
	gv := strings.Join(limit(f.GameVersions, 3), ", ")
	ld := strings.Join(f.Loaders, ", ")
	s := name
	if gv != "" {
		s += "  [" + gv + "]"
	}
	if ld != "" {
		s += "  " + ld
	}
	return s
}

func limit(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return append(append([]string{}, s[:n]...), "…")
}

// Provider is implemented by Modrinth and CurseForge.
type Provider interface {
	Name() string
	Search(ctx context.Context, kind Kind, query, mc, loader string, offset int) ([]Project, error)
	Files(ctx context.Context, projectID, mc, loader string) ([]File, error)
	// Details fetches the long description, icon and gallery of a project.
	Details(ctx context.Context, projectID string) (*Details, error)
	// InstallPack installs a modpack file into a (new) instance.
	InstallPack(ctx context.Context, in *instance.Instance, f File, workers int, rep Reporter) error
}

// Reporter receives progress.
type Reporter func(stage *i18n.LocalizeConfig, done, total int)

func (r Reporter) do(stage *i18n.LocalizeConfig, done, total int) {
	if r != nil {
		r(stage, done, total)
	}
}

// DirFor returns the folder (relative to game dir) for a kind.
func DirFor(k Kind) string {
	switch k {
	case KindResourcePack:
		return "resourcepacks"
	case KindShader:
		return "shaderpacks"
	default:
		return "mods"
	}
}

// InstallFile downloads a single mod/resource file into the instance and tracks it.
func InstallFile(ctx context.Context, in *instance.Instance, f File, kind Kind, title string) error {
	if f.URL == "" {
		return fmt.Errorf("%s does not allow third-party downloads; download %s manually from the website", title, f.FileName)
	}
	rel := filepath.ToSlash(filepath.Join(DirFor(kind), f.FileName))
	// remove an older version of the same project
	for _, old := range in.Files {
		if old.Source == f.Source && old.ProjectID == f.ProjectID && old.Path != rel && !old.FromPack {
			os.Remove(filepath.Join(in.GameDir(), filepath.FromSlash(old.Path)))
			os.Remove(filepath.Join(in.GameDir(), filepath.FromSlash(old.Path)) + ".disabled")
		}
	}
	if err := netx.Download(ctx, netx.Job{URL: f.URL, Path: filepath.Join(in.GameDir(), filepath.FromSlash(rel)), SHA1: f.SHA1, Size: f.Size}); err != nil {
		return err
	}
	in.TrackFile(instance.ManagedFile{Path: rel, Source: f.Source, ProjectID: f.ProjectID, VersionID: f.ID, Title: title})
	return in.Save()
}

// Get returns the provider with the given source name.
func Get(source, cfKey string) Provider {
	if source == instance.SourceCurseForge {
		return &CurseForge{Key: cfKey}
	}
	return &Modrinth{}
}

// Newest picks the newest file (lists are already sorted newest first).
func Newest(files []File) *File {
	if len(files) == 0 {
		return nil
	}
	best := &files[0]
	for k := range files {
		if files[k].Published.After(best.Published) {
			best = &files[k]
		}
	}
	return best
}

// Update describes an available update of a managed file.
type Update struct {
	File  instance.ManagedFile
	Newer File
}

// CheckModUpdates checks every tracked, non-pack file for newer versions.
func CheckModUpdates(ctx context.Context, in *instance.Instance, cfKey string) ([]Update, error) {
	var out []Update
	var errs []string
	for _, mf := range in.Files {
		if mf.FromPack || mf.ProjectID == "" {
			continue
		}
		if mf.Source == instance.SourceCurseForge && cfKey == "" {
			continue
		}
		p := Get(mf.Source, cfKey)
		loader := in.Loader
		if !strings.HasPrefix(mf.Path, "mods/") {
			loader = ""
		}
		files, err := p.Files(ctx, mf.ProjectID, in.MCVersion, loader)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if n := Newest(files); n != nil && n.ID != mf.VersionID {
			out = append(out, Update{File: mf, Newer: *n})
		}
	}
	if len(errs) > 0 && len(out) == 0 {
		return nil, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return out, nil
}

// CheckPackUpdate returns a newer pack version if one exists.
func CheckPackUpdate(ctx context.Context, in *instance.Instance, cfKey string) (*File, error) {
	if in.PackProjectID == "" || in.Source == instance.SourceManual {
		return nil, nil
	}
	p := Get(in.Source, cfKey)
	files, err := p.Files(ctx, in.PackProjectID, "", "")
	if err != nil {
		return nil, err
	}
	n := Newest(files)
	if n == nil || n.ID == in.PackVersionID {
		return nil, nil
	}
	return n, nil
}

// RemovePackFiles deletes files that were installed by the current modpack version
// (used before applying an update).
func RemovePackFiles(in *instance.Instance) {
	keep := in.Files[:0]
	for _, f := range in.Files {
		if f.FromPack {
			os.Remove(filepath.Join(in.GameDir(), filepath.FromSlash(f.Path)))
			os.Remove(filepath.Join(in.GameDir(), filepath.FromSlash(f.Path)) + ".disabled")
			continue
		}
		keep = append(keep, f)
	}
	in.Files = keep
}
