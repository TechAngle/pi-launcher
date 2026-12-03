package platform

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"pi/internal/instance"
	"pi/internal/loaders"
	"pi/internal/netx"
)

const modrinthAPI = "https://api.modrinth.com/v2"

// Modrinth implements Provider using the public Modrinth API (no key needed).
type Modrinth struct{}

func (Modrinth) Name() string { return "Modrinth" }

func (Modrinth) Search(ctx context.Context, kind Kind, query, mc, loader string, offset int) ([]Project, error) {
	ptype := map[Kind]string{KindModpack: "modpack", KindMod: "mod", KindResourcePack: "resourcepack", KindShader: "shader"}[kind]
	facets := [][]string{{"project_type:" + ptype}}
	if mc != "" {
		facets = append(facets, []string{"versions:" + mc})
	}
	if loader != "" && loader != loaders.Vanilla && kind == KindMod {
		facets = append(facets, []string{"categories:" + loader})
	}
	fb, _ := json.Marshal(facets)
	q := url.Values{}
	q.Set("query", query)
	q.Set("facets", string(fb))
	q.Set("limit", "30")
	q.Set("offset", fmt.Sprint(offset))
	if query == "" {
		q.Set("index", "downloads")
	} else {
		q.Set("index", "relevance")
	}
	var res struct {
		Hits []struct {
			ProjectID   string   `json:"project_id"`
			Slug        string   `json:"slug"`
			Title       string   `json:"title"`
			Author      string   `json:"author"`
			Description string   `json:"description"`
			Downloads   int64    `json:"downloads"`
			Categories  []string `json:"categories"`
			IconURL     string   `json:"icon_url"`
		} `json:"hits"`
	}
	if err := netx.GetJSON(ctx, modrinthAPI+"/search?"+q.Encode(), nil, &res); err != nil {
		return nil, err
	}
	var out []Project
	for _, h := range res.Hits {
		out = append(out, Project{Source: instance.SourceModrinth, ID: h.ProjectID, Slug: h.Slug, Title: h.Title,
			Author: h.Author, Description: h.Description, Downloads: h.Downloads, Categories: h.Categories, IconURL: h.IconURL})
	}
	return out, nil
}

type mrVersion struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	Name          string    `json:"name"`
	VersionNumber string    `json:"version_number"`
	GameVersions  []string  `json:"game_versions"`
	Loaders       []string  `json:"loaders"`
	VersionType   string    `json:"version_type"`
	DatePublished time.Time `json:"date_published"`
	Files         []struct {
		URL      string            `json:"url"`
		Filename string            `json:"filename"`
		Primary  bool              `json:"primary"`
		Size     int64             `json:"size"`
		Hashes   map[string]string `json:"hashes"`
	} `json:"files"`
	Dependencies []struct {
		ProjectID      string `json:"project_id"`
		VersionID      string `json:"version_id"`
		DependencyType string `json:"dependency_type"`
	} `json:"dependencies"`
}

func (v mrVersion) toFile() File {
	f := File{Source: instance.SourceModrinth, ProjectID: v.ProjectID, ID: v.ID, Name: v.Name, VersionNumber: v.VersionNumber,
		GameVersions: v.GameVersions, Loaders: v.Loaders, Published: v.DatePublished, ReleaseType: v.VersionType}
	for i, file := range v.Files {
		if file.Primary || i == 0 {
			f.FileName, f.URL, f.SHA1, f.Size = file.Filename, file.URL, file.Hashes["sha1"], file.Size
			if file.Primary {
				break
			}
		}
	}
	for _, d := range v.Dependencies {
		if d.DependencyType == "required" || d.DependencyType == "optional" {
			f.Deps = append(f.Deps, Dependency{ProjectID: d.ProjectID, VersionID: d.VersionID, Required: d.DependencyType == "required"})
		}
	}
	return f
}

func (Modrinth) Files(ctx context.Context, projectID, mc, loader string) ([]File, error) {
	q := url.Values{}
	if mc != "" {
		b, _ := json.Marshal([]string{mc})
		q.Set("game_versions", string(b))
	}
	if loader != "" && loader != loaders.Vanilla {
		b, _ := json.Marshal([]string{loader})
		q.Set("loaders", string(b))
	}
	var vs []mrVersion
	u := modrinthAPI + "/project/" + url.PathEscape(projectID) + "/version"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	if err := netx.GetJSON(ctx, u, nil, &vs); err != nil {
		return nil, err
	}
	out := make([]File, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.toFile())
	}
	return out, nil
}

// Version fetches a single version by id.
func (Modrinth) Version(ctx context.Context, id string) (*File, error) {
	var v mrVersion
	if err := netx.GetJSON(ctx, modrinthAPI+"/version/"+url.PathEscape(id), nil, &v); err != nil {
		return nil, err
	}
	f := v.toFile()
	return &f, nil
}

// ProjectTitle fetches a project's title.
func (Modrinth) ProjectTitle(ctx context.Context, id string) string {
	var p struct {
		Title string `json:"title"`
	}
	if netx.GetJSON(ctx, modrinthAPI+"/project/"+url.PathEscape(id), nil, &p) != nil {
		return id
	}
	return p.Title
}

type mrIndex struct {
	FormatVersion int    `json:"formatVersion"`
	Game          string `json:"game"`
	VersionID     string `json:"versionId"`
	Name          string `json:"name"`
	Files         []struct {
		Path      string            `json:"path"`
		Hashes    map[string]string `json:"hashes"`
		Env       map[string]string `json:"env"`
		Downloads []string          `json:"downloads"`
		FileSize  int64             `json:"fileSize"`
	} `json:"files"`
	Dependencies map[string]string `json:"dependencies"`
}

// InstallPack downloads an .mrpack and installs it into the instance's game dir.
// It sets the instance's minecraft version and loader from the pack.
func (m Modrinth) InstallPack(ctx context.Context, in *instance.Instance, f File, workers int, rep Reporter) error {
	tmp, err := os.MkdirTemp("", "pi-mrpack-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	packPath := filepath.Join(tmp, "pack.mrpack")
	rep.do(&i18n.LocalizeConfig{MessageID: "stage.modpack"}, 0, 1)
	if err := netx.Download(ctx, netx.Job{URL: f.URL, Path: packPath, SHA1: f.SHA1}); err != nil {
		return err
	}
	return InstallMrpack(ctx, in, packPath, f, workers, rep)
}

// InstallMrpack installs a local .mrpack file.
func InstallMrpack(ctx context.Context, in *instance.Instance, packPath string, f File, workers int, rep Reporter) error {
	zr, err := zip.OpenReader(packPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	var idx mrIndex
	for _, zf := range zr.File {
		if zf.Name == "modrinth.index.json" {
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			err = json.NewDecoder(rc).Decode(&idx)
			rc.Close()
			if err != nil {
				return fmt.Errorf("bad modrinth.index.json: %w", err)
			}
		}
	}
	if idx.Dependencies["minecraft"] == "" {
		return fmt.Errorf("not a valid .mrpack (no minecraft dependency)")
	}
	in.MCVersion = idx.Dependencies["minecraft"]
	in.Loader, in.LoaderVersion = loaders.Vanilla, ""
	for k, v := range idx.Dependencies {
		if k == "minecraft" {
			continue
		}
		in.Loader, in.LoaderVersion = loaders.FromDependency(k), v
	}
	in.VersionID = ""
	in.Installed = false

	var jobs []netx.Job
	var tracked []instance.ManagedFile
	for _, file := range idx.Files {
		if file.Env != nil && file.Env["client"] == "unsupported" {
			continue
		}
		if len(file.Downloads) == 0 || strings.Contains(file.Path, "..") {
			continue
		}
		dest := filepath.Join(in.GameDir(), filepath.FromSlash(file.Path))
		jobs = append(jobs, netx.Job{URL: file.Downloads[0], Path: dest, SHA1: file.Hashes["sha1"], Size: file.FileSize})
		tracked = append(tracked, instance.ManagedFile{Path: file.Path, Source: instance.SourceModrinth, FromPack: true})
	}
	if err := netx.DownloadAll(ctx, jobs, workers, func(d, t int) { rep.do(&i18n.LocalizeConfig{MessageID: "stage.mods"}, d, t) }); err != nil {
		return err
	}
	rep.do(&i18n.LocalizeConfig{MessageID: "stage.overrides"}, 0, 1)
	for _, zf := range zr.File {
		for _, prefix := range []string{"overrides/", "client-overrides/"} {
			if !strings.HasPrefix(zf.Name, prefix) || zf.FileInfo().IsDir() {
				continue
			}
			rel := strings.TrimPrefix(zf.Name, prefix)
			if rel == "" || strings.Contains(rel, "..") {
				continue
			}
			if err := extractZipFile(zf, filepath.Join(in.GameDir(), filepath.FromSlash(rel))); err != nil {
				return err
			}
			tracked = append(tracked, instance.ManagedFile{Path: rel, Source: instance.SourceModrinth, FromPack: true})
		}
	}
	for _, t := range tracked {
		in.TrackFile(t)
	}
	in.Source = instance.SourceModrinth
	if f.ProjectID != "" {
		in.PackProjectID = f.ProjectID
	}
	if f.ID != "" {
		in.PackVersionID = f.ID
	}
	in.PackVersion = idx.VersionID
	return in.Save()
}

func extractZipFile(zf *zip.File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// InstallModWithDeps installs the newest compatible version of a Modrinth project
// and its required dependencies.
func (m Modrinth) InstallModWithDeps(ctx context.Context, in *instance.Instance, projectID, title string, kind Kind, log func(string)) error {
	seen := map[string]bool{}
	var install func(pid, vid, title string, depth int) error
	install = func(pid, vid, title string, depth int) error {
		if seen[pid] || depth > 5 {
			return nil
		}
		seen[pid] = true
		// already installed?
		if depth > 0 {
			for _, mf := range in.Files {
				if mf.Source == instance.SourceModrinth && mf.ProjectID == pid {
					return nil
				}
			}
		}
		var file *File
		if vid != "" {
			f, err := m.Version(ctx, vid)
			if err != nil {
				return err
			}
			file = f
		} else {
			loader := in.Loader
			if kind != KindMod {
				loader = ""
			}
			files, err := m.Files(ctx, pid, in.MCVersion, loader)
			if err != nil {
				return err
			}
			file = Newest(files)
			if file == nil {
				return fmt.Errorf("%s has no version for %s %s", title, in.MCVersion, in.LoaderLabel())
			}
		}
		if title == "" {
			title = m.ProjectTitle(ctx, pid)
		}
		if log != nil {
			log("Installing " + title + " " + file.VersionNumber)
		}
		if err := InstallFile(ctx, in, *file, kind, title); err != nil {
			return err
		}
		for _, d := range file.Deps {
			if d.Required && d.ProjectID != "" {
				if err := install(d.ProjectID, d.VersionID, "", depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return install(projectID, "", title, 0)
}

// Details returns the Markdown body, icon and gallery of a Modrinth project.
func (Modrinth) Details(ctx context.Context, projectID string) (*Details, error) {
	var res struct {
		Slug        string `json:"slug"`
		ProjectType string `json:"project_type"`
		Body        string `json:"body"`
		IconURL     string `json:"icon_url"`
		Gallery     []struct {
			URL      string `json:"url"`
			Featured bool   `json:"featured"`
			Ordering int    `json:"ordering"`
		} `json:"gallery"`
	}
	if err := netx.GetJSON(ctx, modrinthAPI+"/project/"+url.PathEscape(projectID), nil, &res); err != nil {
		return nil, err
	}
	d := &Details{Body: res.Body, IconURL: res.IconURL, WebURL: "https://modrinth.com/" + res.ProjectType + "/" + res.Slug}
	for _, g := range res.Gallery {
		if g.Featured {
			d.Gallery = append([]string{g.URL}, d.Gallery...)
		} else {
			d.Gallery = append(d.Gallery, g.URL)
		}
	}
	return d, nil
}
