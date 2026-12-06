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
		a.heading(w, T("inst.empty.title"))
		a.hint(w, 0, T("inst.empty.text", Args{"Tab": T("tab.create")}), a.pal.Text)
		w.Row(32).Static(200, 200)
		if w.ButtonText(T("inst.empty.new")) {
			a.tab = tabCreate
		}
		if w.ButtonText(T("inst.empty.browse")) {
			a.tab = tabModrinth
		}
		return
	}
	h := w.LayoutAvailableHeight() - a.sc(8)
	w.RowScaled(h).Static(300, 0)
	if lw := w.GroupBegin("inst-list", nucular.WindowBorder); lw != nil {
		a.instanceList(lw)
		lw.Row(30).Dynamic(2)
		if lw.ButtonText(T("common.refresh")) {
			a.reloadInstances()
			a.groups.load()
		}
		if lw.ButtonText(T("inst.groups")) {
			a.groups.editing = true
		}
		lw.GroupEnd()
	}
	if dw := w.GroupBegin("inst-details", 0); dw != nil {
		if a.groups.editing {
			a.groupEditor(dw)
		} else if in := a.selected(); in != nil {
			a.instanceDetails(dw, in)
		}
		dw.GroupEnd()
	}
}

func (a *App) instanceDetails(w *nucular.Window, in *instance.Instance) {
	a.heading(w, in.Name)
	format := T("inst.format.instance")
	if in.Format == instance.FormatFull {
		format = T("inst.format.full")
	}
	a.kv(w, T("inst.kv.format"), T("inst.fixed", Args{"Format": format}))
	a.kv(w, T("inst.kv.minecraft"), in.MCVersion)
	a.kv(w, T("inst.kv.loader"), in.LoaderLabel())
	src := T("inst.source." + in.Source)
	if in.PackVersion != "" {
		src += " · " + in.PackVersion
	}
	a.kv(w, T("inst.kv.source"), src)
	status := T("inst.status.notInstalled")
	if in.Installed {
		status = T("inst.status.installed", Args{"Version": in.VersionID})
	}
	a.kv(w, T("inst.kv.status"), status)
	if !in.LastPlayed.IsZero() {
		a.kv(w, T("inst.kv.lastPlayed"), in.LastPlayed.Format("2006-01-02 15:04"))
	}
	a.kv(w, T("inst.kv.folder"), in.Dir())

	// updates
	if in.Source != instance.SourceManual {
		w.Row(28).Static(260, 140, 0)
		if w.CheckboxText(T("inst.checkOnStart"), &in.CheckUpdates) {
			in.Save()
		}
		if w.ButtonText(T("common.checkNow")) && !a.busy(T("task.checking", Args{"Name": in.Name})) {
			a.checkPackUpdate(in)
		}
		if f := a.packUpdates[in.Dir()]; f != nil {
			w.LabelColored(T("inst.updateAvailable", Args{"Version": f.Name}), "LC", a.pal.Warn)
			w.Row(30).Static(260)
			if w.ButtonText(T("inst.updateTo", Args{"Version": f.VersionNumber})) {
				a.askConfirm(T("inst.updateTitle"), T("inst.updateConfirm", Args{"Instance": in.Name, "Version": f.Name}), func() {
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
		if w.ButtonText(T("common.stop")) {
			s.Kill()
		}
	} else if w.ButtonText(T("common.play")) {
		a.play(in)
	}
	if w.ButtonText(T("inst.installRepair")) && !a.busy(T("task.installing", Args{"Name": in.Name})) {
		a.startTask(T("task.installing", Args{"Name": in.Name}), func(ctx context.Context, rep func(string, int, int)) error {
			return launcher.Install(ctx, in, stages(rep), nil)
		}, nil)
	}
	if w.ButtonText(T("tab.mods")) {
		a.mods.selectInstance(in.Dir())
		a.tab = tabMods
	}
	if w.ButtonText(T("inst.openFolder")) {
		logs.OpenDefault(in.GameDir())
	}
	w.Row(34).Dynamic(4)
	if s := a.sessions[in.Dir()]; s != nil {
		if w.ButtonText(T("inst.gameLog")) {
			a.openLiveViewer(s)
		}
	} else if w.ButtonText(T("tab.logs")) {
		a.logsTab.selected = folderName(in)
		a.tab = tabLogs
	}
	if w.ButtonText(T("inst.copyCmd")) {
		w.SetClipboard(fmt.Sprintf(`"%s" --run-full --version %s --instance-name "%s"`, exePath(), in.MCVersion, in.Name))
		a.noticeLocked(T("inst.copied"), false)
	}
	w.Spacing(1)
	if !running && w.ButtonText(T("common.delete")) {
		a.askConfirm(T("inst.deleteTitle"), T("inst.deleteConfirm", Args{"Instance": in.Name}), func() {
			if err := in.Delete(); err != nil {
				a.noticeLocked(T("inst.deleteFailed", Args{"Error": err.Error()}), true)
			} else {
				a.noticeLocked(T("inst.deleted", Args{"Instance": in.Name}), false)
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
	a.heading(w, T("inst.settings"))
	a.groupPicker(w, in)
	w.Row(28).Static(130, 0)
	w.LabelColored(T("inst.java"), "LC", a.pal.Dim)
	javas := a.javaTab.installs
	items := []string{T("inst.javaAuto")}
	sel := 0
	for i, j := range javas {
		items = append(items, T("inst.javaItem", Args{"Version": j.Version, "Arch": j.Arch, "Path": j.Path}))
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
	w.LabelColored(T("inst.maxMem"), "LC", a.pal.Dim)
	mem := in.MaxMemoryMB
	if mem == 0 {
		mem = a.settings.MaxMemoryMB
	}
	if w.PropertyInt(T("inst.mb"), 512, &mem, 65536, 256, 64) {
		in.MaxMemoryMB = mem
		in.Save()
	}
	if in.MaxMemoryMB != 0 {
		if w.ButtonText(T("inst.useGlobal")) {
			in.MaxMemoryMB = 0
			in.Save()
		}
	}
	w.Row(28).Static(130, 0)
	w.LabelColored(T("inst.skins"), "LC", a.pal.Dim)
	on := !in.NoSkins
	if w.CheckboxText(T("inst.skinsOn"), &on) {
		in.NoSkins = !on
		in.Save()
	}
}

func folderName(in *instance.Instance) string {
	parts := strings.Split(strings.ReplaceAll(in.Dir(), "\\", "/"), "/")
	return parts[len(parts)-1]
}

// play launches the instance (called with mu held).
func (a *App) play(in *instance.Instance) {
	if s := a.sessions[in.Dir()]; s != nil && s.Running() {
		a.noticeLocked(T("play.already", Args{"Instance": in.Name}), true)
		return
	}
	if a.busy(T("task.launching", Args{"Instance": in.Name})) {
		return
	}
	user := a.settings.Username()
	a.startTask(T("task.launching", Args{"Instance": in.Name}), func(ctx context.Context, rep func(string, int, int)) error {
		sess, err := launcher.Launch(ctx, in, launcher.LaunchOptions{Username: user, OnLine: func(string) {}, Presence: T("presence.playing", Args{"Instance": in.Name}), Text: localize}, stages(rep), nil)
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
				a.noticeLocked(T("play.exited", Args{"Instance": in.Name, "Error": err.Error()}), true)
			} else {
				a.noticeLocked(T("play.closed", Args{"Instance": in.Name}), false)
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
	a.startTask(T("task.checking", Args{"Name": in.Name}), func(ctx context.Context, rep func(string, int, int)) error {
		rep(T("task.asking", Args{"Source": in.Source}), 0, 1)
		f, err := platform.CheckPackUpdate(ctx, in, key)
		if err != nil {
			return err
		}
		a.mu.Lock()
		if f != nil {
			a.packUpdates[in.Dir()] = f
			a.noticeLocked(T("inst.updateAvailable", Args{"Version": f.Name}), false)
		} else {
			delete(a.packUpdates, in.Dir())
		}
		a.mu.Unlock()
		return nil
	}, func(err error) {
		if err == nil && a.packUpdates[in.Dir()] == nil {
			a.noticeLocked(T("inst.upToDate", Args{"Instance": in.Name}), false)
		}
	})
}

func (a *App) updatePack(in *instance.Instance, f platform.File) {
	key := a.settings.CurseForgeKey
	workers := a.settings.Downloads
	a.startTask(T("task.updating", Args{"Name": in.Name}), func(ctx context.Context, rep func(string, int, int)) error {
		p := platform.Get(in.Source, key)
		platform.RemovePackFiles(in)
		if err := p.InstallPack(ctx, in, f, workers, stages(rep)); err != nil {
			return err
		}
		return launcher.Install(ctx, in, stages(rep), nil)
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
