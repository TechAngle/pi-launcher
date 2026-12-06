package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"pi/internal/config"
	"pi/internal/skins"
)

type playersState struct {
	sel    int
	adding bool
	input  textinput.Model
}

func (p *playersState) init() {
	p.input = textinput.New()
	p.input.CharLimit = 16
	p.input.Prompt = "› "
}

func (p *playersState) typing() bool { return p.adding }

func (p *playersState) forward(msg tea.Msg) tea.Cmd {
	if !p.adding {
		return nil
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return cmd
}

func validName(n string) error {
	if len(n) < 3 || len(n) > 16 {
		return errors.New(T("users.badLength"))
	}
	for _, r := range n {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return errors.New(T("users.badChars"))
		}
	}
	return nil
}

func hasUser(list []string, name string) bool {
	for _, u := range list {
		if strings.EqualFold(u, name) {
			return true
		}
	}
	return false
}

func (m *model) saveSettings() {
	if err := config.Save(m.settings); err != nil {
		m.setNotice(T("notice.saveSettingsError", Args{"Error": err.Error()}), true)
	}
}

// addUser makes name the active player; it reports false when the name
// isn't allowed.
func (m *model) addUser(name string) bool {
	if err := validName(name); err != nil {
		m.setNotice(err.Error(), true)
		return false
	}
	if hasUser(m.settings.Accounts, name) {
		m.setNotice(T("users.exists", Args{"Name": name}), true)
		return false
	}
	m.settings.Accounts = append(m.settings.Accounts, name)
	m.settings.Active = len(m.settings.Accounts) - 1
	m.players.sel = m.settings.Active
	m.saveSettings()
	return true
}

func (p *playersState) key(m *model, k tea.KeyMsg) tea.Cmd {
	s := k.String()
	if p.adding {
		switch s {
		case "esc":
			p.adding = false
			p.input.Blur()
		case "enter":
			if m.addUser(strings.TrimSpace(p.input.Value())) {
				p.adding = false
				p.input.Blur()
				p.input.SetValue("")
			}
		default:
			var cmd tea.Cmd
			p.input, cmd = p.input.Update(k)
			return cmd
		}
		return nil
	}
	cfg := &m.settings
	n := len(cfg.Accounts)
	switch s {
	case "up", "k":
		if p.sel > 0 {
			p.sel--
		}
	case "down", "j":
		if p.sel < n-1 {
			p.sel++
		}
	case "enter", "u":
		if p.sel < n {
			cfg.Active = p.sel
			m.saveSettings()
		}
	case "a", "+":
		p.adding = true
		p.input.SetValue("")
		return p.input.Focus()
	case "r":
		name := config.NewDefaultUsername()
		for hasUser(cfg.Accounts, name) {
			name = config.NewDefaultUsername()
		}
		m.addUser(name)
	case "d", "delete":
		if n <= 1 || p.sel >= n {
			return nil
		}
		i := p.sel
		cfg.Accounts = append(cfg.Accounts[:i:i], cfg.Accounts[i+1:]...)
		if cfg.Active > i || cfg.Active >= len(cfg.Accounts) {
			cfg.Active--
		}
		cfg.Active = max(cfg.Active, 0)
		p.sel = min(p.sel, len(cfg.Accounts)-1)
		m.saveSettings()
	}
	return nil
}

func (p *playersState) view(m *model) string {
	var b strings.Builder
	b.WriteString(stBold.Render(T("users.count", Args{"N": len(m.settings.Accounts)})) + "\n\n")
	for i, u := range m.settings.Accounts {
		row := fmt.Sprintf("%-16s", u)
		var marks []string
		if i == m.settings.Active {
			marks = append(marks, stOK.Render("● "+T("users.active")))
		}
		sk := skins.Load(u)
		if sk.Skin != nil {
			model := T("skins.classic")
			if sk.Slim {
				model = T("skins.slim")
			}
			marks = append(marks, stDim.Render(T("tab.skins")+": "+model))
		}
		if sk.Cape != nil {
			marks = append(marks, stDim.Render(T("tui.cape")))
		}
		if i == p.sel && !p.adding {
			row = stSel.Render(" " + row + " ")
		} else {
			row = " " + row + " "
		}
		b.WriteString(row + "  " + strings.Join(marks, "  ") + "\n")
	}
	b.WriteString("\n")
	if p.adding {
		b.WriteString(T("users.add") + ": " + p.input.View() + "\n")
	}
	b.WriteString(wrap(m, stDim, T("users.hint")) + "\n")
	b.WriteString(wrap(m, stDim, T("tui.skinsInGUI", Args{"Folder": skins.Dir()})) + "\n")
	return b.String()
}

func (p *playersState) help() string {
	if p.adding {
		return T("tui.help.input")
	}
	return T("tui.help.players")
}

// ---- settings ----

type settingsState struct{ sel int }

const (
	rowLanguage = iota
	rowMemory
	rowDownloads
	rowDiscord
	rowCount
)

func (st *settingsState) key(m *model, s string) tea.Cmd {
	delta := 0
	switch s {
	case "up", "k":
		st.sel = (st.sel + rowCount - 1) % rowCount
	case "down", "j":
		st.sel = (st.sel + 1) % rowCount
	case "left", "h", "-":
		delta = -1
	case "right", "l", "+", "enter", " ":
		delta = 1
	}
	if delta == 0 {
		return nil
	}
	cfg := &m.settings
	switch st.sel {
	case rowLanguage:
		codes := []string{""}
		for _, l := range languages() {
			codes = append(codes, l.code)
		}
		i := 0
		for j, c := range codes {
			if c == cfg.Language {
				i = j
			}
		}
		cfg.Language = codes[(i+delta+len(codes))%len(codes)]
		setLanguage(cfg.Language)
	case rowMemory:
		cfg.MaxMemoryMB = max(512, min(65536, cfg.MaxMemoryMB+delta*512))
		cfg.MinMemoryMB = min(cfg.MinMemoryMB, cfg.MaxMemoryMB)
	case rowDownloads:
		cfg.Downloads = max(1, min(64, cfg.Downloads+delta))
	case rowDiscord:
		cfg.DiscordEnabled = !cfg.DiscordEnabled
	}
	m.saveSettings()
	return nil
}

func (st *settingsState) view(m *model) string {
	cfg := m.settings
	lang := T("lang.auto", Args{"Language": languageName(append(sysLangs(), "en")...)})
	if cfg.Language != "" {
		lang = languageName(cfg.Language)
	}
	discord := T("tui.off")
	if cfg.DiscordEnabled {
		discord = T("tui.on")
	}
	rows := [rowCount][2]string{
		{T("lang.label"), lang},
		{T("tui.maxMemory"), fmt.Sprintf("%d MB", cfg.MaxMemoryMB)},
		{T("tui.parallelDownloads"), fmt.Sprint(cfg.Downloads)},
		{T("tui.discord"), discord},
	}
	keyW := 0
	for _, r := range rows {
		keyW = max(keyW, len([]rune(r[0])))
	}
	var b strings.Builder
	b.WriteString(stBold.Render(T("tab.settings")) + "\n\n")
	for i, r := range rows {
		val := "‹ " + r[1] + " ›"
		if i == st.sel {
			val = stSel.Render(" " + val + " ")
		} else {
			val = " " + val + " "
		}
		b.WriteString(" " + stDim.Render(pad(r[0], keyW)) + "  " + val + "\n")
	}
	b.WriteString("\n" + wrap(m, stDim, T("tui.moreInGUI", Args{"Folder": config.Root()})) + "\n")
	return b.String()
}
