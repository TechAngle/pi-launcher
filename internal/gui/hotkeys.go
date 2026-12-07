package gui

import (
	"fmt"
	"math"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/rect"
	"golang.org/x/mobile/event/key"

	"pi/internal/config"
	"pi/internal/logs"
)

// Keyboard shortcuts. They are handled after the widgets of a frame, so a key
// a text field used (Enter, arrows, Ctrl+V...) is gone by then; plain keys
// count only when no text field has the keyboard. While a dialog is open the
// main window gets no keys, and the dialog handles Enter and Esc itself.

// shortcuts lists the shortcuts for the help dialog (F1).
func shortcuts() [][2]string {
	return [][2]string{
		{"Ctrl+1 … Ctrl+9", T("keys.tabs")},
		{"Ctrl+Tab, Ctrl+Shift+Tab", T("keys.nextTab")},
		{"Ctrl+F", T("keys.find")},
		{"F5", T("keys.refresh")},
		{"↑ ↓", T("keys.select")},
		{"Enter", T("keys.play")},
		{"Ctrl+Enter", T("keys.playAny")},
		{"Esc", T("keys.escape")},
		{"Ctrl+C, X, V, A, Z", T("keys.edit")},
		{"Ctrl+= / Ctrl+- / Ctrl+0", T("keys.zoom")},
		{"Ctrl+,", T("keys.settings")},
		{"Ctrl+U", T("keys.users")},
		{"F1", T("keys.help")},
		{"Ctrl+Q", T("keys.quit")},
	}
}

// noField is "activated" to take the keyboard away from every text field.
var noField = new(byte)

// leaveField makes no text field of w active.
func (a *App) leaveField(w *nucular.Window) { a.wnd.ActivateEditor(w, noField) }

// hotkeys handles the shortcuts of the main window. Must be called with mu
// held, after the window's widgets.
func (a *App) hotkeys(w *nucular.Window) {
	typing := w.TextEditing()
	for e := range w.Input().Keyboard.Events() {
		if n, ok := ctrlDigit(e); ok {
			a.tab = tabID(n)
			continue
		}
		switch {
		case e.HandleKey(key.CodeTab, key.ModControl), e.HandleKey(key.CodePageDown, key.ModControl):
			a.tab = (a.tab + 1) % tabCount
		case e.HandleKey(key.CodeTab, key.ModControl|key.ModShift), e.HandleKey(key.CodePageUp, key.ModControl):
			a.tab = (a.tab + tabCount - 1) % tabCount
		case e.HandleKey(key.CodeComma, key.ModControl):
			a.tab = tabSettings
		case e.HandleKey(key.CodeF, key.ModControl):
			a.find(w)
		case e.HandleKey(key.CodeF5, 0):
			a.refresh()
		case e.HandleKey(key.CodeF1, 0):
			a.openShortcuts()
		case e.HandleKey(key.CodeU, key.ModControl):
			a.openUserManager()
		case e.HandleKey(key.CodeQ, key.ModControl):
			go a.wnd.Close()
		case e.HandleKey(key.CodeEqualSign, key.ModControl), e.HandleKey(key.CodeEqualSign, key.ModControl|key.ModShift):
			a.zoom(0.1)
		case e.HandleKey(key.CodeHyphenMinus, key.ModControl):
			a.zoom(-0.1)
		case e.HandleKey(key.Code0, key.ModControl):
			a.zoom(0)
		case e.HandleKey(key.CodeReturnEnter, key.ModControl):
			a.playSelected()
		case e.HandleKey(key.CodeEscape, 0):
			if typing {
				a.leaveField(w)
			}
		case typing || a.tab != tabInstances:
			// the keys below are for the instance list
		case e.HandleKey(key.CodeReturnEnter, 0):
			a.playSelected()
		case e.HandleKey(key.CodeUpArrow, 0):
			a.moveSelection(-1)
		case e.HandleKey(key.CodeDownArrow, 0):
			a.moveSelection(1)
		}
	}
}

// ctrlDigit handles Ctrl+1 … Ctrl+9 and returns 0 … 8.
func ctrlDigit(e *nucular.KeyboardEvent) (int, bool) {
	for i := range int(tabCount) {
		if e.HandleKey(key.Code1+key.Code(i), key.ModControl) {
			return i, true
		}
	}
	return 0, false
}

// dialogKeys handles the keys of a dialog: Esc leaves a text field or, when
// none has the keyboard, closes the dialog (esc); Enter outside a text field
// is the dialog's main button (enter). Call it after the dialog's widgets.
func (a *App) dialogKeys(w *nucular.Window) (enter, esc bool) {
	typing := w.TextEditing()
	for e := range w.Input().Keyboard.Events() {
		switch {
		case e.HandleKey(key.CodeEscape, 0):
			if typing {
				a.leaveField(w)
			} else {
				esc = true
			}
		case !typing && e.HandleKey(key.CodeReturnEnter, 0):
			enter = true
		}
	}
	return enter, esc
}

// find puts the keyboard in the search field of the tab.
func (a *App) find(w *nucular.Window) {
	var ed *nucular.TextEditor
	switch a.tab {
	case tabCreate:
		ed = a.create.filter
	case tabModrinth:
		ed = a.browse[0].query
	case tabCurseForge:
		ed = a.browse[1].query
	case tabMods:
		ed = a.mods.query
	}
	if ed != nil {
		ed.Cursor = len(ed.Buffer)
		a.wnd.ActivateEditor(w, ed)
	}
}

// refresh reloads what the tab shows, like its Refresh button.
func (a *App) refresh() {
	switch a.tab {
	case tabInstances:
		a.reloadInstances()
		a.groups.load()
	case tabModrinth, tabCurseForge:
		if b := a.browse[a.tab-tabModrinth]; b.searched && !b.loading {
			a.search(b)
		}
	case tabMods:
		a.mods.scanned = "" // listed again in the next frame
	case tabSkins:
		a.elyLookup(a.skinTab.player, true)
	case tabJava:
		a.loadJavas(true)
	case tabLogs:
		a.logsTab.files = logs.List()
	}
}

func (a *App) playSelected() {
	in := a.selected()
	if in == nil {
		return
	}
	if s := a.sessions[in.Dir()]; s != nil && s.Running() {
		a.noticeLocked(T("play.already", Args{"Instance": in.Name}), true)
		return
	}
	a.play(in)
}

// moveSelection selects the instance d rows up or down the list as shown.
func (a *App) moveSelection(d int) {
	if len(a.instOrder) == 0 {
		return
	}
	i := -1
	for j, dir := range a.instOrder {
		if dir == a.selInst {
			i = j
		}
	}
	switch {
	case i < 0 && d > 0:
		i = 0
	case i < 0:
		i = len(a.instOrder) - 1
	default:
		i = min(max(i+d, 0), len(a.instOrder)-1)
	}
	a.selInst = a.instOrder[i]
	a.groups.editing = false
}

// zoom changes the interface scale by step, or sets the default one (0).
func (a *App) zoom(step float64) {
	s := config.DefaultScale
	if step != 0 {
		s = math.Round((a.settings.Scale+step)*20) / 20
	}
	s = min(max(s, config.MinScale), config.MaxScale)
	if s == a.settings.Scale {
		return
	}
	a.settings.Scale, a.setTab.scale = s, s
	a.applyTheme()
	if err := config.Save(a.settings); err != nil {
		a.noticeLocked(T("notice.saveSettingsError", Args{"Error": err.Error()}), true)
		return
	}
	a.noticeLocked(T("keys.scaled", Args{"Scale": fmt.Sprintf("%.2f", s)}), false)
}

// openShortcuts shows the list of shortcuts. Must be called with mu held.
func (a *App) openShortcuts() {
	a.wnd.PopupOpen(T("keys.title"),
		nucular.WindowTitle|nucular.WindowBorder|nucular.WindowMovable|nucular.WindowScalable|nucular.WindowClosable,
		rect.Rect{X: 220, Y: 60, W: 700, H: 560}, true, a.shortcutsPopup)
}

func (a *App) shortcutsPopup(w *nucular.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range shortcuts() {
		w.Row(26).Static(230, 0)
		w.LabelColored(s[0], "LC", a.pal.Accent)
		w.Label(s[1], "LC")
	}
	w.Row(10).Dynamic(1)
	w.Spacing(1)
	w.Row(32).Static(0, 110)
	w.Spacing(1)
	done := w.ButtonText(T("common.done"))
	if enter, esc := a.dialogKeys(w); done || enter || esc {
		w.Close()
	}
}
