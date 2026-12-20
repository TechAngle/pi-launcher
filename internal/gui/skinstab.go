package gui

import (
	"context"
	"errors"
	"image"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/rect"
	nstyle "github.com/aarzilli/nucular/style"
	"golang.org/x/mobile/event/mouse"

	"pi/internal/config"
	"pi/internal/logs"
	"pi/internal/skins"
)

type skinState struct {
	player  string // whose skin is shown; "" = the active player
	path    *nucular.TextEditor
	picking bool

	cur    skins.Skin // the player's skin on this PC (Slim may be unsaved)
	curFor string     // whose skin cur is; "" = read it again

	// the chosen file, previewed before it is applied
	pickedPath string
	picked     []byte
	pickedKind int // pickedNone, pickedSkin or pickedCape

	// the 3D view; model is nil when it must be made again
	model     *skins.Model
	modelKey  string
	fromEly   bool // the view shows the Ely.by skin
	frame     *image.RGBA
	frameKey  [4]float64 // yaw, pitch, width, height of frame
	yaw       float64
	pitch     float64
	dragging  bool
	lastFrame time.Time
	lastInput time.Time // the mouse last moved; turning stops a while after

	ely map[string]*elyLookup // by lower-case player name
}

// spinFor is how many seconds the player keeps turning after the mouse moved.
const spinFor = 10.0

const (
	pickedNone = iota
	pickedSkin
	pickedCape
)

// elyLookup is a player's skin on Ely.by, as far as it is known.
type elyLookup struct {
	busy bool
	r    skins.Remote
	err  error
	gen  int // counts the lookups, so the view knows when to change
}

// skinsTab lets every player name have its own skin and cape, shows it in
// 3D and tells whether others can see it (through Ely.by).
func (a *App) skinsTab(w *nucular.Window) {
	s := &a.skinTab
	if s.path == nil {
		s.path = newField("")
		s.yaw, s.pitch = -0.45, 0.22
		s.ely = map[string]*elyLookup{}
		s.lastInput = time.Now()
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
	if s.curFor != s.player {
		s.cur, s.curFor, s.model = skins.Load(s.player), s.player, nil
	}

	a.pickedFile(fieldText(s.path))
	e := a.elyLookup(s.player, false)
	key := s.player + "\x00" + s.pickedPath
	if e != nil {
		key += "\x00" + strconv.Itoa(e.gen)
	}
	if s.model == nil || s.modelKey != key {
		s.model, s.modelKey, s.frame = a.makeModel(e), key, nil
	}

	w.Row(8).Dynamic(1)
	w.Spacing(1)
	vw, vh := a.sc(230), a.sc(340)
	w.RowScaled(vh).StaticScaled(a.sc(130), vw, 0)
	w.Spacing(1)
	a.skinView(w)
	if side := w.GroupBegin("skin-side", 0); side != nil {
		a.skinSide(side, e)
		side.GroupEnd()
	}

	w.Row(22).Static(130, 0)
	w.Spacing(1)
	switch {
	case s.pickedKind != pickedNone:
		w.LabelColored(T("skins.previewPicked"), "LC", a.pal.Accent)
	case !s.model.Empty():
		w.LabelColored(T("skins.dragToTurn"), "LC", a.pal.Dim)
	default:
		w.LabelColored(T("skins.none", Args{"Name": s.player}), "LC", a.pal.Dim)
	}
	w.Row(8).Dynamic(1)
	w.Spacing(1)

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

// skinView draws the turning player; dragging turns it by hand.
func (a *App) skinView(w *nucular.Window) {
	s := &a.skinTab
	bounds, out := w.Custom(nstyle.WidgetStateInactive)
	if out == nil {
		return
	}
	now := time.Now()
	dt := min(now.Sub(s.lastFrame).Seconds(), 0.1)
	s.lastFrame = now
	m := &w.Input().Mouse
	if m.Delta != (image.Point{}) || m.Buttons[mouse.ButtonLeft].Clicked {
		s.lastInput = now
	}
	if m.IsClickDownInRect(mouse.ButtonLeft, bounds, true) {
		s.dragging = true
	}
	if s.dragging && !m.Down(mouse.ButtonLeft) {
		s.dragging = false
	}
	switch {
	case s.dragging:
		s.yaw -= float64(m.Delta.X) * 0.012
		s.pitch = math.Max(-0.6, math.Min(0.9, s.pitch+float64(m.Delta.Y)*0.01))
	case !s.model.Empty():
		// turn slowly by itself while someone uses the window, slowing down
		// and stopping a while after the mouse last moved (every frame
		// redraws the whole window, which costs)
		idle := now.Sub(s.lastInput).Seconds()
		if speed := 0.55 * math.Min(1, math.Max(0, (spinFor-idle)/2)); speed > 0 {
			s.yaw -= dt * speed
			a.spin.Store(true)
		}
	}
	s.yaw = math.Mod(s.yaw, 2*math.Pi)
	if s.model == nil || s.model.Empty() {
		return
	}
	k := [4]float64{s.yaw, s.pitch, float64(bounds.W), float64(bounds.H)}
	if s.frame == nil || s.frameKey != k {
		s.frame, s.frameKey = s.model.View(bounds.W, bounds.H, s.yaw, s.pitch, a.pal.Bg), k
	}
	out.DrawImage(rect.Rect{X: bounds.X, Y: bounds.Y, W: bounds.W, H: bounds.H}, s.frame)
}

// skinSide is the panel beside the view: the model and the Ely.by sharing.
func (a *App) skinSide(w *nucular.Window, e *elyLookup) {
	s := &a.skinTab
	if s.cur.Skin != nil || s.pickedKind == pickedSkin {
		w.Row(24).Dynamic(1)
		w.LabelColored(T("skins.model"), "LC", a.pal.Dim)
		w.Row(26).Static(170, 170)
		slim := s.cur.Slim
		if w.OptionText(T("skins.classic"), !slim) {
			slim = false
		}
		if w.OptionText(T("skins.slim"), slim) {
			slim = true
		}
		if slim != s.cur.Slim {
			s.cur.Slim = slim
			if s.cur.Skin != nil {
				a.skinSaved(skins.SetSlim(s.player, slim), "")
			}
			s.model = nil
		}
		w.Row(10).Dynamic(1)
		w.Spacing(1)
	}

	w.Row(24).Dynamic(1)
	w.LabelColored(T("skins.ely.title"), "LC", a.pal.Accent)
	w.Row(26).Dynamic(1)
	on := skins.ElyByEnabled()
	if w.CheckboxText(T("skins.ely.use"), &on) {
		a.settings.NoElyBy = !on
		if err := config.Save(a.settings); err != nil {
			a.noticeLocked(T("notice.saveSettingsError", Args{"Error": err.Error()}), true)
		}
		s.model = nil
		delete(s.ely, strings.ToLower(s.player))
	}
	if !on {
		a.hint(w, 0, T("skins.ely.off"), a.pal.Dim)
		return
	}
	name := Args{"Name": s.player}
	var msg string
	col := a.pal.Dim
	upload := false
	switch {
	case e == nil || e.busy:
		msg = T("skins.ely.checking", name)
	case e.err != nil:
		msg, col = T("skins.ely.error", Args{"Error": e.err.Error()}), a.pal.Err
	default:
		switch skins.Compare(s.cur, e.r) {
		case skins.SharedYes:
			msg, col = T("skins.ely.shared", name), a.pal.OK
		case skins.SharedElyOnly:
			msg, col = T("skins.ely.elyOnly", name), a.pal.OK
		case skins.SharedLocal:
			msg, col, upload = T("skins.ely.localOnly", name), a.pal.Warn, true
		case skins.SharedDiffers:
			msg, col, upload = T("skins.ely.differs", name), a.pal.Warn, true
		default:
			msg, upload = T("skins.ely.none", name), true
		}
	}
	a.hint(w, 0, msg, col)
	w.Row(8).Dynamic(1)
	w.Spacing(1)
	w.Row(30).Static(170, 170)
	if upload {
		if w.ButtonText(T("skins.ely.upload")) {
			if err := logs.OpenDefault(skins.ElyByUpload); err != nil {
				a.noticeLocked(T("notice.openFileError", Args{"Error": err.Error()}), true)
			} else if s.cur.Skin != nil {
				// the file to upload, at hand
				logs.OpenDefault(skins.PlayerDir(s.player))
			}
		}
	}
	if e != nil && !e.busy && w.ButtonText(T("skins.ely.recheck")) {
		a.elyLookup(s.player, true)
	}
	if upload {
		w.Row(6).Dynamic(1)
		w.Spacing(1)
		a.hint(w, 0, T("skins.ely.uploadHint", name), a.pal.Dim)
	}
}

// elyLookup returns what is known of name's Ely.by skin and starts looking
// it up when nothing is (or again, if fresh). nil when Ely.by is off.
func (a *App) elyLookup(name string, fresh bool) *elyLookup {
	if !skins.ElyByEnabled() || name == "" {
		return nil
	}
	s := &a.skinTab
	k := strings.ToLower(name)
	e := s.ely[k]
	if e != nil && (e.busy || !fresh) {
		return e
	}
	if e == nil {
		e = &elyLookup{}
		s.ely[k] = e
	}
	e.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		r, err := skins.ElyBy(ctx, name, fresh)
		cancel()
		a.mu.Lock()
		e.busy, e.r, e.err = false, r, err
		e.gen++
		a.mu.Unlock()
		a.wnd.Changed()
	}()
	return e
}

// pickedFile reads the file in the path field when it changes, to preview it.
func (a *App) pickedFile(p string) {
	s := &a.skinTab
	if p == s.pickedPath {
		return
	}
	s.pickedPath, s.picked, s.pickedKind = p, nil, pickedNone
	p = strings.Trim(p, `"`)
	if st, err := os.Stat(p); err != nil || st.IsDir() || st.Size() > 1<<20 {
		return
	}
	data, err := os.ReadFile(p)
	switch {
	case err != nil:
	case skins.CheckSkin(data) == nil:
		s.picked, s.pickedKind = data, pickedSkin
	case skins.CheckCape(data) == nil:
		s.picked, s.pickedKind = data, pickedCape
	}
}

// makeModel puts together what the player wears: the skin and cape on this
// PC, else the Ely.by ones, and the chosen file over them.
func (a *App) makeModel(e *elyLookup) *skins.Model {
	s := &a.skinTab
	v := s.cur
	s.fromEly = false
	if e != nil && !e.busy && e.err == nil {
		if v.Skin == nil && e.r.Skin.Skin != nil {
			v.Skin, v.Slim, s.fromEly = e.r.Skin.Skin, e.r.Slim, true
		}
		if v.Cape == nil {
			v.Cape = e.r.Cape
		}
	}
	switch s.pickedKind {
	case pickedSkin:
		v.Skin, v.Slim = s.picked, s.cur.Slim
	case pickedCape:
		v.Cape = s.picked
	}
	return skins.NewModel(v)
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

// skinSaved reports the result of a change and refreshes the view.
func (a *App) skinSaved(err error, okMsg string) {
	s := &a.skinTab
	s.model, s.curFor = nil, ""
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
