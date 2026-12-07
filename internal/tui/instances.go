package tui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/logs"
	"pi/internal/skins"
)

func (m *model) instancesView(h int) string {
	if len(m.instances) == 0 {
		return "\n" + stBold.Render(T("inst.empty.title")) + "\n\n" +
			T("inst.empty.text", Args{"Tab": T("tab.create")}) + "\n\n" +
			stDim.Render(T("tui.emptyKeys"))
	}
	listW := min(36, m.w/3)
	var rows []string
	top := listWindow(m.sel, len(m.instances), h)
	for i := top; i < len(m.instances) && i < top+h; i++ {
		in := m.instances[i]
		mark := "  "
		if m.running(in) != nil {
			mark = stOK.Render("▶ ")
		}
		name := truncate(in.Name, listW-2)
		if i == m.sel {
			rows = append(rows, mark+stSel.Render(pad(name, listW-2)))
		} else {
			rows = append(rows, mark+name)
		}
	}
	list := lipgloss.NewStyle().Width(listW).Render(strings.Join(rows, "\n"))
	detail := lipgloss.NewStyle().Width(max(10, m.w-listW-3)).Render(m.instanceDetails(m.selected()))
	return lipgloss.JoinHorizontal(lipgloss.Top, list, stDim.Render(" │ "), detail)
}

func pad(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func (m *model) instanceDetails(in *instance.Instance) string {
	if in == nil {
		return ""
	}
	format := T("inst.format.instance")
	if in.Format == instance.FormatFull {
		format = T("inst.format.full")
	}
	source := T("inst.source.manual")
	switch in.Source {
	case instance.SourceModrinth:
		source = T("inst.source.modrinth")
	case "curseforge":
		source = T("inst.source.curseforge")
	}
	if in.PackVersion != "" {
		source += " · " + in.PackVersion
	}
	status := T("inst.status.notInstalled")
	if in.Installed {
		status = T("inst.status.installed", Args{"Version": in.VersionID})
	}
	played := "—"
	if !in.LastPlayed.IsZero() {
		played = in.LastPlayed.Local().Format("2006-01-02 15:04")
	}
	skinsVal := stOK.Render(T("tui.on"))
	if in.NoSkins {
		skinsVal = stDim.Render(T("tui.off"))
	}
	kv := [][2]string{
		{T("inst.kv.format"), format},
		{T("inst.kv.minecraft"), in.MCVersion},
		{T("inst.kv.loader"), in.LoaderLabel()},
		{T("inst.kv.source"), source},
		{T("inst.kv.status"), status},
		{T("inst.kv.lastPlayed"), played},
		{T("inst.skins"), skinsVal},
		{T("inst.kv.folder"), in.Dir()},
	}
	keyW := 0
	for _, p := range kv {
		keyW = max(keyW, lipgloss.Width(p[0]))
	}
	var b strings.Builder
	b.WriteString(stBold.Render(in.Name))
	if s := m.running(in); s != nil {
		b.WriteString("  " + stOK.Render("▶ "+T("logs.running")))
	}
	b.WriteString("\n\n")
	valW := max(10, m.w-min(36, m.w/3)-3-keyW-2)
	for _, p := range kv {
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, stDim.Render(pad(p[0], keyW))+"  ",
			lipgloss.NewStyle().Width(valW).Render(p[1])) + "\n")
	}
	if !in.NoSkins {
		user := m.settings.Username()
		if !skins.Has(user) && !skins.ElyByEnabled() {
			b.WriteString("\n" + stDim.Render(T("skins.none", Args{"Name": user})) + "\n")
		}
	}
	return b.String()
}

func (m *model) instancesKey(s string) tea.Cmd {
	n := len(m.instances)
	switch s {
	case "up", "k":
		if m.sel > 0 {
			m.sel--
		}
		return nil
	case "down", "j":
		if m.sel < n-1 {
			m.sel++
		}
		return nil
	case "home", "g":
		m.sel = 0
		return nil
	case "end", "G":
		m.sel = max(0, n-1)
		return nil
	case "n":
		m.scr = scrCreate
		return nil
	}
	in := m.selected()
	if in == nil {
		return nil
	}
	switch s {
	case "enter", "p":
		m.play(in)
	case "s":
		if sess := m.running(in); sess != nil {
			sess.Kill()
		}
	case "r":
		m.startTask(T("task.installing", Args{"Name": in.Name}), func(ctx context.Context, rep func(*i18n.LocalizeConfig, int, int)) error {
			return launcher.Install(ctx, in, rep, nil)
		}, func(m *model, err error) { m.reloadInstances() })
	case "l":
		m.openLog(in)
	case "o":
		if err := logs.OpenDefault(in.GameDir()); err != nil {
			m.setNotice(T("notice.openFileError", Args{"Error": err.Error()}), true)
		}
	case "t":
		in.NoSkins = !in.NoSkins
		if err := in.Save(); err != nil {
			m.setNotice(err.Error(), true)
		}
	case "d", "delete":
		if m.running(in) != nil {
			m.setNotice(T("play.already", Args{"Instance": in.Name}), true)
			return nil
		}
		m.confirm = &confirm{T("inst.deleteConfirm", Args{"Instance": in.Name}), func(m *model) tea.Cmd {
			if err := in.Delete(); err != nil {
				m.setNotice(T("inst.deleteFailed", Args{"Error": err.Error()}), true)
			} else {
				m.setNotice(T("inst.deleted", Args{"Instance": in.Name}), false)
			}
			m.reloadInstances()
			return nil
		}}
	}
	return nil
}

func (m *model) play(in *instance.Instance) {
	if m.running(in) != nil {
		m.setNotice(T("play.already", Args{"Instance": in.Name}), true)
		return
	}
	user := m.settings.Username()
	presence := T("presence.playing", Args{"Instance": in.Name})
	send := m.send
	var sess *launcher.Session
	m.startTask(T("task.launching", Args{"Instance": in.Name}), func(ctx context.Context, rep func(*i18n.LocalizeConfig, int, int)) error {
		s, err := launcher.Launch(ctx, in, launcher.LaunchOptions{Username: user, OnLine: func(string) {}, Presence: presence, Text: localize}, rep, nil)
		if err != nil {
			return err
		}
		sess = s
		go func() {
			<-s.Done()
			send(sessDone{s})
		}()
		return nil
	}, func(m *model, err error) {
		if err == nil && sess != nil {
			m.sessions[in.Dir()] = sess
			m.reloadInstances()
		}
	})
}

// ---- log viewer ----

type logView struct {
	title  string
	sess   *launcher.Session // nil for a saved file
	lines  []string
	count  int // lines taken from sess so far
	top    int
	follow bool
	filter string
	typing bool
}

func (m *model) openLog(in *instance.Instance) {
	if s := m.sessions[in.Dir()]; s != nil {
		m.log = &logView{title: T("logs.liveTitle", Args{"Instance": in.Name}), sess: s, follow: true}
		m.log.refresh()
		return
	}
	path := newestLog(in.LogsDir())
	if path == "" {
		m.setNotice(T("logs.none"), true)
		return
	}
	lines, err := logs.Read(path)
	if err != nil {
		m.setNotice(T("notice.openLogError", Args{"Error": err.Error()}), true)
		return
	}
	m.log = &logView{title: T("logs.popupTitle", Args{"Title": in.Name + " — " + filepath.Base(path)}), lines: lines, follow: true}
}

func newestLog(dir string) string {
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".log") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names) // names start with the date and time
	return filepath.Join(dir, names[len(names)-1])
}

func (l *logView) refresh() {
	if l.sess == nil {
		return
	}
	more, n := l.sess.LinesSince(l.count)
	l.count = n
	l.lines = append(l.lines, more...)
	if len(l.lines) > 20000 {
		l.lines = append([]string(nil), l.lines[len(l.lines)-20000:]...)
	}
}

func (l *logView) resize(*model) {}

// shown returns the lines matching the filter.
func (l *logView) shown() []string {
	if l.filter == "" {
		return l.lines
	}
	f := strings.ToLower(l.filter)
	var out []string
	for _, s := range l.lines {
		if strings.Contains(strings.ToLower(s), f) {
			out = append(out, s)
		}
	}
	return out
}

func (l *logView) height(m *model) int { return max(1, m.h-5) }

func (l *logView) view(m *model) string {
	lines := l.shown()
	h := l.height(m)
	if l.follow {
		l.top = max(0, len(lines)-h)
	}
	l.top = max(0, min(l.top, len(lines)-h))
	state := ""
	if l.sess != nil {
		if l.sess.Running() {
			state = stOK.Render(" ● " + T("logs.running"))
		} else {
			state = stDim.Render(" ○ " + T("logs.finished"))
		}
	}
	head := stBold.Render(l.title) + state + stDim.Render("  "+T("logs.lines", Args{"N": len(l.lines)}))
	if l.filter != "" || l.typing {
		cur := ""
		if l.typing {
			cur = "▏"
		}
		head += "   " + T("logs.filter") + " " + stAccent.Render(l.filter+cur) + stDim.Render("  "+T("logs.matches", Args{"N": len(lines)}))
	}
	if l.follow {
		head += stDim.Render("  · " + T("logs.follow"))
	}
	var b strings.Builder
	b.WriteString(truncate(head, m.w) + "\n")
	for i := l.top; i < len(lines) && i < l.top+h; i++ {
		b.WriteString(colorLine(lines[i]) + "\n")
	}
	return b.String()
}

func colorLine(s string) string {
	s = strings.ReplaceAll(s, "\t", "    ")
	switch logs.Classify(s) {
	case logs.LevelError, logs.LevelFatal, logs.LevelStack:
		return stErr.Render(s)
	case logs.LevelWarn:
		return stWarn.Render(s)
	case logs.LevelDebug:
		return stDim.Render(s)
	case logs.LevelLauncher:
		return stAccent.Render(s)
	}
	return s
}

func (l *logView) key(m *model, k tea.KeyMsg) tea.Cmd {
	s := k.String()
	if l.typing {
		switch s {
		case "enter", "esc":
			l.typing = false
		case "backspace":
			if r := []rune(l.filter); len(r) > 0 {
				l.filter = string(r[:len(r)-1])
			}
		default:
			if k.Type == tea.KeyRunes || k.Type == tea.KeySpace {
				l.filter += string(k.Runes)
			}
		}
		return nil
	}
	h := l.height(m)
	n := len(l.shown())
	switch s {
	case "esc", "q", "l":
		m.log = nil
	case "/":
		l.typing = true
	case "f":
		l.follow = !l.follow
	case "up", "k":
		l.follow = false
		l.top--
	case "down", "j":
		l.top++
	case "pgup":
		l.follow = false
		l.top -= h
	case "pgdown", " ":
		l.top += h
	case "home", "g":
		l.follow = false
		l.top = 0
	case "end", "G":
		l.follow = true
	}
	l.top = max(0, min(l.top, n-h))
	if l.top >= n-h && s != "f" {
		l.follow = true
	}
	return nil
}
