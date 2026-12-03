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
