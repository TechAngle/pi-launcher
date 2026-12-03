package mojang

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"pi/internal/netx"
)

const resourcesURL = "https://resources.download.minecraft.net/"

// Reporter receives human readable progress.
type Reporter func(stage *i18n.LocalizeConfig, done, total int)

func (r Reporter) report(stage *i18n.LocalizeConfig, done, total int) {
	if r != nil {
		r(stage, done, total)
	}
}

// EnsureVanillaJSON downloads the version JSON for a vanilla version if missing.
func (d Dirs) EnsureVanillaJSON(ctx context.Context, m *Manifest, id string) error {
	p := d.VersionJSON(id)
	if _, err := os.Stat(p); err == nil {
		if m == nil {
			return nil
		}
		e := m.Find(id)
		if e == nil || netx.Valid(p, e.SHA1, 0) {
			return nil
		}
	}
	if m == nil {
		return fmt.Errorf("version %s is not installed and the manifest is unavailable", id)
	}
	e := m.Find(id)
	if e == nil {
		return fmt.Errorf("unknown minecraft version %q", id)
	}
	return netx.Download(ctx, netx.Job{URL: e.URL, Path: p, SHA1: e.SHA1})
}

// Install makes sure that every file needed to launch version id is present.
// Parents (inheritsFrom) that are vanilla versions are fetched automatically.
func (d Dirs) Install(ctx context.Context, m *Manifest, id string, workers int, rep Reporter) error {
	// make sure the whole chain of JSONs exists
	cur := id
	for i := 0; cur != "" && i < 8; i++ {
		if _, err := os.Stat(d.VersionJSON(cur)); err != nil {
			rep.report(&i18n.LocalizeConfig{MessageID: "stage.versionInfo", TemplateData: map[string]any{"Version": cur}}, 0, 1)
			if err := d.EnsureVanillaJSON(ctx, m, cur); err != nil {
				return err
			}
		}
		v, err := d.ReadVersion(cur)
		if err != nil {
			return err
		}
		cur = v.InheritsFrom
	}
	v, err := d.Resolve(id)
	if err != nil {
		return err
	}

	var jobs []netx.Job
	// client jar
	jarID := v.Jar
	if jarID == "" {
		jarID = v.ID
	}
	if c, ok := v.Downloads["client"]; ok && c.URL != "" {
		jobs = append(jobs, netx.Job{URL: c.URL, Path: d.VersionJar(jarID), SHA1: c.SHA1, Size: c.Size})
	}
	// libraries
	for _, l := range v.Libraries {
		jobs = append(jobs, d.libraryJobs(l)...)
	}
	rep.report(&i18n.LocalizeConfig{MessageID: "stage.libraries"}, 0, len(jobs))
	if err := netx.DownloadAll(ctx, jobs, workers, func(done, total int) {
		rep.report(&i18n.LocalizeConfig{MessageID: "stage.libraries"}, done, total)
	}); err != nil {
		return err
	}
	// assets
	if err := d.installAssets(ctx, v, workers, rep); err != nil {
		return err
	}
	return nil
}

func (d Dirs) libraryJobs(l Library) []netx.Job {
	if !rulesAllow(l.Rules, nil) {
		return nil
	}
	var jobs []netx.Job
	if cls := l.nativeClassifier(); cls != "" {
		if l.Downloads != nil {
			if a, ok := l.Downloads.Classifiers[cls]; ok {
				path := a.Path
				if path == "" {
					path = MavenPath(l.Name + ":" + cls)
				}
				jobs = append(jobs, netx.Job{URL: a.URL, Path: filepath.Join(d.Libraries(), filepath.FromSlash(path)), SHA1: a.SHA1, Size: a.Size})
			}
		}
		// natives libraries in old versions often have no main artifact
		if l.Downloads == nil || l.Downloads.Artifact == nil {
			return jobs
		}
	}
	if l.Downloads != nil && l.Downloads.Artifact != nil {
		a := l.Downloads.Artifact
		path := a.Path
		if path == "" {
			path = MavenPath(l.Name)
		}
		if a.URL != "" {
			jobs = append(jobs, netx.Job{URL: a.URL, Path: filepath.Join(d.Libraries(), filepath.FromSlash(path)), SHA1: a.SHA1, Size: a.Size})
		}
		return jobs
	}
	// maven style
	base := l.URL
	if base == "" {
		base = "https://libraries.minecraft.net/"
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	rel := MavenPath(l.Name)
	jobs = append(jobs, netx.Job{URL: base + rel, Path: filepath.Join(d.Libraries(), filepath.FromSlash(rel)), SHA1: l.SHA1, Size: l.Size})
	return jobs
}

// LibraryPath returns the on-disk path of the main artifact of a library.
func (d Dirs) LibraryPath(l Library) string {
	if l.Downloads != nil && l.Downloads.Artifact != nil && l.Downloads.Artifact.Path != "" {
		return filepath.Join(d.Libraries(), filepath.FromSlash(l.Downloads.Artifact.Path))
	}
	return filepath.Join(d.Libraries(), filepath.FromSlash(MavenPath(l.Name)))
}

type assetIndex struct {
	Virtual        bool `json:"virtual"`
	MapToResources bool `json:"map_to_resources"`
	Objects        map[string]struct {
		Hash string `json:"hash"`
		Size int64  `json:"size"`
	} `json:"objects"`
}

func (d Dirs) assetIndexID(v *Version) string {
	if v.AssetIndex != nil && v.AssetIndex.ID != "" {
		return v.AssetIndex.ID
	}
	if v.Assets != "" {
		return v.Assets
	}
	return "legacy"
}

func (d Dirs) readAssetIndex(v *Version) (*assetIndex, error) {
	p := filepath.Join(d.Assets(), "indexes", d.assetIndexID(v)+".json")
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var idx assetIndex
	return &idx, json.Unmarshal(data, &idx)
}

func (d Dirs) installAssets(ctx context.Context, v *Version, workers int, rep Reporter) error {
	if v.AssetIndex == nil {
		return nil
	}
	idxPath := filepath.Join(d.Assets(), "indexes", d.assetIndexID(v)+".json")
	rep.report(&i18n.LocalizeConfig{MessageID: "stage.assetIndex"}, 0, 1)
	if err := netx.Download(ctx, netx.Job{URL: v.AssetIndex.URL, Path: idxPath, SHA1: v.AssetIndex.SHA1}); err != nil {
		return err
	}
	idx, err := d.readAssetIndex(v)
	if err != nil {
		return err
	}
	var jobs []netx.Job
	for _, o := range idx.Objects {
		if len(o.Hash) < 2 {
			continue
		}
		p := filepath.Join(d.Assets(), "objects", o.Hash[:2], o.Hash)
		// cheap existence check: hashing tens of thousands of assets every launch is slow
		if st, err := os.Stat(p); err == nil && st.Size() == o.Size {
			continue
		}
		jobs = append(jobs, netx.Job{URL: resourcesURL + o.Hash[:2] + "/" + o.Hash, Path: p, SHA1: o.Hash, Size: o.Size})
	}
	if len(jobs) > 0 {
		if err := netx.DownloadAll(ctx, jobs, workers, func(done, total int) {
			rep.report(&i18n.LocalizeConfig{MessageID: "stage.assets"}, done, total)
		}); err != nil {
			return err
		}
	}
	return nil
}

// prepareLegacyAssets copies assets for very old versions that expect a flat layout.
func (d Dirs) prepareLegacyAssets(v *Version, gameDir string) (string, error) {
	idx, err := d.readAssetIndex(v)
	if err != nil {
		return d.Assets(), nil
	}
	if !idx.Virtual && !idx.MapToResources {
		return d.Assets(), nil
	}
	target := filepath.Join(d.Assets(), "virtual", d.assetIndexID(v))
	if idx.MapToResources {
		target = filepath.Join(gameDir, "resources")
	}
	for name, o := range idx.Objects {
		dst := filepath.Join(target, filepath.FromSlash(name))
		if st, err := os.Stat(dst); err == nil && st.Size() == o.Size {
			continue
		}
		src := filepath.Join(d.Assets(), "objects", o.Hash[:2], o.Hash)
		if err := copyFile(src, dst); err != nil {
			return "", err
		}
	}
	return target, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// extractNatives unpacks legacy native libraries into dir.
func (d Dirs) extractNatives(v *Version, dir string) error {
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, l := range v.Libraries {
		cls := l.nativeClassifier()
		if cls == "" || !rulesAllow(l.Rules, nil) {
			continue
		}
		path := filepath.Join(d.Libraries(), filepath.FromSlash(MavenPath(l.Name+":"+cls)))
		if l.Downloads != nil {
			if a, ok := l.Downloads.Classifiers[cls]; ok && a.Path != "" {
				path = filepath.Join(d.Libraries(), filepath.FromSlash(a.Path))
			}
		}
		var excludes []string
		if l.Extract != nil {
			excludes = l.Extract.Exclude
		}
		if err := unzip(path, dir, excludes); err != nil {
			return fmt.Errorf("extract natives %s: %w", l.Name, err)
		}
	}
	return nil
}

func unzip(src, dst string, excludes []string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
outer:
	for _, f := range zr.File {
		for _, ex := range excludes {
			if strings.HasPrefix(f.Name, ex) {
				continue outer
			}
		}
		if f.FileInfo().IsDir() || strings.Contains(f.Name, "..") {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(f.Name))
		os.MkdirAll(filepath.Dir(target), 0o755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
