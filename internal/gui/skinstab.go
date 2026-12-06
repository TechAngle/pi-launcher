package gui

import (
	"errors"
	"image"
	"os"
	"strings"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/rect"

	"pi/internal/skins"
)

type skinState struct {
	player  string // whose skin is shown; "" = the active player
	path    *nucular.TextEditor
	picking bool

	// the preview, made again when shown is not the player's current skin
	shown   string
	cur     skins.Skin
	preview *image.RGBA
	scale   int
}

// skinsTab lets every player name have its own skin and cape.
func (a *App) skinsTab(w *nucular.Window) {
	s := &a.skinTab
	if s.path == nil {
		s.path = newField("")
	}
	accounts := a.settings.Accounts
	if s.player == "" || !hasUser(accounts, s.player) {
		s.player = a.settings.Username()
	}
	a.heading(w, T("tab.skins"))

	w.Row(28).Static(130, 300)
	w.LabelColored(T("skins.player"), "LC", a.pal.Dim)
	sel := 0
	for i, n := range accounts {
		if n == s.player {
			sel = i
		}
	}
	if n := comboList(w, a, accounts, sel); n != sel {
		s.player = accounts[n]
	}

	scale := max(2, a.sc(6))
	if s.preview == nil || s.shown != s.player || s.scale != scale {
		s.cur = skins.Load(s.player)
		s.preview = skins.Preview(s.cur, scale, a.pal.Bg)
		s.shown, s.scale = s.player, scale
	}
	w.Row(8).Dynamic(1)
	w.Spacing(1)
	if s.cur.Skin != nil || s.cur.Cape != nil {
		ib := s.preview.Bounds()
		w.RowScaled(ib.Dy()).StaticScaled(a.sc(130), ib.Dx())
		w.Spacing(1)
		if bounds, out := w.Custom(0); out != nil {
			out.DrawImage(rect.Rect{X: bounds.X, Y: bounds.Y, W: ib.Dx(), H: ib.Dy()}, s.preview)
		}
	}
	if s.cur.Skin == nil {
		a.hint(w, 130, T("skins.none", Args{"Name": s.player}), a.pal.Dim)
	}
	w.Row(8).Dynamic(1)
	w.Spacing(1)

	if s.cur.Skin != nil {
		w.Row(28).Static(130, 180, 180)
		w.LabelColored(T("skins.model"), "LC", a.pal.Dim)
		slim := s.cur.Slim
		if w.OptionText(T("skins.classic"), !slim) {
			slim = false
		}
		if w.OptionText(T("skins.slim"), slim) {
			slim = true
		}
		if slim != s.cur.Slim {
			a.skinSaved(skins.SetSlim(s.player, slim), "")
		}
	}

	w.Row(28).Static(130, 0, 110)
	w.LabelColored(T("skins.file"), "LC", a.pal.Dim)
	s.path.Edit(w)
	if canPickFile {
		if w.ButtonText(T("skins.browse")) && !s.picking {
			s.picking = true
			go func() {
				p := pickFile(T("skins.pickTitle"), T("skins.pngFiles")+"|*.png")
				a.mu.Lock()
				s.picking = false
				if p != "" {
					setField(s.path, p)
				}
				a.mu.Unlock()
				a.wnd.Changed()
			}()
		}
	} else {
		w.Spacing(1)
	}
	w.Row(32).Static(130, 170, 170, 170, 170)
	w.Spacing(1)
	if w.ButtonText(T("skins.useSkin")) {
		if data, ok := a.readPNG(fieldText(s.path)); ok {
			a.skinSaved(skins.SetSkin(s.player, data, s.cur.Slim), "skins.skinSet")
		}
	}
	if w.ButtonText(T("skins.useCape")) {
		if data, ok := a.readPNG(fieldText(s.path)); ok {
			a.skinSaved(skins.SetCape(s.player, data), "skins.capeSet")
		}
	}
	if s.cur.Skin != nil {
		if w.ButtonText(T("skins.removeSkin")) {
			a.skinSaved(skins.RemoveSkin(s.player), "")
		}
	} else {
		w.Spacing(1)
	}
	if s.cur.Cape != nil && w.ButtonText(T("skins.removeCape")) {
		a.skinSaved(skins.RemoveCape(s.player), "")
	}
	w.Row(8).Dynamic(1)
	w.Spacing(1)
	a.hint(w, 0, T("skins.hint"), a.pal.Dim)
}

// readPNG reads the file in the path field, telling the user what is wrong.
func (a *App) readPNG(p string) ([]byte, bool) {
	p = strings.Trim(p, `"`)
	data, err := os.ReadFile(p)
	if err != nil || p == "" {
		a.noticeLocked(T("skins.notFound", Args{"Path": p}), true)
		return nil, false
	}
	return data, true
}

// skinSaved reports the result of a change and refreshes the preview.
func (a *App) skinSaved(err error, okMsg string) {
	s := &a.skinTab
	s.preview = nil
	var size *skins.SizeError
	switch {
	case errors.As(err, &size) && size.Cape:
		a.noticeLocked(T("skins.badCapeSize", Args{"Width": size.Width, "Height": size.Height}), true)
	case errors.As(err, &size):
		a.noticeLocked(T("skins.badSkinSize", Args{"Width": size.Width, "Height": size.Height}), true)
	case errors.Is(err, skins.ErrNotPNG):
		a.noticeLocked(T("skins.notPNG", Args{"Path": fieldText(s.path)}), true)
	case err != nil:
		a.noticeLocked(T("skins.saveError", Args{"Error": err.Error()}), true)
	case okMsg != "":
		a.noticeLocked(T(okMsg, Args{"Name": s.player}), false)
		setField(s.path, "")
	}
}
