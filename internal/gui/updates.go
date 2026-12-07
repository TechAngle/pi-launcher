package gui

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/rect"

	"pi/internal/config"
	"pi/internal/launcher"
	"pi/internal/logs"
	"pi/internal/update"
)

type updateState struct {
	checking bool
	latest   *update.Release // a newer release, if one was found
	msg      string          // result of the last check, shown in Settings
	msgErr   bool
	popup    bool     // open the "update available" dialog on the next frame
	lines    []string // dialog text, wrapped
}

// checkUpdates asks GitHub for the latest release. The automatic check at
// startup stays quiet unless there is something new (and not skipped);
// a manual check always reports its result.
func (a *App) checkUpdates(manual bool) {
	a.mu.Lock()
	if a.upd.checking {
		a.mu.Unlock()
		return
	}
	a.upd.checking = true
	a.upd.msg, a.upd.msgErr = T("upd.checking"), false
	a.mu.Unlock()
	a.wnd.Changed()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := update.Check(ctx, launcher.Version)

	a.mu.Lock()
	defer func() { a.mu.Unlock(); a.wnd.Changed() }()
	u := &a.upd
	u.checking = false
	switch {
	case errors.Is(err, update.ErrNoReleases):
		u.msg, u.msgErr = T("upd.noReleases"), false
	case err != nil:
		u.msg, u.msgErr = T("upd.failed", Args{"Error": err.Error()}), true
		if !manual {
			slog.Info("automatic update check skipped", "err", err)
			return
		}
	case r == nil:
		u.msg, u.msgErr = T("upd.latest", Args{"Version": launcher.Version}), false
	default:
		u.latest = r
		u.msg, u.msgErr = T("upd.available", Args{"Version": r.Version}), false
		slog.Info("update available", "current", launcher.Version, "latest", r.Version)
		if manual || r.Version != a.settings.SkipUpdate {
			u.popup = true
		}
	}
	if manual {
		a.showNotice(u.msg, u.msgErr)
	}
}

const updateDialogW = 600

// openUpdatePopup shows the release found by checkUpdates (mu held).
func (a *App) openUpdatePopup() {
	r := a.upd.latest
	if r == nil {
		return
	}
	text := T("upd.dialogText", Args{"Latest": r.Version, "Current": launcher.Version})
	if !r.Published.IsZero() {
		text += "\n" + T("upd.released", Args{"Date": r.Published.Local().Format("2006-01-02")})
	}
	if notes := releaseNotes(r.Notes, 12); notes != "" {
		text += "\n\n" + notes
	}
	face := a.wnd.Style().Font
	a.upd.lines = wrapText(face, text, a.sc(updateDialogW-40))
	st := a.wnd.Style()
	sc := a.settings.Scale
	sp := float64(st.NormalWindow.Spacing.Y) / sc
	lineH := float64(nucular.FontHeight(face)+a.sc(4))/sc + sp
	h := int(float64(len(a.upd.lines))*lineH + (8 + sp) + (32 + sp) + 2*float64(st.NormalWindow.Padding.Y)/sc + float64(nucular.FontHeight(face))/sc + 30)
	a.wnd.PopupOpen(T("upd.dialogTitle"), nucular.WindowTitle|nucular.WindowBorder|nucular.WindowMovable|nucular.WindowNoScrollbar,
		rect.Rect{X: 220, Y: 110, W: updateDialogW, H: h}, true, a.updatePopup)
}

func (a *App) updatePopup(w *nucular.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.upd.latest
	if r == nil {
		w.Close()
		return
	}
	lineH := nucular.FontHeight(w.Master().Style().Font) + a.sc(4)
	for _, l := range a.upd.lines {
		w.RowScaled(lineH).Dynamic(1)
		w.Label(l, "LC")
	}
	w.Row(8).Dynamic(1)
	w.Spacing(1)
	w.Row(32).Dynamic(4)
	if w.ButtonText(T("upd.download")) {
		a.openReleaseLink(r, true)
		w.Close()
	}
	if w.ButtonText(T("upd.releasePage")) {
		a.openReleaseLink(r, false)
		w.Close()
	}
	if w.ButtonText(T("upd.skip")) {
		a.settings.SkipUpdate = r.Version
		config.Save(a.settings)
		slog.Info("update skipped", "version", r.Version)
		w.Close()
	}
	later := w.ButtonText(T("upd.later"))
	if _, esc := a.dialogKeys(w); later || esc {
		w.Close()
	}
}

// openReleaseLink opens the zip download (or the release page) in the browser.
func (a *App) openReleaseLink(r *update.Release, download bool) {
	url := r.URL
	if download && r.AssetURL != "" {
		url = r.AssetURL
	}
	if err := logs.OpenDefault(url); err != nil {
		a.noticeLocked(T("notice.browserError", Args{"Error": err.Error()}), true)
	}
}

// releaseNotes keeps the first max non-empty lines of the Markdown notes,
// without heading/emphasis markers.
func releaseNotes(md string, max int) string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#"))
		l = strings.NewReplacer("**", "", "__", "", "`", "").Replace(l)
		if l == "" {
			continue
		}
		if len(out) == max {
			out = append(out, "…")
			break
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// updateSettings is the "Updates" section of the Settings tab.
func (a *App) updateSettings(w *nucular.Window) (changed bool) {
	cfg := &a.settings
	u := &a.upd
	a.heading(w, T("upd.heading"))
	w.Row(28).Static(130, 0)
	w.LabelColored(T("upd.version"), "LC", a.pal.Dim)
	w.Label(T("upd.versionLine", Args{"Name": launcher.Name, "Version": launcher.Version, "Repo": update.Repo}), "LC")
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	if w.CheckboxText(T("upd.atStart"), &cfg.CheckUpdates) {
		changed = true
	}
	w.Row(28).Static(130, 140, 0)
	w.Spacing(1)
	if u.checking {
		w.Label(T("upd.checkingShort"), "CC")
	} else if w.ButtonText(T("common.checkNow")) {
		go a.checkUpdates(true)
	}
	if u.msg != "" {
		col := a.pal.Dim
		if u.msgErr {
			col = a.pal.Err
		} else if u.latest != nil {
			col = a.pal.OK
		}
		w.LabelColored(u.msg, "LC", col)
	} else {
		w.Spacing(1)
	}
	if r := u.latest; r != nil {
		w.Row(28).Static(130, 140, 140, 0)
		w.Spacing(1)
		if w.ButtonText(T("upd.download")) {
			a.openReleaseLink(r, true)
		}
		if w.ButtonText(T("upd.releasePage")) {
			a.openReleaseLink(r, false)
		}
		if cfg.SkipUpdate == r.Version {
			w.LabelColored(T("upd.skipped"), "LC", a.pal.Dim)
		} else {
			w.Spacing(1)
		}
	}
	return changed
}
