package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	xlang "golang.org/x/text/language"
	"gopkg.in/yaml.v3"

	"pi/internal/config"
	"pi/internal/instance"
)

func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "pil-tui")
	os.Setenv("PI_LAUNCHER_HOME", dir)
	config.Load()
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const testW, testH = 110, 30

// newModel is Run without the terminal: messages the model sends to itself
// are collected in sent.
func newModel(t *testing.T, lang string) (*model, *[]tea.Msg) {
	t.Helper()
	b := i18n.NewBundle(xlang.English)
	b.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)
	files, _ := filepath.Glob("../../cmd/pi-launcher/locales/*.yaml")
	for _, f := range files {
		if _, err := b.LoadMessageFile(f); err != nil {
			t.Fatal(err)
		}
	}
	bundle, sysLangs = b, func() []string { return nil }
	m := &model{settings: config.Get(), sessions: nil}
	m.settings.Language = lang
	setLanguage(lang)
	m.create.init()
	m.browse.init()
	m.players.init()
	m.reloadInstances()
	var sent []tea.Msg
	m.send = func(msg tea.Msg) { sent = append(sent, msg) }
	m.Update(tea.WindowSizeMsg{Width: testW, Height: testH})
	return m, &sent
}

func press(m *model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m.Update(msg)
	}
}

// view renders the screen and checks that it fits the terminal.
func view(t *testing.T, m *model) string {
	t.Helper()
	v := m.View()
	lines := strings.Split(v, "\n")
	if len(lines) != testH {
		t.Errorf("%d lines, want %d:\n%s", len(lines), testH, v)
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w > testW {
			t.Errorf("line %d is %d wide: %q", i, w, l)
		}
	}
	return v
}

func TestInstances(t *testing.T) {
	m, _ := newModel(t, "en")
	if v := view(t, m); !strings.Contains(v, "No instances yet") || !strings.Contains(v, "PI Launcher") {
		t.Fatalf("empty screen:\n%s", v)
	}
	in, err := instance.New("Test World", instance.FormatInstance, "1.21.1", "fabric", "0.16.5")
	if err != nil {
		t.Fatal(err)
	}
	m.reloadInstances()
	v := view(t, m)
	for _, want := range []string{"Test World", "1.21.1", "Fabric 0.16.5", "Not installed yet"} {
		if !strings.Contains(v, want) {
			t.Errorf("no %q in\n%s", want, v)
		}
	}

	press(m, "t") // skins off
	if l, _ := instance.Load(in.Dir()); !l.NoSkins {
		t.Error("t didn't turn skins off")
	}
	press(m, "d")
	if !strings.Contains(view(t, m), `Delete "Test World"`) {
		t.Fatal("no delete question")
	}
	press(m, "n") // no
	if len(instance.List()) != 1 {
		t.Fatal("deleted after saying no")
	}
	press(m, "d", "y")
	if len(instance.List()) != 0 || len(m.instances) != 0 {
		t.Fatal("not deleted")
	}
}

func TestPlayers(t *testing.T) {
	m, _ := newModel(t, "en")
	press(m, "4")
	if m.scr != scrPlayers {
		t.Fatalf("screen %d", m.scr)
	}
	press(m, "a", "x", "!", "enter")
	if !m.noticeErr || !strings.Contains(m.notice, "3–16") {
		t.Errorf("bad name accepted: %q", m.notice)
	}
	press(m, "esc", "a", "B", "o", "b", "_", "1", "enter")
	if got := config.Get().Username(); got != "Bob_1" {
		t.Fatalf("active player %q", got)
	}
	if v := view(t, m); !strings.Contains(v, "Bob_1") || !strings.Contains(v, "active") {
		t.Errorf("players screen:\n%s", v)
	}
	press(m, "up", "enter") // the first player
	if got := config.Get().Username(); got == "Bob_1" {
		t.Error("Enter didn't switch the player")
	}
	press(m, "down", "d")
	if len(config.Get().Accounts) != 1 {
		t.Errorf("accounts %v", config.Get().Accounts)
	}
}

func TestCreateAndSettings(t *testing.T) {
	m, _ := newModel(t, "uk")
	press(m, "2")
	if !strings.Contains(view(t, m), "Створення нової збірки") {
		t.Fatalf("create screen in Ukrainian:\n%s", view(t, m))
	}
	// the name field takes digits instead of switching screens
	press(m, "5")
	if m.scr != scrCreate || m.create.name.Value() != "5" {
		t.Fatalf("screen %d, name %q", m.scr, m.create.name.Value())
	}
	press(m, "down", "5") // out of the field: 5 is the settings screen
	if m.scr != scrSettings {
		t.Fatalf("screen %d", m.scr)
	}
	before := m.settings.MaxMemoryMB
	press(m, "down", "l")
	if config.Get().MaxMemoryMB != before+512 {
		t.Errorf("memory %d → %d", before, config.Get().MaxMemoryMB)
	}
	press(m, "up", "l") // language: next after Ukrainian
	if m.settings.Language == "uk" || !strings.Contains(view(t, m), "PI Launcher") {
		t.Errorf("language %q", m.settings.Language)
	}
}

func TestPicker(t *testing.T) {
	m, _ := newModel(t, "en")
	var got any
	m.openPicker("Pick", []pickItem{{label: "1.20.1", value: "a"}, {label: "1.21", value: "b"}, {label: "1.21.1", value: "c"}}, "b",
		func(m *model, it pickItem) { got = it.value })
	if m.picker.sel != 1 {
		t.Errorf("starts at %d, want the current item", m.picker.sel)
	}
	press(m, "2", "1", ".", "1", "enter")
	if got != "c" || m.picker != nil {
		t.Fatalf("picked %v", got)
	}
	view(t, m)
}

func TestLogView(t *testing.T) {
	m, _ := newModel(t, "en")
	in, _ := instance.New("Logged", instance.FormatInstance, "1.21.1", "vanilla", "")
	os.MkdirAll(in.LogsDir(), 0o755)
	var lines []string
	for i := range 100 {
		lines = append(lines, "[12:00:00] [main/INFO]: line "+string(rune('a'+i%26)))
	}
	lines = append(lines, "[12:00:01] [main/ERROR]: boom")
	os.WriteFile(filepath.Join(in.LogsDir(), "2026-01-01_12-00-00.log"), []byte(strings.Join(lines, "\n")), 0o644)
	m.reloadInstances()
	press(m, "l")
	if m.log == nil {
		t.Fatalf("no log view: %q", m.notice)
	}
	if v := view(t, m); !strings.Contains(v, "boom") {
		t.Errorf("follow mode doesn't show the end:\n%s", v)
	}
	press(m, "/", "b", "o", "o", "m", "enter")
	if v := view(t, m); !strings.Contains(v, "matches: 1") {
		t.Errorf("filter:\n%s", v)
	}
	press(m, "esc")
	if m.log != nil {
		t.Error("Esc didn't close the log")
	}
	in.Delete()
}
