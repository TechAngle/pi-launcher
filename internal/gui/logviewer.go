package gui

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strings"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/font"
	"github.com/aarzilli/nucular/rect"
	"github.com/aarzilli/nucular/richtext"
	"golang.org/x/mobile/event/key"

	"pi/internal/launcher"
	"pi/internal/logs"
)

type logsState struct {
	selected string // instance folder name
	files    map[string][]logs.File
	loaded   bool
}

func (a *App) logsTabUI(w *nucular.Window) {
	l := &a.logsTab
	if !l.loaded {
		l.files = logs.List()
		l.loaded = true
	}
	w.Row(30).Static(200, 110, 0)
	w.LabelColored(T("logs.title"), "LC", a.pal.Accent)
	if w.ButtonText(T("common.refresh")) {
		l.files = logs.List()
	}
	w.Spacing(1)

	var names []string
	for n := range l.files {
		names = append(names, n)
	}
	sortStrings(names)
	if l.selected == "" && len(names) > 0 {
		l.selected = names[0]
	}
	h := w.LayoutAvailableHeight() - a.sc(6)
	w.RowScaled(h).Static(240, 0)
	if lw := w.GroupBegin("log-instances", nucular.WindowBorder); lw != nil {
		running := a.runningSessions()
		if len(running) > 0 {
			lw.Row(22).Dynamic(1)
			lw.LabelColored(T("logs.live"), "LC", a.pal.Dim)
			for _, s := range running {
				lw.Row(26).Dynamic(1)
				if lw.ButtonText("● " + s.Instance.Name) {
					a.openLiveViewer(s)
				}
			}
			lw.Row(22).Dynamic(1)
			lw.LabelColored(T("logs.saved"), "LC", a.pal.Dim)
		}
		if len(names) == 0 {
			lw.Row(24).Dynamic(1)
			lw.Label(T("logs.none"), "LC")
		}
		for _, n := range names {
			lw.Row(26).Dynamic(1)
			sel := n == l.selected
			if lw.SelectableLabel(fmt.Sprintf("%s (%d)", n, len(l.files[n])), "LC", &sel) {
				l.selected = n
			}
		}
		lw.GroupEnd()
	}
	if fw := w.GroupBegin("log-files", 0); fw != nil {
		files := l.files[l.selected]
		if len(files) > 0 {
			fw.Row(30).Static(150, 150, 0)
			if fw.ButtonText(T("inst.openFolder")) {
				logs.OpenDefault(filepath.Dir(files[0].Path))
			}
			if fw.ButtonText(T("logs.openNewest")) {
				a.openFileViewer(files[0].Path)
			}
			fw.Spacing(1)
		}
		for _, f := range files {
			fw.Row(28).Static(0, 90, 100, 130)
			fw.Label(f.Name, "LC")
			fw.LabelColored(humanSize(f.Size), "RC", a.pal.Dim)
			if fw.ButtonText(T("logs.view")) {
				a.openFileViewer(f.Path)
			}
			if fw.ButtonText(T("logs.openEditor")) {
				if err := logs.OpenInEditor(f.Path); err != nil {
					a.noticeLocked(T("logs.editorError", Args{"Error": err.Error()}), true)
				}
			}
		}
		fw.GroupEnd()
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && strings.ToLower(s[j]) < strings.ToLower(s[j-1]); j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// ---- viewer window ----

type logViewer struct {
	a      *App
	title  string
	path   string
	sess   *launcher.Session
	lines  []string
	total  int  // lines ever read from sess (LinesSince cursor)
	cut    bool // older lines were left out to bound memory
	rt     *richtext.RichText
	shown  int // number of lines of `lines` already in rt
	search *nucular.TextEditor
	needle string

	showDebug, showInfo, showWarn, showError, showOther bool
	wrap, follow                                        bool
	rebuild                                             bool
	err                                                 string
	matches                                             int
}

// maxViewerLines bounds what one log window keeps; the editor shows the rest.
const maxViewerLines = 50000

func (a *App) newViewer(title string) *logViewer {
	v := &logViewer{a: a, title: title, search: newField(""), showDebug: true, showInfo: true, showWarn: true,
		showError: true, showOther: true, follow: true, rebuild: true}
	v.rt = richtext.New(richtext.Selectable | richtext.Clipboard | richtext.Keyboard)
	return v
}

func (a *App) openFileViewer(path string) {
	v := a.newViewer(filepath.Base(filepath.Dir(path)) + " — " + filepath.Base(path))
	v.path = path
	lines, err := logs.Read(path)
	if err != nil {
		v.err = err.Error()
	}
	v.lines = lines
	v.follow = false
	a.showViewer(v)
}

func (a *App) openLiveViewer(s *launcher.Session) {
	v := a.newViewer(T("logs.liveTitle", Args{"Instance": s.Instance.Name}))
	v.sess = s
	v.path = s.LogPath
	a.showViewer(v)
}

func (a *App) showViewer(v *logViewer) {
	a.viewerCount++
	off := 30 * (a.viewerCount % 6)
	a.wnd.PopupOpen(T("logs.popupTitle", Args{"Title": v.title}),
		nucular.WindowTitle|nucular.WindowBorder|nucular.WindowMovable|nucular.WindowScalable|nucular.WindowClosable|nucular.WindowNoScrollbar|nucular.WindowNonmodal,
		rect.Rect{X: 60 + off, Y: 40 + off, W: 1000, H: 620}, true, v.update)
}

func (v *logViewer) levelVisible(l logs.Level) bool {
	switch l {
	case logs.LevelDebug:
		return v.showDebug
	case logs.LevelInfo:
		return v.showInfo
	case logs.LevelWarn:
		return v.showWarn
	case logs.LevelError, logs.LevelFatal, logs.LevelStack:
		return v.showError
	}
	return v.showOther
}

func (v *logViewer) colorFor(l logs.Level) color.RGBA {
	p := v.a.pal
	switch l {
	case logs.LevelDebug:
		return p.Debug
	case logs.LevelWarn:
		return p.Warn
	case logs.LevelError, logs.LevelFatal:
		return p.Err
	case logs.LevelStack:
		return p.Stack
	case logs.LevelLauncher:
		return p.Launcher
	}
	return p.Text
}

func (v *logViewer) appendLines(c *richtext.Ctor, face font.Face, lines []string) {
	needle := strings.ToLower(v.needle)
	for _, line := range lines {
		lvl := logs.Classify(line)
		if !v.levelVisible(lvl) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(line), needle) {
			continue
		}
		if needle != "" {
			v.matches++
		}
		prefix, rest := logs.SplitPrefix(line)
		if prefix != "" {
			c.SetStyle(richtext.TextStyle{Face: face, Color: v.a.pal.Dim})
			c.Text(prefix)
		}
		st := richtext.TextStyle{Face: face, Color: v.colorFor(lvl)}
		if lvl == logs.LevelFatal {
			st.BgColor = color.RGBA{v.a.pal.Err.R, v.a.pal.Err.G, v.a.pal.Err.B, 50}
		}
		c.SetStyle(st)
		c.Text(rest + "\n")
	}
}

func (v *logViewer) update(w *nucular.Window) {
	a := v.a
	a.mu.Lock()
	defer a.mu.Unlock()

	if v.sess != nil {
		// only fetch what is new since the last frame
		if more, total := v.sess.LinesSince(v.total); total != v.total {
			if total-v.total > len(more) {
				v.cut = true
			}
			v.lines = append(v.lines, more...)
			v.total = total
		}
	}
	if len(v.lines) > maxViewerLines+maxViewerLines/4 {
		v.lines = append([]string(nil), v.lines[len(v.lines)-maxViewerLines:]...)
		v.cut, v.rebuild = true, true
	}

	w.Row(28).Static(60, 200, 70, 60, 60, 70, 60, 70, 65, 80, 0)
	w.Label(T("logs.filter"), "LC")
	v.search.Edit(w)
	if n := fieldText(v.search); n != v.needle {
		v.needle = n
		v.rebuild = true
	}
	for _, cb := range []struct {
		name string
		val  *bool
	}{{T("logs.level.debug"), &v.showDebug}, {T("logs.level.info"), &v.showInfo}, {T("logs.level.warn"), &v.showWarn}, {T("logs.level.error"), &v.showError}, {T("logs.level.misc"), &v.showOther}} {
		if w.CheckboxText(cb.name, cb.val) {
			v.rebuild = true
		}
	}
	if w.CheckboxText(T("logs.wrap"), &v.wrap) {
		v.rebuild = true
	}
	w.CheckboxText(T("logs.follow"), &v.follow)
	w.Spacing(1)

	w.Row(28).Static(130, 130, 110, 0)
	if w.ButtonText(T("logs.openEditor")) && v.path != "" {
		if err := logs.OpenInEditor(v.path); err != nil {
			a.noticeLocked(T("logs.editorError", Args{"Error": err.Error()}), true)
		}
	}
	if w.ButtonText(T("inst.openFolder")) && v.path != "" {
		logs.OpenDefault(filepath.Dir(v.path))
	}
	if w.ButtonText(T("logs.copyAll")) {
		w.SetClipboard(strings.Join(v.lines, "\n"))
	}
	status := T("logs.lines", Args{"N": len(v.lines)})
	if v.cut {
		status = T("logs.lastLines", Args{"Count": len(v.lines)})
	}
	if v.needle != "" {
		status += " · " + T("logs.matches", Args{"N": v.matches})
	}
	if v.sess != nil {
		if v.sess.Running() {
			status += " · " + T("logs.running")
		} else {
			status += " · " + T("logs.finished")
		}
	}
	if v.err != "" {
		status = v.err
	}
	w.LabelColored(status, "RC", a.pal.Dim)

	h := w.LayoutAvailableHeight() - a.sc(4)
	w.RowScaled(h).Dynamic(1)
	if g := w.GroupBegin("logtext", nucular.WindowBorder); g != nil {
		v.rt.Flags = richtext.Selectable | richtext.Clipboard | richtext.Keyboard
		if v.wrap {
			v.rt.Flags |= richtext.AutoWrap
		}
		face := a.fonts.Mono
		if v.rebuild {
			v.matches = 0
		}
		if c := v.rt.Rows(g, v.rebuild); c != nil {
			v.appendLines(c, face, v.lines)
			c.End()
			v.shown = len(v.lines)
			if v.follow {
				g.Scrollbar.Y = 1 << 30
			}
		} else if len(v.lines) > v.shown {
			c := v.rt.Append(v.follow)
			v.appendLines(c, face, v.lines[v.shown:])
			c.End()
			v.shown = len(v.lines)
		}
		v.rebuild = false
		g.GroupEnd()
	}
	for e := range w.Input().Keyboard.Events() {
		if e.HandleKey(key.CodeF, key.ModControl) {
			a.wnd.ActivateEditor(w, v.search)
		}
	}
	if _, esc := a.dialogKeys(w); esc {
		w.Close()
	}
}
