package gui

import (
	"context"

	"github.com/aarzilli/nucular"

	"pi/internal/config"
	"pi/internal/java"
	"pi/internal/launcher"
)

type javaState struct {
	installs []java.Install
	scanning bool
	loaded   bool
	custom   *nucular.TextEditor

	// downloadable Java builds
	runtimes  []java.Runtime
	rtLoading bool
	rtErr     error
}

func (a *App) loadRuntimes() {
	j := &a.javaTab
	if j.rtLoading {
		return
	}
	j.rtLoading, j.rtErr = true, nil
	go func() {
		list, err := java.Runtimes(context.Background())
		if list == nil {
			list = []java.Runtime{} // loaded, even if there is nothing for this computer
		}
		a.mu.Lock()
		j.runtimes, j.rtErr, j.rtLoading = list, err, false
		a.mu.Unlock()
		a.wnd.Changed()
	}()
}

// installJava downloads Java major (called with mu held).
func (a *App) installJava(major int) {
	title := T("task.java", Args{"Version": major})
	if a.busy(title) {
		return
	}
	a.startTask(title, func(ctx context.Context, rep func(string, int, int)) error {
		_, err := launcher.InstallJava(ctx, major, stages(rep))
		return err
	}, func(err error) {
		if err == nil {
			a.loadJavas(false)
		}
	})
}

// hasDownloaded reports whether the launcher downloaded Java major already.
func (j *javaState) hasDownloaded(major int) bool {
	for _, in := range j.installs {
		if in.Source == "PI Launcher" && in.Major == major {
			return true
		}
	}
	return false
}

func (a *App) loadJavas(rescan bool) {
	if a.javaTab.scanning {
		return
	}
	a.javaTab.scanning = true
	go func() {
		var list []java.Install
		if rescan {
			list = launcher.ScanJava(context.Background())
		} else {
			list = launcher.Javas(context.Background())
		}
		a.mu.Lock()
		a.javaTab.installs, a.javaTab.scanning, a.javaTab.loaded = list, false, true
		if rescan {
			a.noticeLocked(T("java.found", Args{"N": len(list)}), false)
		}
		a.mu.Unlock()
		a.wnd.Changed()
	}()
}

func (a *App) javaTabUI(w *nucular.Window) {
	j := &a.javaTab
	if j.custom == nil {
		j.custom = newField("")
	}
	if !j.loaded {
		a.loadJavas(false)
	}
	a.heading(w, T("java.title"))
	a.hint(w, 0, T("java.hint"), a.pal.Dim)
	w.Row(32).Static(160, 0)
	if j.scanning {
		w.Label(T("java.scanning"), "CC")
	} else if w.ButtonText(T("java.scan")) {
		a.loadJavas(true)
	}
	w.Spacing(1)

	w.Row(28).Dynamic(1)
	if w.OptionText(T("java.auto"), a.settings.DefaultJava == "") {
		if a.settings.DefaultJava != "" {
			a.settings.DefaultJava = ""
			config.Save(a.settings)
		}
	}
	w.Row(24).Static(30, 90, 90, 230, 0)
	w.Spacing(1)
	w.LabelColored(T("upd.version"), "LC", a.pal.Dim)
	w.LabelColored(T("java.arch"), "LC", a.pal.Dim)
	w.LabelColored(T("java.foundVia"), "LC", a.pal.Dim)
	w.LabelColored(T("java.path"), "LC", a.pal.Dim)
	for _, in := range j.installs {
		w.Row(26).Static(30, 90, 90, 230, 0)
		if w.OptionText("", a.settings.DefaultJava == in.Path) && a.settings.DefaultJava != in.Path {
			a.settings.DefaultJava = in.Path
			config.Save(a.settings)
		}
		w.LabelColored(in.Version, "LC", a.pal.Accent)
		w.Label(in.Arch, "LC")
		w.Label(in.Source, "LC")
		w.Label(in.Path, "LC")
	}
	if len(j.installs) == 0 && !j.scanning {
		w.Row(24).Dynamic(1)
		w.LabelColored(T("java.none"), "LC", a.pal.Warn)
	}

	// downloads
	w.Row(14).Dynamic(1)
	w.Spacing(1)
	a.heading(w, T("java.download"))
	w.Row(28).Dynamic(1)
	auto := !a.settings.NoAutoJava
	if w.CheckboxText(T("java.autoDownload"), &auto) {
		a.settings.NoAutoJava = !auto
		config.Save(a.settings)
	}
	switch {
	case j.runtimes == nil && j.rtErr == nil && !j.rtLoading:
		a.loadRuntimes()
	case j.rtLoading:
		w.Row(28).Dynamic(1)
		w.LabelColored(T("common.loading"), "LC", a.pal.Dim)
	case j.rtErr != nil:
		w.Row(28).Static(0, 120)
		w.LabelColored(T("java.runtimesError", Args{"Error": j.rtErr.Error()}), "LC", a.pal.Warn)
		if w.ButtonText(T("common.retry")) {
			a.loadRuntimes()
		}
	default:
		w.Row(32).Static(repeat(130, len(j.runtimes))...)
		for _, rt := range j.runtimes {
			label := T("java.major", Args{"Version": rt.Major})
			if j.hasDownloaded(rt.Major) {
				label += " ✓"
			}
			if w.ButtonText(label) {
				a.installJava(rt.Major)
			}
		}
	}
	a.hint(w, 0, T("java.downloadHint", Args{"Folder": launcher.JavaDir()}), a.pal.Dim)

	w.Row(14).Dynamic(1)
	w.Spacing(1)
	w.Row(28).Static(160, 0, 100)
	w.Label(T("java.add"), "LC")
	j.custom.Edit(w)
	if w.ButtonText(T("users.add")) {
		path := fieldText(j.custom)
		go func() {
			in, err := java.Probe(context.Background(), path)
			a.mu.Lock()
			if err != nil {
				a.noticeLocked(T("java.notWorking", Args{"Path": path}), true)
			} else {
				in.Source = "manual"
				j.installs = append(j.installs, *in)
				a.settings.DefaultJava = in.Path
				config.Save(a.settings)
				a.noticeLocked(T("java.added", Args{"Version": in.Version}), false)
			}
			a.mu.Unlock()
			a.wnd.Changed()
		}()
	}
}

func repeat(n, times int) []int {
	out := make([]int, times)
	for i := range out {
		out[i] = n
	}
	return out
}
