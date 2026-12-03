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
	w.LabelColored(T("port.label"), "LC", a.pal.Dim)
	on := s.portable
	if w.CheckboxText(T("port.checkbox", Args{"Folder": config.PortableDir()}), &on) {
		a.askPortable(on)
	}

	switch {
	case mode == config.RootEnv:
		a.infoRow(w, T("port.envSet"), a.pal.Warn)
	case s.portable != (mode == config.RootPortable):
		target := config.DefaultRoot()
		if s.portable {
			target = config.PortableDir()
		}
		w.Row(28).Static(130, 0, 140)
		w.Spacing(1)
		w.LabelColored(T("port.restartRequired", Args{"Folder": target}), "LC", a.pal.Warn)
		if w.ButtonText(T("port.restartNow")) {
			a.restart()
		}
	default:
		a.infoRow(w, T("port.logs", Args{"Folder": config.LogsDir()}), a.pal.Dim)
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
		title = T("port.onTitle")
		text = T("port.onText", Args{"Portable": config.PortableDir(), "Current": cur})
	} else {
		title = T("port.offTitle")
		text = T("port.offText", Args{"Default": config.DefaultRoot(), "Portable": config.PortableDir()})
	}
	a.askConfirmWide(title, text, map[bool]string{true: T("port.enable"), false: T("port.disable")}[on], 620, func() {
		if err := config.SetPortable(on); err != nil {
			a.noticeLocked(T("port.error", Args{"Error": err.Error()}), true)
			return
		}
		a.setTab.portable = on
		a.noticeLocked(map[bool]string{true: T("port.willBeOn"), false: T("port.willBeOff")}[on], false)
	})
}

// restart starts a new launcher process and closes this window.
func (a *App) restart() {
	exe, err := os.Executable()
	if err != nil {
		a.noticeLocked(T("port.restartFailed", Args{"Error": err.Error()}), true)
		return
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	if err := cmd.Start(); err != nil {
		slog.Error("restart failed", "err", err)
		a.noticeLocked(T("port.restartFailed", Args{"Error": err.Error()}), true)
		return
	}
	slog.Info("restarting", "newPid", cmd.Process.Pid)
	go a.wnd.Close()
}
