// Package gui is the nucular based user interface of PI Launcher.
package gui

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/label"
	"github.com/aarzilli/nucular/rect"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/applog"
	"pi/internal/config"
	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/overlay"
	"pi/internal/platform"
	"pi/internal/winicon"
)

type tabID int

const (
	tabInstances tabID = iota
	tabCreate
	tabModrinth
	tabCurseForge
	tabMods
	tabSkins
	tabJava
	tabLogs
	tabSettings
	tabCount
)

// tabKeys are the translation keys of the tab names.
var tabKeys = [tabCount]string{"tab.instances", "tab.create", "tab.modrinth", "tab.curseforge", "tab.mods", "tab.skins", "tab.java", "tab.logs", "tab.settings"}

type task struct {
	id       int
	title    string
	stage    string
	done     int
	total    int
	err      error
	finished time.Time
	cancel   context.CancelFunc
}

// App holds all UI state. Every field is guarded by mu; the update functions
// lock it for the duration of a frame and background goroutines lock it when
// they publish results (then call wnd.Changed()).
type App struct {
	wnd   nucular.MasterWindow
	mu    sync.Mutex
	pal   palette
	fonts fontSet // log viewer and description fonts

	settings config.Settings
	tab      tabID

	instances   []*instance.Instance
	selInst     string   // instance dir
	instOrder   []string // instance dirs in the order the list shows them
	sessions    map[string]*launcher.Session
	packUpdates map[string]*platform.File

	tasks  []*task
	taskID int

	notice     string
	noticeErr  bool
	noticeTime time.Time

	create      createState
	browse      [2]*browseState
	mods        modsState
	javaTab     javaState
	skinTab     skinState
	logsTab     logsState
	setTab      settingsState
	groups      groupsState
	upd         updateState
	confirm     confirmState
	images      *imageCache
	viewerCount int

	anim atomic.Bool
	// spin redraws faster, for the turning player on the Skins tab; each
	// frame that shows it sets it again
	spin atomic.Bool
}

// Run starts the GUI with the translations in b and blocks until the window
// is closed.
func Run(b *i18n.Bundle) {
	bundle = b
	setLanguage(config.Get().Language)
	a := &App{
		settings:    config.Get(),
		sessions:    map[string]*launcher.Session{},
		packUpdates: map[string]*platform.File{},
	}
	a.images = newImageCache(func() { a.wnd.Changed() })
	a.browse[0] = newBrowseState(instance.SourceModrinth)
	a.browse[1] = newBrowseState(instance.SourceCurseForge)
	a.create.init()
	a.mods.init()
	a.setTab.load(a.settings)
	a.groups.load()
	config.Discord() // creates discord_config.ini with the defaults on first start
	w, h := a.settings.WindowWidth, a.settings.WindowHeight
	if w < 800 || h < 500 {
		w, h = 1180, 740
	}
	a.wnd = nucular.NewMasterWindowSize(0, "PI Launcher", image.Point{w, h}, a.update)
	winicon.SetWhenOpen("shiny_Window") // the toolkit's window class
	a.applyTheme()
	a.reloadInstances()
	go a.startup()
	if a.settings.CheckUpdates {
		go a.checkUpdates(false)
	}
	go a.presenceLoop()
	go func() {
		for range time.Tick(300 * time.Millisecond) {
			if a.anim.Load() {
				a.wnd.Changed()
			}
		}
	}()
	go func() {
		for range time.Tick(60 * time.Millisecond) {
			if a.spin.Load() {
				a.wnd.Changed()
			}
		}
	}()
	slog.Info("window opened", "scale", a.settings.Scale, "accent", a.settings.Accent, "dark", a.settings.Dark)
	a.wnd.Main()
	slog.Info("window closed")
}

func (a *App) applyTheme() {
	st, pal, fonts, err := makeStyle(a.settings)
	a.pal, a.fonts = pal, fonts
	if err != nil {
		a.noticeLocked(T("notice.fontError", Args{"Error": err.Error()}), true)
	}
	a.wnd.SetStyle(st)
}

func (a *App) startup() {
	ctx := context.Background()
	// warm caches in the background
	go func() {
		list := launcher.Javas(ctx)
		a.mu.Lock()
		if !a.javaTab.loaded {
			a.javaTab.installs, a.javaTab.loaded = list, true
		}
		a.mu.Unlock()
		a.wnd.Changed()
	}()
	if m, err := launcher.Manifest(ctx); err == nil {
		a.mu.Lock()
		a.create.setManifest(m)
		a.mu.Unlock()
		a.wnd.Changed()
	} else {
		a.setNotice(T("notice.versionListError", Args{"Error": err.Error()}), true)
	}
	// "check for updates" instances
	for _, in := range instance.List() {
		if !in.CheckUpdates || in.Source == instance.SourceManual {
			continue
		}
		f, err := platform.CheckPackUpdate(ctx, in, config.Get().CurseForgeKey)
		if err == nil && f != nil {
			a.mu.Lock()
			a.packUpdates[in.Dir()] = f
			a.mu.Unlock()
			a.setNotice(T("notice.packUpdate", Args{"Instance": in.Name, "Version": f.Name}), false)
		}
	}
}

// reloadInstances must be called with mu held (or before the UI starts).
func (a *App) reloadInstances() {
	a.instances = instance.List()
	if a.selInst == "" && len(a.instances) > 0 {
		a.selInst = a.instances[0].Dir()
	}
}

func (a *App) selected() *instance.Instance {
	for _, in := range a.instances {
		if in.Dir() == a.selInst {
			return in
		}
	}
	return nil
}

func (a *App) setNotice(msg string, isErr bool) {
	a.mu.Lock()
	a.noticeLocked(msg, isErr)
	a.mu.Unlock()
	a.wnd.Changed()
}

// noticeLocked is setNotice for callers that already hold mu.
// noticeLocked shows msg in the status bar; errors also go to the launcher log.
func (a *App) noticeLocked(msg string, isErr bool) {
	if isErr {
		slog.Warn("error shown", "text", msg)
	}
	a.showNotice(msg, isErr)
}

// showNotice shows msg without logging it (the caller already did).
func (a *App) showNotice(msg string, isErr bool) {
	a.notice, a.noticeErr, a.noticeTime = msg, isErr, time.Now()
}

// startTask runs fn in the background and shows its progress in the status bar.
func (a *App) startTask(title string, fn func(ctx context.Context, rep func(stage string, done, total int)) error, after func(err error)) {
	ctx, cancel := context.WithCancel(context.Background())
	a.taskID++
	t := &task{id: a.taskID, title: title, stage: T("task.starting"), cancel: cancel}
	a.tasks = append(a.tasks, t)
	slog.Info("task started", "task", title)
	started := time.Now()
	var last time.Time
	rep := func(stage string, done, total int) {
		now := time.Now()
		a.mu.Lock()
		changed := stage != t.stage || now.Sub(last) > 50*time.Millisecond || done == total
		t.stage, t.done, t.total = stage, done, total
		if changed {
			last = now
		}
		a.mu.Unlock()
		if changed {
			a.wnd.Changed()
		}
	}
	go func() {
		defer applog.Recover("task " + title)
		err := fn(ctx, rep)
		cancel()
		took := time.Since(started).Round(time.Millisecond)
		a.mu.Lock()
		t.err = err
		t.finished = time.Now()
		if err != nil {
			if ctx.Err() != nil && strings.Contains(err.Error(), "context canceled") {
				slog.Info("task cancelled", "task", title, "took", took)
				a.showNotice(T("task.cancelled", Args{"Task": title}), true)
			} else {
				slog.Error("task failed", "task", title, "err", err, "took", took)
				a.showNotice(T("task.failed", Args{"Task": title, "Error": err.Error()}), true)
				overlay.Notify(T("task.failed", Args{"Task": title, "Error": err.Error()}), true)
			}
		} else {
			slog.Info("task finished", "task", title, "took", took)
			a.showNotice(T("task.done", Args{"Task": title}), false)
			overlay.Notify(T("task.done", Args{"Task": title}), false)
		}
		if after != nil {
			after(err)
		}
		a.mu.Unlock()
		a.wnd.Changed()
	}()
}

func (a *App) busy(prefix string) bool {
	for _, t := range a.tasks {
		if t.finished.IsZero() && strings.HasPrefix(t.title, prefix) {
			return true
		}
	}
	return false
}

// sc scales a size by the UI scaling factor.
func (a *App) sc(x int) int { return int(float64(x) * a.settings.Scale) }

// ---- main frame ----

func (a *App) update(w *nucular.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// drop finished tasks after a while
	keep := a.tasks[:0]
	for _, t := range a.tasks {
		if t.finished.IsZero() || time.Since(t.finished) < 4*time.Second {
			keep = append(keep, t)
		}
	}
	a.tasks = keep
	// keep redrawing while something happens (progress, live logs)
	a.anim.Store(len(a.tasks) > 0 || len(a.runningSessions()) > 0)
	a.spin.Store(false)

	if a.upd.popup {
		a.upd.popup = false
		a.openUpdatePopup()
	}
	a.header(w)

	statusH := 30
	avail := w.LayoutAvailableHeight() - a.sc(statusH+22)
	if avail < a.sc(100) {
		avail = a.sc(100)
	}
	w.RowScaled(avail).Static(170, 0)
	if sw := w.GroupBegin("sidebar", nucular.WindowNoScrollbar|nucular.WindowBorder); sw != nil {
		a.sidebar(sw)
		sw.GroupEnd()
	}
	if cw := w.GroupBegin("content-"+fmt.Sprint(a.tab), nucular.WindowBorder); cw != nil {
		switch a.tab {
		case tabInstances:
			a.instancesTab(cw)
		case tabCreate:
			a.createTab(cw)
		case tabModrinth:
			a.browseTab(cw, a.browse[0])
		case tabCurseForge:
			a.browseTab(cw, a.browse[1])
		case tabMods:
			a.modsTab(cw)
		case tabSkins:
			a.skinsTab(cw)
		case tabJava:
			a.javaTabUI(cw)
		case tabLogs:
			a.logsTabUI(cw)
		case tabSettings:
			a.settingsTabUI(cw)
		}
		cw.GroupEnd()
	}
	a.statusBar(w, statusH)
	a.hotkeys(w)
}

func (a *App) header(w *nucular.Window) {
	w.Row(36).Static(260, 0, 95, 210, 110)
	w.LabelColored("♥ PI Launcher", "LC", a.pal.Accent)
	w.LabelColored(T("header.subtitle"), "LC", a.pal.Dim)
	w.Label(T("header.username"), "RC")
	// the last entry of the list opens the user manager instead of selecting
	names := append(append([]string{}, a.settings.Accounts...), T("header.manageUsers"))
	if n := comboList(w, a, names, a.settings.Active); n != a.settings.Active {
		if n == len(names)-1 {
			a.openUserManager()
		} else {
			a.settings.Active = n
			config.Save(a.settings)
		}
	}
	in := a.selected()
	if in != nil {
		if s := a.sessions[in.Dir()]; s != nil && s.Running() {
			if w.ButtonText(T("common.stop")) {
				s.Kill()
			}
		} else if w.ButtonText(T("common.play")) {
			a.play(in)
		}
	} else {
		w.Spacing(1)
	}
}

func (a *App) sidebar(w *nucular.Window) {
	w.Row(10).Dynamic(1)
	w.Spacing(1)
	for i := tabID(0); i < tabCount; i++ {
		w.Row(32).Dynamic(1)
		sel := a.tab == i
		name := T(tabKeys[i])
		if i == tabInstances {
			name = fmt.Sprintf("%s (%d)", name, len(a.instances))
		}
		if w.SelectableLabel("  "+name, "LC", &sel) {
			a.tab = i
		}
	}
	// running games
	running := a.runningSessions()
	if len(running) > 0 {
		w.Row(16).Dynamic(1)
		w.Spacing(1)
		w.Row(22).Dynamic(1)
		w.LabelColored(T("sidebar.running"), "LC", a.pal.Dim)
		for _, s := range running {
			w.Row(24).Dynamic(1)
			if w.ButtonText("● " + s.Instance.Name) {
				a.openLiveViewer(s)
			}
		}
	}
}

func (a *App) runningSessions() []*launcher.Session {
	var out []*launcher.Session
	for _, s := range a.sessions {
		if s.Running() {
			out = append(out, s)
		}
	}
	return out
}

func (a *App) statusBar(w *nucular.Window, h int) {
	var active *task
	for _, t := range a.tasks {
		if t.finished.IsZero() {
			active = t
			break
		}
	}
	if active != nil {
		w.Row(h).Static(0, 220, 80)
		text := active.title + " — " + active.stage
		if n := countActive(a.tasks); n > 1 {
			text = T("status.tasks", Args{"Count": n, "Task": text})
		}
		w.Label(text, "LC")
		cur, max := active.done, active.total
		if max <= 0 {
			max, cur = 1, 0
		}
		w.Progress(&cur, max, false)
		if w.ButtonText(T("common.cancel")) {
			active.cancel()
		}
		return
	}
	w.Row(h).Dynamic(1)
	if a.notice != "" && time.Since(a.noticeTime) < 20*time.Second {
		col := a.pal.OK
		if a.noticeErr {
			col = a.pal.Err
		}
		w.LabelColored(a.notice, "LC", col)
	} else {
		w.LabelColored(T("status.idle", Args{"Name": launcher.Name, "Version": launcher.Version, "Folder": config.Root()})+" · "+T("keys.hint"), "LC", a.pal.Dim)
	}
}

func countActive(ts []*task) int {
	n := 0
	for _, t := range ts {
		if t.finished.IsZero() {
			n++
		}
	}
	return n
}

// ---- small widgets ----

// comboList is a scrolling combo box (nucular's ComboSimple grows unbounded).
func comboList(w *nucular.Window, a *App, items []string, selected int) int {
	if len(items) == 0 {
		w.Label("—", "LC")
		return selected
	}
	if selected < 0 || selected >= len(items) {
		selected = 0
	}
	n := len(items)
	if n > 14 {
		n = 14
	}
	h := a.sc((n+1)*26 + 10)
	if cw := w.Combo(label.T(items[selected]), h, nil); cw != nil {
		cw.Row(22).Dynamic(1)
		for i, it := range items {
			if cw.MenuItem(label.TA(it, "LC")) {
				selected = i
			}
		}
	}
	return selected
}

func newField(text string) *nucular.TextEditor {
	ed := &nucular.TextEditor{}
	ed.Flags = nucular.EditField | nucular.EditSigEnter
	ed.SingleLine = true
	ed.Buffer = []rune(text)
	return ed
}

func fieldText(ed *nucular.TextEditor) string { return strings.TrimSpace(string(ed.Buffer)) }

func setField(ed *nucular.TextEditor, s string) {
	ed.Buffer = []rune(s)
	ed.Cursor = len(ed.Buffer)
}

func (a *App) heading(w *nucular.Window, text string) {
	w.Row(28).Dynamic(1)
	w.LabelColored(text, "LC", a.pal.Accent)
}

func (a *App) kv(w *nucular.Window, k, v string) {
	w.Row(22).Static(130, 0)
	w.LabelColored(k, "LC", a.pal.Dim)
	w.Label(v, "LC")
}

// ---- confirmation dialog ----

type confirmState struct {
	text   string
	lines  []string // text wrapped to the dialog width
	yes    string
	action func()
}

func (a *App) askConfirm(title, text string, action func()) {
	a.askConfirmWide(title, text, T("common.yes"), 460, action)
}

// askConfirmWide opens a confirmation dialog width (unscaled) pixels wide
// that grows to fit the text; yes is the label of the confirm button.
func (a *App) askConfirmWide(title, text, yes string, width int, action func()) {
	face := a.wnd.Style().Font
	lines := wrapText(face, text, a.sc(width-40))
	// unscaled heights: text rows + gap row + button row, each followed by the
	// window's row spacing, plus title bar and padding
	st := a.wnd.Style()
	sc := a.settings.Scale
	sp := float64(st.NormalWindow.Spacing.Y) / sc
	lineH := (float64(nucular.FontHeight(face)+a.sc(4)))/sc + sp
	h := int(float64(len(lines))*lineH + (8 + sp) + (32 + sp) + 2*float64(st.NormalWindow.Padding.Y)/sc + float64(nucular.FontHeight(face))/sc + 30)
	a.confirm = confirmState{text: text, lines: lines, yes: yes, action: action}
	a.wnd.PopupOpen(title, nucular.WindowTitle|nucular.WindowBorder|nucular.WindowMovable|nucular.WindowNoScrollbar,
		rect.Rect{X: 260, Y: 140, W: width, H: h}, true, a.confirmPopup)
}

func (a *App) confirmPopup(w *nucular.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()
	lineH := nucular.FontHeight(w.Master().Style().Font) + a.sc(4)
	for _, l := range a.confirm.lines {
		w.RowScaled(lineH).Dynamic(1)
		w.Label(l, "LC")
	}
	w.Row(8).Dynamic(1)
	w.Spacing(1)
	w.Row(32).Dynamic(2)
	yes := w.ButtonText(a.confirm.yes)
	cancel := w.ButtonText(T("common.cancel"))
	enter, esc := a.dialogKeys(w)
	switch {
	case yes || enter:
		if a.confirm.action != nil {
			a.confirm.action()
		}
		a.confirm = confirmState{}
		w.Close()
	case cancel || esc:
		a.confirm = confirmState{}
		w.Close()
	}
}

func humanCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
