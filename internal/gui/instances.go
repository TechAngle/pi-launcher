package gui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/aarzilli/nucular"

	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/logs"
	"pi/internal/platform"
)

func (a *App) instancesTab(w *nucular.Window) {
	if len(a.instances) == 0 {
		a.heading(w, "No instances yet")
		w.Row(60).Dynamic(1)
		w.LabelWrap("Create one on the \"New instance\" tab, or install a modpack from Modrinth or CurseForge.")
		w.Row(32).Static(200, 200)
		if w.ButtonText("+ New instance") {
			a.tab = tabCreate
		}
		if w.ButtonText("Browse Modrinth") {
			a.tab = tabModrinth
		}
		return
	}
	h := w.LayoutAvailableHeight() - a.sc(8)
	w.RowScaled(h).Static(300, 0)
	if lw := w.GroupBegin("inst-list", nucular.WindowBorder); lw != nil {
		for _, in := range a.instances {
			lw.Row(26).Dynamic(1)
			sel := in.Dir() == a.selInst
			mark := "  "
			if s := a.sessions[in.Dir()]; s != nil && s.Running() {
				mark = "● "
			} else if a.packUpdates[in.Dir()] != nil {
				mark = "↑ "
			}
			if lw.SelectableLabel(mark+in.Name, "LC", &sel) {
				a.selInst = in.Dir()
			}
			lw.Row(18).Dynamic(1)
			lw.LabelColored(fmt.Sprintf("     %s · %s · %s", in.MCVersion, in.LoaderLabel(), in.Format), "LC", a.pal.Dim)
		}
		lw.Row(30).Dynamic(1)
		if lw.ButtonText("Refresh") {
			a.reloadInstances()
		}
		lw.GroupEnd()
	}
	if dw := w.GroupBegin("inst-details", 0); dw != nil {
		if in := a.selected(); in != nil {
			a.instanceDetails(dw, in)
		}
		dw.GroupEnd()
	}
}

func (a *App) instanceDetails(w *nucular.Window, in *instance.Instance) {
	a.heading(w, in.Name)
	format := "Instance — game files only, shared runtime"
	if in.Format == instance.FormatFull {
		format = "Full — standalone copy of the version"
	}
	a.kv(w, "Format", format+" (fixed)")
	a.kv(w, "Minecraft", in.MCVersion)
	a.kv(w, "Loader", in.LoaderLabel())
	src := map[string]string{instance.SourceManual: "Built manually", instance.SourceModrinth: "Modrinth modpack", instance.SourceCurseForge: "CurseForge modpack"}[in.Source]
	if in.PackVersion != "" {
		src += " · " + in.PackVersion
	}
	a.kv(w, "Source", src)
	status := "Not installed yet (installs on first launch)"
	if in.Installed {
		status = "Installed · " + in.VersionID
	}
	a.kv(w, "Status", status)
	if !in.LastPlayed.IsZero() {
		a.kv(w, "Last played", in.LastPlayed.Format("2006-01-02 15:04"))
	}
	a.kv(w, "Folder", in.Dir())

	// updates
	if in.Source != instance.SourceManual {
		w.Row(28).Static(260, 140, 0)
		if w.CheckboxText("Check for updates on start", &in.CheckUpdates) {
			in.Save()
		}
		if w.ButtonText("Check now") && !a.busy("Checking "+in.Name) {
			a.checkPackUpdate(in)
		}
		if f := a.packUpdates[in.Dir()]; f != nil {
			w.LabelColored("Update available: "+f.Name, "LC", a.pal.Warn)
			w.Row(30).Static(260)
			if w.ButtonText("Update modpack to " + f.VersionNumber) {
				a.askConfirm("Update modpack", "Update "+in.Name+" to "+f.Name+"? Files installed by the old pack version are replaced; your saves and own mods are kept.", func() {
					a.updatePack(in, *f)
				})
			}
		} else {
			w.Spacing(1)
		}
	}

	// actions
	w.Row(10).Dynamic(1)
	w.Spacing(1)
	w.Row(34).Dynamic(4)
	running := false
	if s := a.sessions[in.Dir()]; s != nil && s.Running() {
		running = true
		if w.ButtonText("■ Stop") {
			s.Kill()
		}
	} else if w.ButtonText("▶ Play") {
		a.play(in)
	}
	if w.ButtonText("Install / repair") && !a.busy("Installing "+in.Name) {
		a.startTask("Installing "+in.Name, func(ctx context.Context, rep func(string, int, int)) error {
			return launcher.Install(ctx, in, rep, nil)
		}, nil)
	}
	if w.ButtonText("Mods") {
		a.mods.selectInstance(in.Dir())
		a.tab = tabMods
	}
	if w.ButtonText("Open folder") {
		logs.OpenDefault(in.GameDir())
	}
	w.Row(34).Dynamic(4)
	if s := a.sessions[in.Dir()]; s != nil {
		if w.ButtonText("Game log") {
			a.openLiveViewer(s)
		}
	} else if w.ButtonText("Logs") {
		a.logsTab.selected = folderName(in)
		a.tab = tabLogs
	}
	if w.ButtonText("Copy run command") {
		w.SetClipboard(fmt.Sprintf(`"%s" --run-full --version %s --instance-name "%s"`, exePath(), in.MCVersion, in.Name))
		a.noticeLocked("CLI command copied to the clipboard", false)
	}
	w.Spacing(1)
	if !running && w.ButtonText("Delete") {
		a.askConfirm("Delete instance", "Delete \""+in.Name+"\" and all of its files (worlds included)? This cannot be undone.", func() {
			if err := in.Delete(); err != nil {
				a.noticeLocked("Delete failed: "+err.Error(), true)
			} else {
				a.noticeLocked("Deleted "+in.Name, false)
			}
			a.selInst = ""
			a.reloadInstances()
		})
	} else if running {
		w.Spacing(1)
	}

	// per-instance overrides
	w.Row(12).Dynamic(1)
	w.Spacing(1)
	a.heading(w, "Instance settings")
	w.Row(28).Static(130, 0)
	w.LabelColored("Java", "LC", a.pal.Dim)
	javas := a.javaTab.installs
	items := []string{"Use launcher setting / automatic"}
	sel := 0
	for i, j := range javas {
		items = append(items, fmt.Sprintf("Java %s (%s) — %s", j.Version, j.Arch, j.Path))
		if j.Path == in.JavaPath {
			sel = i + 1
		}
	}
	if n := comboList(w, a, items, sel); n != sel {
		if n == 0 {
			in.JavaPath = ""
		} else {
			in.JavaPath = javas[n-1].Path
		}
		in.Save()
	}
	w.Row(28).Static(130, 300, 0)
	w.LabelColored("Max memory", "LC", a.pal.Dim)
	mem := in.MaxMemoryMB
	if mem == 0 {
		mem = a.settings.MaxMemoryMB
	}
	if w.PropertyInt("MB:", 512, &mem, 65536, 256, 64) {
		in.MaxMemoryMB = mem
		in.Save()
	}
	if in.MaxMemoryMB != 0 {
		if w.ButtonText("Use global") {
			in.MaxMemoryMB = 0
			in.Save()
		}
	}
}

func folderName(in *instance.Instance) string {
	parts := strings.Split(strings.ReplaceAll(in.Dir(), "\\", "/"), "/")
	return parts[len(parts)-1]
}

// play launches the instance (called with mu held).
func (a *App) play(in *instance.Instance) {
	if s := a.sessions[in.Dir()]; s != nil && s.Running() {
		a.noticeLocked(in.Name+" is already running", true)
		return
	}
	if a.busy("Launching " + in.Name) {
		return
	}
	user := a.settings.Username()
	a.startTask("Launching "+in.Name, func(ctx context.Context, rep func(string, int, int)) error {
		sess, err := launcher.Launch(ctx, in, launcher.LaunchOptions{Username: user, OnLine: func(string) {}}, rep, nil)
		if err != nil {
			return err
		}
		a.mu.Lock()
		a.sessions[in.Dir()] = sess
		a.mu.Unlock()
		go func() {
			<-sess.Done()
			a.mu.Lock()
			if err := sess.Err(); err != nil {
				a.noticeLocked(in.Name+" exited: "+err.Error()+" (see the log)", true)
			} else {
				a.noticeLocked(in.Name+" closed", false)
			}
			a.mu.Unlock()
			a.wnd.Changed()
		}()
		return nil
	}, func(err error) {
		if err == nil {
			a.reloadInstances()
		}
	})
}

func (a *App) checkPackUpdate(in *instance.Instance) {
	key := a.settings.CurseForgeKey
	a.startTask("Checking "+in.Name, func(ctx context.Context, rep func(string, int, int)) error {
		rep("Asking "+in.Source, 0, 1)
		f, err := platform.CheckPackUpdate(ctx, in, key)
		if err != nil {
			return err
		}
		a.mu.Lock()
		if f != nil {
			a.packUpdates[in.Dir()] = f
			a.noticeLocked("Update available: "+f.Name, false)
		} else {
			delete(a.packUpdates, in.Dir())
		}
		a.mu.Unlock()
		return nil
	}, func(err error) {
		if err == nil && a.packUpdates[in.Dir()] == nil {
			a.noticeLocked(in.Name+" is up to date", false)
		}
	})
}

func (a *App) updatePack(in *instance.Instance, f platform.File) {
	key := a.settings.CurseForgeKey
	workers := a.settings.Downloads
	a.startTask("Updating "+in.Name, func(ctx context.Context, rep func(string, int, int)) error {
		p := platform.Get(in.Source, key)
		platform.RemovePackFiles(in)
		if err := p.InstallPack(ctx, in, f, workers, platform.Reporter(rep)); err != nil {
			return err
		}
		return launcher.Install(ctx, in, rep, nil)
	}, func(err error) {
		if err == nil {
			delete(a.packUpdates, in.Dir())
		}
	})
}

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		return "pi-launcher"
	}
	return p
}
