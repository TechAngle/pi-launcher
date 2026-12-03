package platform

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

const cfAPI = "https://api.curseforge.com/v1"

const (
	cfGameMinecraft  = 432
	cfClassMods      = 6
	cfClassModpacks  = 4471
	cfClassResources = 12
	cfClassShaders   = 6552
)

// ErrNoKey is returned when no CurseForge API key was configured.
var ErrNoKey = errors.New("CurseForge needs an API key: get one at console.curseforge.com and paste it in Settings")

// CurseForge implements Provider using the official CurseForge Core API.
type CurseForge struct {
	Key string
}

func (CurseForge) Name() string { return "CurseForge" }

func (c CurseForge) headers() map[string]string {
	return map[string]string{"x-api-key": c.Key}
}

func cfLoaderType(loader string) string {
	switch loader {
	case loaders.Forge:
		return "1"
	case loaders.Fabric:
		return "4"
	case loaders.Quilt:
		return "5"
	case loaders.NeoForge:
		return "6"
	}
	return ""
}

type cfMod struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	Summary   string  `json:"summary"`
	ClassID   int     `json:"classId"`
	Downloads float64 `json:"downloadCount"`
	Authors   []struct {
		Name string `json:"name"`
	} `json:"authors"`
	Categories []struct {
		Name string `json:"name"`
	} `json:"categories"`
	Logo *struct {
		ThumbnailURL string `json:"thumbnailUrl"`
		URL          string `json:"url"`
	} `json:"logo"`
	Screenshots []struct {
		URL string `json:"url"`
	} `json:"screenshots"`
	Links struct {
		WebsiteURL string `json:"websiteUrl"`
	} `json:"links"`
}

func (c CurseForge) Search(ctx context.Context, kind Kind, query, mc, loader string, offset int) ([]Project, error) {
	if c.Key == "" {
		return nil, ErrNoKey
	}
	class := map[Kind]int{KindModpack: cfClassModpacks, KindMod: cfClassMods, KindResourcePack: cfClassResources, KindShader: cfClassShaders}[kind]
	q := url.Values{}
	q.Set("gameId", fmt.Sprint(cfGameMinecraft))
	q.Set("classId", fmt.Sprint(class))
	q.Set("searchFilter", query)
	q.Set("pageSize", "30")
	q.Set("index", fmt.Sprint(offset))
	q.Set("sortOrder", "desc")
	if query == "" {
		q.Set("sortField", "6") // total downloads
	} else {
		q.Set("sortField", "2") // popularity
	}
	if mc != "" {
		q.Set("gameVersion", mc)
	}
	if lt := cfLoaderType(loader); lt != "" && kind == KindMod {
		q.Set("modLoaderType", lt)
	}
	var res struct {
		Data []cfMod `json:"data"`
	}
	if err := netx.GetJSON(ctx, cfAPI+"/mods/search?"+q.Encode(), c.headers(), &res); err != nil {
		return nil, err
	}
	var out []Project
	for _, m := range res.Data {
		p := Project{Source: instance.SourceCurseForge, ID: fmt.Sprint(m.ID), Slug: m.Slug, Title: m.Name,
			Description: m.Summary, Downloads: int64(m.Downloads)}
		if len(m.Authors) > 0 {
			p.Author = m.Authors[0].Name
		}
		if m.Logo != nil {
			p.IconURL = m.Logo.ThumbnailURL
		}
		for _, c := range m.Categories {
			p.Categories = append(p.Categories, c.Name)
		}
		out = append(out, p)
	}
	return out, nil
}

type cfFile struct {
	ID           int       `json:"id"`
	ModID        int       `json:"modId"`
	DisplayName  string    `json:"displayName"`
	FileName     string    `json:"fileName"`
	FileDate     time.Time `json:"fileDate"`
	FileLength   int64     `json:"fileLength"`
	DownloadURL  string    `json:"downloadUrl"`
	ReleaseType  int       `json:"releaseType"`
	GameVersions []string  `json:"gameVersions"`
	Hashes       []struct {
		Value string `json:"value"`
		Algo  int    `json:"algo"` // 1 = sha1
	} `json:"hashes"`
	Dependencies []struct {
		ModID        int `json:"modId"`
		RelationType int `json:"relationType"` // 3 = required
	} `json:"dependencies"`
	SortableGameVersions []struct {
		GameVersionName string `json:"gameVersionName"`
	} `json:"sortableGameVersions"`
}

func (f cfFile) toFile() File {
	out := File{Source: instance.SourceCurseForge, ProjectID: fmt.Sprint(f.ModID), ID: fmt.Sprint(f.ID),
		Name: f.DisplayName, VersionNumber: f.DisplayName, FileName: f.FileName, URL: f.DownloadURL,
		Size: f.FileLength, Published: f.FileDate}
	out.ReleaseType = map[int]string{1: "release", 2: "beta", 3: "alpha"}[f.ReleaseType]
	if out.URL == "" && f.ID > 0 {
		// many authors disable the API download url; the CDN path is predictable
		out.URL = fmt.Sprintf("https://edge.forgecdn.net/files/%d/%d/%s", f.ID/1000, f.ID%1000, url.PathEscape(f.FileName))
	}
	for _, h := range f.Hashes {
		if h.Algo == 1 {
			out.SHA1 = h.Value
		}
	}
	for _, gv := range f.GameVersions {
		lv := strings.ToLower(gv)
		switch lv {
		case "forge", "fabric", "quilt", "neoforge":
			out.Loaders = append(out.Loaders, lv)
		case "client", "server":
		default:
			if len(gv) > 0 && gv[0] >= '0' && gv[0] <= '9' {
				out.GameVersions = append(out.GameVersions, gv)
			}
		}
	}
	for _, d := range f.Dependencies {
		if d.RelationType == 3 {
			out.Deps = append(out.Deps, Dependency{ProjectID: fmt.Sprint(d.ModID), Required: true})
		}
	}
	return out
}

func (c CurseForge) Files(ctx context.Context, projectID, mc, loader string) ([]File, error) {
	if c.Key == "" {
		return nil, ErrNoKey
	}
	q := url.Values{}
	q.Set("pageSize", "50")
	if mc != "" {
		q.Set("gameVersion", mc)
	}
	if lt := cfLoaderType(loader); lt != "" {
		q.Set("modLoaderType", lt)
	}
	var res struct {
		Data []cfFile `json:"data"`
	}
	if err := netx.GetJSON(ctx, cfAPI+"/mods/"+url.PathEscape(projectID)+"/files?"+q.Encode(), c.headers(), &res); err != nil {
		return nil, err
	}
	var out []File
	for _, f := range res.Data {
		out = append(out, f.toFile())
	}
	return out, nil
}

func (c CurseForge) filesByID(ctx context.Context, ids []int) (map[int]cfFile, error) {
	out := map[int]cfFile{}
	for start := 0; start < len(ids); start += 500 {
		end := min(start+500, len(ids))
		var res struct {
			Data []cfFile `json:"data"`
		}
		if err := netx.PostJSON(ctx, cfAPI+"/mods/files", c.headers(), map[string]any{"fileIds": ids[start:end]}, &res); err != nil {
			return nil, err
		}
		for _, f := range res.Data {
			out[f.ID] = f
		}
	}
	return out, nil
}

func (c CurseForge) modsByID(ctx context.Context, ids []int) (map[int]cfMod, error) {
	out := map[int]cfMod{}
	for start := 0; start < len(ids); start += 500 {
		end := min(start+500, len(ids))
		var res struct {
			Data []cfMod `json:"data"`
		}
		if err := netx.PostJSON(ctx, cfAPI+"/mods", c.headers(), map[string]any{"modIds": ids[start:end]}, &res); err != nil {
			return nil, err
		}
		for _, m := range res.Data {
			out[m.ID] = m
		}
	}
	return out, nil
}

type cfManifest struct {
	Minecraft struct {
		Version    string `json:"version"`
		ModLoaders []struct {
			ID      string `json:"id"`
			Primary bool   `json:"primary"`
		} `json:"modLoaders"`
	} `json:"minecraft"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Overrides string `json:"overrides"`
	Files     []struct {
		ProjectID int  `json:"projectID"`
		FileID    int  `json:"fileID"`
		Required  bool `json:"required"`
	} `json:"files"`
}

// InstallPack downloads a CurseForge modpack zip and installs it.
func (c CurseForge) InstallPack(ctx context.Context, in *instance.Instance, f File, workers int, rep Reporter) error {
	if c.Key == "" {
		return ErrNoKey
	}
	tmp, err := os.MkdirTemp("", "pi-cfpack-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	zipPath := filepath.Join(tmp, "pack.zip")
	rep.do(&i18n.LocalizeConfig{MessageID: "stage.modpack"}, 0, 1)
	if err := netx.Download(ctx, netx.Job{URL: f.URL, Path: zipPath, SHA1: f.SHA1}); err != nil {
		return err
	}
	return c.InstallZip(ctx, in, zipPath, f, workers, rep)
}

// InstallZip installs a local CurseForge modpack zip.
func (c CurseForge) InstallZip(ctx context.Context, in *instance.Instance, zipPath string, f File, workers int, rep Reporter) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	var man cfManifest
	found := false
	for _, zf := range zr.File {
		if zf.Name == "manifest.json" {
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			err = json.NewDecoder(rc).Decode(&man)
			rc.Close()
			if err != nil {
				return fmt.Errorf("bad manifest.json: %w", err)
			}
			found = true
		}
	}
	if !found {
		return fmt.Errorf("not a CurseForge modpack (manifest.json missing)")
	}
	in.MCVersion = man.Minecraft.Version
	in.Loader, in.LoaderVersion = loaders.Vanilla, ""
	for _, ml := range man.Minecraft.ModLoaders {
		if ml.Primary || in.Loader == loaders.Vanilla {
			in.Loader = loaders.FromDependency(ml.ID)
			if _, v, ok := strings.Cut(ml.ID, "-"); ok {
				in.LoaderVersion = v
			}
		}
	}
	in.VersionID = ""
	in.Installed = false

	var fileIDs, modIDs []int
	for _, mf := range man.Files {
		fileIDs = append(fileIDs, mf.FileID)
		modIDs = append(modIDs, mf.ProjectID)
	}
	rep.do(&i18n.LocalizeConfig{MessageID: "stage.resolving"}, 0, 1)
	files, err := c.filesByID(ctx, fileIDs)
	if err != nil {
		return err
	}
	mods, err := c.modsByID(ctx, modIDs)
	if err != nil {
		return err
	}
	var jobs []netx.Job
	var tracked []instance.ManagedFile
	for _, mf := range man.Files {
		cf, ok := files[mf.FileID]
		if !ok {
			continue
		}
		file := cf.toFile()
		dir := "mods"
		switch mods[mf.ProjectID].ClassID {
		case cfClassResources:
			dir = "resourcepacks"
		case cfClassShaders:
			dir = "shaderpacks"
		}
		rel := dir + "/" + file.FileName
		jobs = append(jobs, netx.Job{URL: file.URL, Path: filepath.Join(in.GameDir(), filepath.FromSlash(rel)), SHA1: file.SHA1, Size: file.Size})
		tracked = append(tracked, instance.ManagedFile{Path: rel, Source: instance.SourceCurseForge,
			ProjectID: fmt.Sprint(mf.ProjectID), VersionID: fmt.Sprint(mf.FileID), Title: mods[mf.ProjectID].Name, FromPack: true})
	}
	if err := netx.DownloadAll(ctx, jobs, workers, func(d, t int) { rep.do(&i18n.LocalizeConfig{MessageID: "stage.mods"}, d, t) }); err != nil {
		return err
	}
	ov := man.Overrides
	if ov == "" {
		ov = "overrides"
	}
	ov = strings.TrimSuffix(ov, "/") + "/"
	rep.do(&i18n.LocalizeConfig{MessageID: "stage.overrides"}, 0, 1)
	for _, zf := range zr.File {
		if !strings.HasPrefix(zf.Name, ov) || zf.FileInfo().IsDir() {
			continue
		}
		rel := strings.TrimPrefix(zf.Name, ov)
		if rel == "" || strings.Contains(rel, "..") {
			continue
		}
		if err := extractZipFile(zf, filepath.Join(in.GameDir(), filepath.FromSlash(rel))); err != nil {
			return err
		}
		tracked = append(tracked, instance.ManagedFile{Path: rel, Source: instance.SourceCurseForge, FromPack: true})
	}
	for _, t := range tracked {
		in.TrackFile(t)
	}
	in.Source = instance.SourceCurseForge
	if f.ProjectID != "" {
		in.PackProjectID = f.ProjectID
	}
	if f.ID != "" {
		in.PackVersionID = f.ID
	}
	in.PackVersion = man.Version
	return in.Save()
}

// InstallModWithDeps installs the newest compatible file and required dependencies.
func (c CurseForge) InstallModWithDeps(ctx context.Context, in *instance.Instance, projectID, title string, kind Kind, log func(string)) error {
	if c.Key == "" {
		return ErrNoKey
	}
	seen := map[string]bool{}
	var install func(pid, title string, depth int) error
	install = func(pid, title string, depth int) error {
		if seen[pid] || depth > 5 {
			return nil
		}
		seen[pid] = true
		if depth > 0 {
			for _, mf := range in.Files {
				if mf.Source == instance.SourceCurseForge && mf.ProjectID == pid {
					return nil
				}
			}
		}
		loader := in.Loader
		if kind != KindMod {
			loader = ""
		}
		files, err := c.Files(ctx, pid, in.MCVersion, loader)
		if err != nil {
			return err
		}
		file := Newest(files)
		if file == nil {
			return fmt.Errorf("%s has no file for %s %s", title, in.MCVersion, in.LoaderLabel())
		}
		if title == "" {
			title = pid
			var id int
			fmt.Sscan(pid, &id)
			if ms, err := c.modsByID(ctx, []int{id}); err == nil {
				if m, ok := ms[id]; ok {
					title = m.Name
				}
			}
		}
		if log != nil {
			log("Installing " + title + " " + file.Name)
		}
		if err := InstallFile(ctx, in, *file, kind, title); err != nil {
			return err
		}
		for _, d := range file.Deps {
			if err := install(d.ProjectID, "", depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return install(projectID, title, 0)
}

// Details returns the HTML description, logo and screenshots of a CurseForge project.
func (c CurseForge) Details(ctx context.Context, projectID string) (*Details, error) {
	if c.Key == "" {
		return nil, ErrNoKey
	}
	var desc struct {
		Data string `json:"data"`
	}
	if err := netx.GetJSON(ctx, cfAPI+"/mods/"+url.PathEscape(projectID)+"/description", c.headers(), &desc); err != nil {
		return nil, err
	}
	d := &Details{Body: desc.Data, HTML: true}
	var mod struct {
		Data cfMod `json:"data"`
	}
	if err := netx.GetJSON(ctx, cfAPI+"/mods/"+url.PathEscape(projectID), c.headers(), &mod); err == nil {
		if mod.Data.Logo != nil {
			d.IconURL = mod.Data.Logo.ThumbnailURL
		}
		for _, s := range mod.Data.Screenshots {
			d.Gallery = append(d.Gallery, s.URL)
		}
		d.WebURL = mod.Data.Links.WebsiteURL
	}
	return d, nil
}
