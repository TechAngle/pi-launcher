package gui

import (
	"context"
	"fmt"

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
			a.noticeLocked(fmt.Sprintf("Found %d Java installation(s)", len(list)), false)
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
	a.heading(w, "Java installations")
	w.Row(44).Dynamic(1)
	w.LabelWrapColored("PI Launcher scans JAVA_HOME, PATH, the Windows registry, vendor folders (Adoptium, Zulu, Microsoft, Liberica, Corretto…), Minecraft launcher runtimes and other launchers' Java folders. By default the right Java version is picked automatically for every Minecraft version.", a.pal.Dim)
	w.Row(32).Static(160, 0)
	if j.scanning {
		w.Label("Scanning…", "CC")
	} else if w.ButtonText("Scan for Java") {
		a.loadJavas(true)
	}
	w.Spacing(1)

	w.Row(28).Dynamic(1)
	if w.OptionText("Automatic (pick the Java each Minecraft version needs)", a.settings.DefaultJava == "") {
		if a.settings.DefaultJava != "" {
			a.settings.DefaultJava = ""
			config.Save(a.settings)
		}
	}
	w.Row(24).Static(30, 90, 90, 230, 0)
	w.Spacing(1)
	w.LabelColored("Version", "LC", a.pal.Dim)
	w.LabelColored("Arch", "LC", a.pal.Dim)
	w.LabelColored("Found via", "LC", a.pal.Dim)
	w.LabelColored("Path", "LC", a.pal.Dim)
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
		w.LabelColored("No Java found. Install e.g. Eclipse Temurin 21 (and 8 / 17 for older versions) and scan again.", "LC", a.pal.Warn)
	}

	w.Row(14).Dynamic(1)
	w.Spacing(1)
	w.Row(28).Static(160, 0, 100)
	w.Label("Add java executable:", "LC")
	j.custom.Edit(w)
	if w.ButtonText("Add") {
		path := fieldText(j.custom)
		go func() {
			in, err := java.Probe(context.Background(), path)
			a.mu.Lock()
			if err != nil {
				a.noticeLocked("Not a working java: "+path, true)
			} else {
				in.Source = "manual"
				j.installs = append(j.installs, *in)
				a.settings.DefaultJava = in.Path
				config.Save(a.settings)
				a.noticeLocked("Added Java "+in.Version, false)
			}
			a.mu.Unlock()
			a.wnd.Changed()
		}()
	}
}
