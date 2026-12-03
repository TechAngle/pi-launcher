package gui

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aarzilli/nucular"

	"pi/internal/instance"
	"pi/internal/logs"
	"pi/internal/platform"
)

var modKinds = []platform.Kind{platform.KindMod, platform.KindResourcePack, platform.KindShader}

// modKindLabels are the names of modKinds in the current language.
func modKindLabels() []string {
	return []string{T("mods.kind.mods"), T("mods.kind.resourcepacks"), T("mods.kind.shaders")}
}

type localFile struct {
	name    string // file name on disk
	rel     string // relative to game dir
	enabled bool
	size    int64
	title   string
	source  string
}

type modsState struct {
	instDir string
	kind    int
	files   []localFile
	scanned string // instDir|kind of the current listing
	selFile int

	source  int // 0 modrinth, 1 curseforge
	query   *nucular.TextEditor
	results []platform.Project
	loading bool
	err     string
	updates []platform.Update
}

func (m *modsState) init() {
	m.query = newField("")
	m.selFile = -1
}

func (m *modsState) selectInstance(dir string) {
	if m.instDir != dir {
		m.instDir, m.scanned, m.results, m.updates = dir, "", nil, nil
	}
}

func (a *App) modsInstance() *instance.Instance {
	for _, in := range a.instances {
		if in.Dir() == a.mods.instDir {
			return in
		}
	}
	if len(a.instances) > 0 {
		a.mods.selectInstance(a.selInst)
		for _, in := range a.instances {
			if in.Dir() == a.mods.instDir {
				return in
			}
		}
		a.mods.selectInstance(a.instances[0].Dir())
		return a.instances[0]
	}
	return nil
}

func (a *App) rescanMods(in *instance.Instance) {
	m := &a.mods
	dir := filepath.Join(in.GameDir(), platform.DirFor(modKinds[m.kind]))
	m.files = nil
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && modKinds[m.kind] == platform.KindMod {
			continue
		}
		name := e.Name()
		lf := localFile{name: name, rel: filepath.ToSlash(filepath.Join(platform.DirFor(modKinds[m.kind]), name)), enabled: !strings.HasSuffix(name, ".disabled")}
		if info, err := e.Info(); err == nil {
			lf.size = info.Size()
		}
		if mf := in.FileFor(lf.rel); mf != nil {
			lf.title, lf.source = mf.Title, mf.Source
			if mf.FromPack {
				lf.source = T("mods.sourcePack")
			}
		}
		m.files = append(m.files, lf)
	}
	sort.Slice(m.files, func(i, j int) bool { return strings.ToLower(m.files[i].name) < strings.ToLower(m.files[j].name) })
	m.scanned = in.Dir() + "|" + fmt.Sprint(m.kind)
}

func (a *App) modsTab(w *nucular.Window) {
	m := &a.mods
	in := a.modsInstance()
	if in == nil {
		a.heading(w, T("tab.mods"))
		w.Row(24).Dynamic(1)
		w.Label(T("mods.noInstance"), "LC")
		return
	}
	// instance + kind selectors
	w.Row(30).Static(80, 320, 20, 200, 0)
	w.Label(T("mods.instance"), "LC")
	var names []string
	cur := 0
	for i, x := range a.instances {
		names = append(names, fmt.Sprintf("%s (%s %s)", x.Name, x.MCVersion, x.LoaderLabel()))
		if x.Dir() == in.Dir() {
			cur = i
		}
	}
	if n := comboList(w, a, names, cur); n != cur {
		m.selectInstance(a.instances[n].Dir())
		in = a.instances[n]
	}
	w.Spacing(1)
	if k := comboList(w, a, modKindLabels(), m.kind); k != m.kind {
		m.kind, m.scanned, m.results = k, "", nil
	}
	if in.Loader == "vanilla" && modKinds[m.kind] == platform.KindMod {
		w.LabelColored("  "+T("mods.vanilla"), "LC", a.pal.Warn)
	} else {
		w.Spacing(1)
	}
	if m.scanned != in.Dir()+"|"+fmt.Sprint(m.kind) {
		a.rescanMods(in)
	}

	h := w.LayoutAvailableHeight() - a.sc(6)
	w.RowScaled(h).Dynamic(2)
	if lw := w.GroupBegin("installed-mods", nucular.WindowBorder|nucular.WindowTitle); lw != nil {
		a.installedList(lw, in)
		lw.GroupEnd()
	}
	if sw := w.GroupBegin("search-mods", nucular.WindowBorder); sw != nil {
		a.modSearch(sw, in)
		sw.GroupEnd()
	}
}

func (a *App) installedList(w *nucular.Window, in *instance.Instance) {
	m := &a.mods
	w.Row(28).Static(110, 90, 130, 0)
	w.LabelColored(T("mods.installed", Args{"N": len(m.files)}), "LC", a.pal.Accent)
	if w.ButtonText(T("common.refresh")) {
		a.rescanMods(in)
	}
	if w.ButtonText(T("inst.openFolder")) {
		dir := filepath.Join(in.GameDir(), platform.DirFor(modKinds[m.kind]))
		os.MkdirAll(dir, 0o755)
		logs.OpenDefault(dir)
	}
	if w.ButtonText(T("mods.checkUpdates")) && !a.busy(T("task.checkingMods")) {
		key := a.settings.CurseForgeKey
		a.startTask(T("task.checkingMods"), func(ctx context.Context, rep func(string, int, int)) error {
			rep(T("task.checking", Args{"Name": in.Name}), 0, 1)
			ups, err := platform.CheckModUpdates(ctx, in, key)
			a.mu.Lock()
			m.updates = ups
			a.mu.Unlock()
			return err
		}, func(err error) {
			if err == nil {
				a.noticeLocked(fmt.Sprintf("%d update(s) available", len(m.updates)), false)
			}
		})
	}
	if len(m.updates) > 0 {
		w.Row(28).Static(0, 140)
		w.LabelColored(T("mods.updates", Args{"N": len(m.updates)}), "LC", a.pal.Warn)
		if w.ButtonText(T("mods.updateAll")) {
			ups := m.updates
			m.updates = nil
			a.startTask(T("task.updatingMods"), func(ctx context.Context, rep func(string, int, int)) error {
				for i, u := range ups {
					rep(T("task.updating", Args{"Name": u.File.Title}), i, len(ups))
					kind := platform.KindMod
					if strings.HasPrefix(u.File.Path, "resourcepacks/") {
						kind = platform.KindResourcePack
					} else if strings.HasPrefix(u.File.Path, "shaderpacks/") {
						kind = platform.KindShader
					}
					if err := platform.InstallFile(ctx, in, u.Newer, kind, u.File.Title); err != nil {
						return err
					}
				}
				return nil
			}, func(error) { m.scanned = "" })
		}
	}
	for i := range m.files {
		f := &m.files[i]
		w.Row(24).Static(24, 0, 70, 30)
		en := f.enabled
		if w.CheckboxText("", &en) {
			a.toggleMod(in, f, en)
		}
		label := f.name
		if f.title != "" {
			label = f.title + "  —  " + f.name
		}
		col := a.pal.Text
		if !f.enabled {
			col = a.pal.Dim
		}
		w.LabelColored(label, "LC", col)
		w.LabelColored(f.source, "RC", a.pal.Dim)
		if w.ButtonText("✕") {
			ff := *f
			a.askConfirm(T("mods.deleteTitle"), T("mods.deleteConfirm", Args{"File": ff.name}), func() {
				if err := os.Remove(filepath.Join(in.GameDir(), filepath.FromSlash(ff.rel))); err != nil {
					a.noticeLocked(T("mods.deleteError", Args{"File": ff.name, "Error": err.Error()}), true)
				} else {
					slog.Info("file deleted", "instance", in.Name, "file", ff.rel)
				}
				in.UntrackFile(ff.rel)
				in.Save()
				m.scanned = ""
			})
		}
	}
}

func (a *App) toggleMod(in *instance.Instance, f *localFile, enable bool) {
	oldPath := filepath.Join(in.GameDir(), filepath.FromSlash(f.rel))
	newRel := f.rel
	if enable {
		newRel = strings.TrimSuffix(f.rel, ".disabled")
	} else {
		newRel = f.rel + ".disabled"
	}
	if err := os.Rename(oldPath, filepath.Join(in.GameDir(), filepath.FromSlash(newRel))); err != nil {
		a.noticeLocked(err.Error(), true)
		return
	}
	a.mods.scanned = ""
}

func (a *App) modSearch(w *nucular.Window, in *instance.Instance) {
	m := &a.mods
	w.Row(28).Static(200, 0)
	w.LabelColored(T("mods.addFrom"), "LC", a.pal.Accent)
	w.Spacing(1)
	w.Row(28).Static(110, 110, 0, 80)
	if w.OptionText("Modrinth", m.source == 0) && m.source != 0 {
		m.source, m.results = 0, nil
	}
	if w.OptionText("CurseForge", m.source == 1) && m.source != 1 {
		m.source, m.results = 1, nil
	}
	ev := m.query.Edit(w)
	if (w.ButtonText(T("common.search")) || ev&nucular.EditCommitted != 0) && !m.loading {
		a.searchMods(in)
	}
	w.Row(20).Dynamic(1)
	w.LabelColored(T("mods.filtered", Args{"Minecraft": in.MCVersion, "Loader": in.LoaderLabel()}), "LC", a.pal.Dim)
	if m.loading {
		w.Row(24).Dynamic(1)
		w.Label(T("common.searching"), "LC")
	}
	if m.err != "" {
		w.Row(60).Dynamic(1)
		w.LabelWrapColored(m.err, a.pal.Err)
	}
	for _, p := range m.results {
		installed := false
		for _, f := range in.Files {
			if f.ProjectID == p.ID && f.Source == p.Source {
				installed = true
			}
		}
		w.Row(24).Static(0, 90)
		w.LabelColored(p.Title, "LC", a.pal.Text)
		if installed {
			w.LabelColored(T("mods.installedMark"), "CC", a.pal.OK)
		} else if w.ButtonText(T("mods.install")) {
			a.installMod(in, p)
		}
		w.Row(34).Dynamic(1)
		w.LabelWrapColored(T("mods.descLine", Args{"Description": p.Description, "Downloads": humanCount(p.Downloads)}), a.pal.Dim)
	}
}

func (a *App) searchMods(in *instance.Instance) {
	m := &a.mods
	m.loading, m.err = true, ""
	src := instance.SourceModrinth
	if m.source == 1 {
		src = instance.SourceCurseForge
	}
	q, key, kind := fieldText(m.query), a.settings.CurseForgeKey, modKinds[m.kind]
	loader := in.Loader
	if kind != platform.KindMod {
		loader = ""
	}
	mc := in.MCVersion
	go func() {
		res, err := platform.Get(src, key).Search(context.Background(), kind, q, mc, loader, 0)
		a.mu.Lock()
		m.loading, m.results = false, res
		if err != nil {
			m.err = err.Error()
		}
		a.mu.Unlock()
		a.wnd.Changed()
	}()
}

func (a *App) installMod(in *instance.Instance, p platform.Project) {
	m := &a.mods
	key, kind := a.settings.CurseForgeKey, modKinds[m.kind]
	a.startTask(T("task.installing", Args{"Name": p.Title}), func(ctx context.Context, rep func(string, int, int)) error {
		log := func(s string) { rep(s, 0, 1) }
		if p.Source == instance.SourceCurseForge {
			return platform.CurseForge{Key: key}.InstallModWithDeps(ctx, in, p.ID, p.Title, kind, log)
		}
		return platform.Modrinth{}.InstallModWithDeps(ctx, in, p.ID, p.Title, kind, log)
	}, func(error) { m.scanned = "" })
}
