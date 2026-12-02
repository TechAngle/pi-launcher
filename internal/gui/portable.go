package gui

import (
	"image/color"
	"log/slog"
	"os"
	"os/exec"

	"github.com/aarzilli/nucular"

	"pi/internal/config"
)

// portableSettings is the "Portable mode" part of the Folders section.
func (a *App) portableSettings(w *nucular.Window) {
	s := &a.setTab
	mode := config.RootMode()

	w.Row(28).Static(130, 0)
	w.LabelColored("Portable mode", "LC", a.pal.Dim)
	on := s.portable
	if w.CheckboxText("Keep all launcher data next to the launcher, in "+config.PortableDir(), &on) {
		a.askPortable(on)
	}

	switch {
	case mode == config.RootEnv:
		a.infoRow(w, "PI_LAUNCHER_HOME is set, so it decides the data folder; portable mode only applies without it.", a.pal.Warn)
	case s.portable != (mode == config.RootPortable):
		target := config.DefaultRoot()
		if s.portable {
			target = config.PortableDir()
		}
		w.Row(28).Static(130, 0, 140)
		w.Spacing(1)
		w.LabelColored("Restart required: after restarting, data is read from "+target, "LC", a.pal.Warn)
		if w.ButtonText("Restart now") {
			a.restart()
		}
	default:
		a.infoRow(w, "Logs: "+config.LogsDir(), a.pal.Dim)
	}
}

func (a *App) infoRow(w *nucular.Window, text string, col color.RGBA) {
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	w.LabelColored(text, "LC", col)
}

// askPortable shows the caution before turning portable mode on or off.
func (a *App) askPortable(on bool) {
	cur := config.Root()
	var title, text string
	if on {
		title = "Turn on portable mode"
		text = "Caution: after restarting, PI Launcher will look for ALL its files " +
			"(settings, usernames, instances with their worlds, logs, cache) in the local folder\n" +
			"    " + config.PortableDir() + "\n" +
			"instead of the default one\n" +
			"    " + cur + "\n\n" +
			"Nothing is moved or deleted. Your current instances stay in the old folder and won't show up " +
			"until you copy them into the new one (or turn portable mode off again). " +
			"A portable.txt file is created next to the launcher. A restart is required."
	} else {
		title = "Turn off portable mode"
		text = "Caution: after restarting, PI Launcher will look for all its files in the default folder\n" +
			"    " + config.DefaultRoot() + "\n" +
			"instead of the local one\n" +
			"    " + config.PortableDir() + "\n\n" +
			"Nothing is moved or deleted; the local data folder stays where it is. " +
			"portable.txt next to the launcher is removed. A restart is required."
	}
	a.askConfirmWide(title, text, map[bool]string{true: "Enable", false: "Disable"}[on], 620, func() {
		if err := config.SetPortable(on); err != nil {
			a.noticeLocked("Portable mode: "+err.Error(), true)
			return
		}
		a.setTab.portable = on
		a.noticeLocked("Portable mode will be "+map[bool]string{true: "on", false: "off"}[on]+" after a restart", false)
	})
}

// restart starts a new launcher process and closes this window.
func (a *App) restart() {
	exe, err := os.Executable()
	if err != nil {
		a.noticeLocked("Restart failed: "+err.Error(), true)
		return
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	if err := cmd.Start(); err != nil {
		slog.Error("restart failed", "err", err)
		a.noticeLocked("Restart failed: "+err.Error(), true)
		return
	}
	slog.Info("restarting", "newPid", cmd.Process.Pid)
	go a.wnd.Close()
}
