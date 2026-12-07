// Package tui is the launcher in a terminal: the same instances, players,
// modpacks and settings as the GUI, driven by the keyboard.
package tui

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/config"
	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/mojang"
	"pi/internal/overlay"
)

type screen int

const (
	scrInstances screen = iota
	scrCreate
	scrModrinth
	scrPlayers
	scrSettings
	scrCount
)

var screenKeys = [scrCount]string{"tab.instances", "tab.create", "tab.modrinth", "set.usernames", "tab.settings"}

type model struct {
	send func(tea.Msg)
	w, h int
	scr  screen

	settings  config.Settings
	instances []*instance.Instance
	sel       int
	sessions  map[string]*launcher.Session
	manifest  *mojang.Manifest

	task      *task
	notice    string
	noticeErr bool

	// overlays, topmost first
	confirm *confirm
	picker  *picker
	log     *logView

	create  createForm
	browse  browseState
	players playersState
	set     settingsState

	// presence is the second line of the launcher's Discord status, set on
	// the UI goroutine and read by launcher.LauncherPresence
	presence atomic.Pointer[string]
}

type task struct {
	title       string
	stage       string
	done, total int
	cancel      context.CancelFunc
}

type confirm struct {
	text string
	yes  func(m *model) tea.Cmd
}

// messages from goroutines
type (
	progressMsg struct {
		stage       string
		done, total int
	}
	taskDoneMsg struct {
		title string
		err   error
		after func(m *model, err error)
	}
	noticeMsg struct {
		text string
		err  bool
	}
	funcMsg  func(m *model) // runs on the UI goroutine
	tickMsg  time.Time
	sessDone struct{ s *launcher.Session }
)

// Run starts the terminal interface with the translations in b and blocks
// until it is closed. sys lists the system languages.
func Run(b *i18n.Bundle, sys func() []string) error {
	bundle, sysLangs = b, sys
	// os.Stdout may have been replaced by a new console after lipgloss
	// looked at it (the GUI build has none at start)
	lipgloss.DefaultRenderer().SetOutput(termenv.NewOutput(os.Stdout))
	m := &model{
		settings: config.Get(),
		sessions: map[string]*launcher.Session{},
		w:        80, h: 24, // until the terminal reports its size
	}
	setLanguage(m.settings.Language)
	m.create.init()
	m.browse.init()
	m.players.init()
	m.reloadInstances()
	p := tea.NewProgram(m, tea.WithAltScreen())
	m.send = p.Send
	m.updatePresence()
	go m.startup()
	go launcher.LauncherPresence(func() (string, string) { return T("presence.inLauncher"), *m.presence.Load() })
	slog.Info("tui started")
	_, err := p.Run()
	slog.Info("tui closed", "err", err)
	return err
}

func (m *model) startup() {
	if mf, err := launcher.Manifest(context.Background()); err == nil {
		m.send(funcMsg(func(m *model) {
			m.manifest = mf
			if m.create.mc == "" {
				m.create.mc = mf.Latest.Release
				m.loadLoaderVersions()
			}
		}))
	} else {
		m.send(noticeMsg{T("notice.versionListError", Args{"Error": err.Error()}), true})
	}
	launcher.Javas(context.Background()) // warms the Java cache for the first launch
}

// screenPresence holds the translation keys of the launcher's Discord status.
var screenPresence = [scrCount]string{"presence.instances", "presence.create", "presence.modrinth", "presence.players", "presence.settings"}

// updatePresence works out the launcher's Discord status: the running
// download (in 10% steps), the modpack picked on the Modrinth screen, or
// else the screen.
func (m *model) updatePresence() {
	s := T(screenPresence[m.scr])
	switch {
	case m.task != nil && m.task.total > 1:
		s = T("presence.task", Args{"Task": m.task.title, "Percent": m.task.done * 10 / m.task.total * 10})
	case m.task != nil:
		s = m.task.title
	case m.scr == scrModrinth && m.browse.sel < len(m.browse.results):
		s = T("presence.viewing", Args{"Project": m.browse.results[m.browse.sel].Title})
	}
	m.presence.Store(&s)
}

func tick() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tea.Batch(tick(), tea.SetWindowTitle("PI Launcher")) }

func (m *model) reloadInstances() {
	var cur string
	if in := m.selected(); in != nil {
		cur = in.Dir()
	}
	m.instances = instance.List()
	m.sel = 0
	for i, in := range m.instances {
		if in.Dir() == cur {
			m.sel = i
		}
	}
}

func (m *model) selected() *instance.Instance {
	if m.sel >= 0 && m.sel < len(m.instances) {
		return m.instances[m.sel]
	}
	return nil
}

func (m *model) running(in *instance.Instance) *launcher.Session {
	if s := m.sessions[in.Dir()]; s != nil && s.Running() {
		return s
	}
	return nil
}

func (m *model) setNotice(text string, isErr bool) {
	m.notice, m.noticeErr = text, isErr
	if isErr {
		slog.Warn("notice", "text", text)
	}
}

// startTask runs one background job at a time, showing its progress in
// the status line. after runs on the UI goroutine when it ends.
func (m *model) startTask(title string, run func(ctx context.Context, rep func(*i18n.LocalizeConfig, int, int)) error, after func(m *model, err error)) {
	if m.task != nil {
		m.setNotice(T("tui.busy", Args{"Task": m.task.title}), true)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.task = &task{title: title, stage: T("task.starting"), cancel: cancel}
	m.notice = ""
	send := m.send
	go func() {
		last := time.Time{}
		err := run(ctx, func(stage *i18n.LocalizeConfig, done, total int) {
			// downloads report every file; the screen needs a few a second
			if done != total && time.Since(last) < 50*time.Millisecond {
				return
			}
			last = time.Now()
			send(progressMsg{localize(stage), done, total})
		})
		if ctx.Err() != nil && err != nil {
			err = context.Canceled
		}
		send(taskDoneMsg{title, err, after})
	}()
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.log != nil {
			m.log.resize(m)
		}
		return m, nil
	case tickMsg:
		if m.log != nil {
			m.log.refresh()
		}
		m.updatePresence()
		return m, tick()
	case progressMsg:
		if m.task != nil {
			m.task.stage, m.task.done, m.task.total = msg.stage, msg.done, msg.total
		}
		return m, nil
	case taskDoneMsg:
		m.task = nil
		switch {
		case msg.err == context.Canceled:
			m.setNotice(T("task.cancelled", Args{"Task": msg.title}), false)
		case msg.err != nil:
			m.setNotice(T("task.failed", Args{"Task": msg.title, "Error": msg.err.Error()}), true)
			overlay.Notify(m.notice, true)
		default:
			m.setNotice(T("task.done", Args{"Task": msg.title}), false)
			overlay.Notify(m.notice, false)
		}
		if msg.after != nil {
			msg.after(m, msg.err)
		}
		return m, nil
	case noticeMsg:
		m.setNotice(msg.text, msg.err)
		return m, nil
	case funcMsg:
		msg(m)
		return m, nil
	case sessDone:
		name := msg.s.Instance.Name
		if err := msg.s.Err(); err != nil {
			m.setNotice(T("play.exited", Args{"Instance": name, "Error": err.Error()}), true)
		} else {
			m.setNotice(T("play.closed", Args{"Instance": name}), false)
		}
		return m, nil
	case tea.KeyMsg:
		return m, m.key(msg)
	}
	// cursor blinking and the like go to whatever has focus
	return m, m.forward(msg)
}

// forward passes non-key messages to the focused text field.
func (m *model) forward(msg tea.Msg) tea.Cmd {
	switch {
	case m.picker != nil:
		var cmd tea.Cmd
		m.picker.filter, cmd = m.picker.filter.Update(msg)
		return cmd
	case m.scr == scrCreate:
		return m.create.forward(msg)
	case m.scr == scrModrinth:
		return m.browse.forward(msg)
	case m.scr == scrPlayers:
		return m.players.forward(msg)
	}
	return nil
}

// typing reports whether keys go into a text field, so that letters and
// digits aren't shortcuts.
func (m *model) typing() bool {
	switch m.scr {
	case scrCreate:
		return m.create.typing()
	case scrModrinth:
		return m.browse.typing()
	case scrPlayers:
		return m.players.typing()
	}
	return false
}

func (m *model) key(k tea.KeyMsg) tea.Cmd {
	s := k.String()
	if s == "ctrl+c" {
		return m.quit()
	}
	if m.confirm != nil {
		switch s {
		case "y", "Y", "enter":
			c := m.confirm
			m.confirm = nil
			return c.yes(m)
		case "n", "N", "esc", "q":
			m.confirm = nil
		}
		return nil
	}
	if m.picker != nil {
		return m.picker.key(m, k)
	}
	if m.log != nil {
		return m.log.key(m, k)
	}
	if s == "ctrl+x" && m.task != nil {
		m.task.cancel()
		return nil
	}
	switch s {
	case "tab":
		m.scr = (m.scr + 1) % scrCount
		return m.focusScreen()
	case "shift+tab":
		m.scr = (m.scr + scrCount - 1) % scrCount
		return m.focusScreen()
	}
	if !m.typing() {
		switch s {
		case "q":
			return m.quit()
		case "1", "2", "3", "4", "5":
			m.scr = screen(s[0] - '1')
			return m.focusScreen()
		}
	}
	switch m.scr {
	case scrInstances:
		return m.instancesKey(s)
	case scrCreate:
		return m.create.key(m, k)
	case scrModrinth:
		return m.browse.key(m, k)
	case scrPlayers:
		return m.players.key(m, k)
	case scrSettings:
		return m.set.key(m, s)
	}
	return nil
}

func (m *model) focusScreen() tea.Cmd {
	m.notice = ""
	switch m.scr {
	case scrSettings:
		if !m.set.rtLoaded {
			m.loadJava()
		}
	case scrModrinth:
		if !m.browse.started { // the first visit lists the popular packs
			m.browse.started = true
			m.runSearch("", false)
		}
	}
	return nil
}

func (m *model) quit() tea.Cmd {
	n := 0
	for _, s := range m.sessions {
		if s.Running() {
			n++
		}
	}
	if n == 0 || m.confirm != nil {
		return tea.Quit
	}
	m.confirm = &confirm{T("tui.quitRunning", Args{"Count": n}), func(*model) tea.Cmd { return tea.Quit }}
	return nil
}

// ---- drawing ----

var (
	accent   = lipgloss.AdaptiveColor{Light: "#c2185b", Dark: "#f48fb1"}
	dim      = lipgloss.AdaptiveColor{Light: "#8a7a83", Dark: "#9e8f97"}
	okColor  = lipgloss.AdaptiveColor{Light: "#2e7d32", Dark: "#81c784"}
	errColor = lipgloss.AdaptiveColor{Light: "#c62828", Dark: "#ef9a9a"}
	warn     = lipgloss.AdaptiveColor{Light: "#ef6c00", Dark: "#ffb74d"}

	stAccent = lipgloss.NewStyle().Foreground(accent)
	stBold   = lipgloss.NewStyle().Foreground(accent).Bold(true)
	stDim    = lipgloss.NewStyle().Foreground(dim)
	stOK     = lipgloss.NewStyle().Foreground(okColor)
	stErr    = lipgloss.NewStyle().Foreground(errColor)
	stWarn   = lipgloss.NewStyle().Foreground(warn)
	stSel    = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff")).Background(accent).Bold(true)
	stTab    = lipgloss.NewStyle().Padding(0, 1)
	stTabOn  = stTab.Foreground(lipgloss.Color("#ffffff")).Background(accent).Bold(true)
	stBox    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 1)
)

func (m *model) View() string {
	if m.w == 0 {
		return ""
	}
	var b strings.Builder
	// header: title, tabs, player
	tabs := []string{stBold.Render("♥ PI Launcher") + " "}
	for i := screen(0); i < scrCount; i++ {
		name := fmt.Sprintf("%d %s", i+1, T(screenKeys[i]))
		if i == m.scr && m.log == nil {
			tabs = append(tabs, stTabOn.Render(name))
		} else {
			tabs = append(tabs, stTab.Render(name))
		}
	}
	head := lipgloss.JoinHorizontal(lipgloss.Top, tabs...)
	player := stDim.Render(T("header.username")+" ") + stAccent.Render(m.settings.Username())
	if gap := m.w - lipgloss.Width(head) - lipgloss.Width(player); gap > 0 {
		head += strings.Repeat(" ", gap) + player
	}
	b.WriteString(head + "\n\n")

	bodyH := m.h - 4
	var body string
	switch {
	case m.log != nil:
		body = m.log.view(m)
	case m.scr == scrInstances:
		body = m.instancesView(bodyH)
	case m.scr == scrCreate:
		body = m.create.view(m)
	case m.scr == scrModrinth:
		body = m.browse.view(m, bodyH)
	case m.scr == scrPlayers:
		body = m.players.view(m)
	case m.scr == scrSettings:
		body = m.set.view(m)
	}
	if m.picker != nil {
		body = m.picker.view(m, bodyH)
	}
	if m.confirm != nil {
		body = lipgloss.Place(m.w, bodyH, lipgloss.Center, lipgloss.Center,
			stBox.Render(m.confirm.text+"\n\n"+stDim.Render(T("tui.yesNo"))))
	}
	body = fit(body, m.w, bodyH)
	b.WriteString(body + "\n")

	// status and key help
	status := stDim.Render(fmt.Sprintf("%s %s · %s", launcher.Name, launcher.Version, config.Root()))
	switch {
	case m.task != nil:
		t := m.task
		status = stAccent.Render(t.title) + "  " + t.stage
		if t.total > 1 {
			status += "  " + bar(t.done, t.total, 20) + fmt.Sprintf(" %d/%d", t.done, t.total)
		}
		status += stDim.Render("   " + T("tui.cancelKey"))
	case m.notice != "" && m.noticeErr:
		status = stErr.Render(m.notice)
	case m.notice != "":
		status = stOK.Render(m.notice)
	}
	b.WriteString(truncate(status, m.w) + "\n")
	b.WriteString(truncate(stDim.Render(m.help()), m.w))
	return b.String()
}

func (m *model) help() string {
	switch {
	case m.confirm != nil:
		return T("tui.yesNo")
	case m.picker != nil:
		return m.picker.help()
	case m.log != nil:
		return T("tui.help.log")
	}
	common := T("tui.help.common")
	if m.typing() {
		common = T("tui.help.commonTyping")
	}
	var own string
	switch m.scr {
	case scrInstances:
		own = T("tui.help.instances")
	case scrCreate:
		own = T("tui.help.create")
	case scrModrinth:
		own = m.browse.help()
	case scrPlayers:
		own = m.players.help()
	case scrSettings:
		own = T("tui.help.settings")
	}
	return own + "  ·  " + common
}

func bar(done, total, width int) string {
	n := 0
	if total > 0 {
		n = done * width / total
	}
	return stAccent.Render(strings.Repeat("█", n)) + stDim.Render(strings.Repeat("░", width-n))
}

// fit pads or cuts s to exactly h lines no wider than w.
func fit(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, l := range lines {
		lines[i] = truncate(l, w)
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(s)
}

// listWindow returns the first index to show so that sel is visible in a
// list of n rows with h lines.
func listWindow(sel, n, h int) int {
	if h <= 0 || n <= h {
		return 0
	}
	top := sel - h/2
	return max(0, min(top, n-h))
}

// wrap renders text in style, broken into lines as wide as the screen.
func wrap(m *model, st lipgloss.Style, text string) string {
	return st.Width(max(10, m.w-1)).Render(text)
}
