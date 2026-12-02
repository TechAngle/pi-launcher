package gui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/aarzilli/nucular"

	"pi/internal/applog"
	"pi/internal/config"
	"pi/internal/discord"
	"pi/internal/logs"
)

type settingsState struct {
	portable   bool // portable.txt exists (applies on the next start)
	newAccount *nucular.TextEditor
	jvmArgs    *nucular.TextEditor
	cfKey      *nucular.TextEditor
	customEd   *nucular.TextEditor
	discordMsg string
	discordErr bool
	fontPath   *nucular.TextEditor
	fontList   []fontChoice // built-in + installed (nil until scanned)
	fontScan   bool
	scale      float64
	accSel     int
}

func (s *settingsState) load(cfg config.Settings) {
	s.portable = config.PortableEnabled()
	s.newAccount = newField("")
	s.jvmArgs = newField(cfg.JVMArgs)
	s.cfKey = newField(cfg.CurseForgeKey)
	s.cfKey.PasswordChar = '•'
	s.customEd = newField(cfg.CustomEditor)
	s.fontPath = newField("")
	s.scale = cfg.Scale
	s.accSel = cfg.Active
}

func (a *App) settingsTabUI(w *nucular.Window) {
	s := &a.setTab
	cfg := &a.settings
	changed := false

	a.heading(w, "Appearance")
	w.Row(28).Static(130, 95, 95, 95, 95, 95, 95)
	w.LabelColored("Accent", "LC", a.pal.Dim)
	for _, acc := range config.Accents {
		if w.OptionText(AccentLabel(acc), cfg.Accent == acc) && cfg.Accent != acc {
			cfg.Accent = acc
			a.applyTheme()
			changed = true
		}
	}
	w.Row(28).Static(130, 140, 140)
	w.LabelColored("Background", "LC", a.pal.Dim)
	if w.OptionText("White (light)", !cfg.Dark) && cfg.Dark {
		cfg.Dark = false
		a.applyTheme()
		changed = true
	}
	if w.OptionText("Black (dark)", cfg.Dark) && !cfg.Dark {
		cfg.Dark = true
		a.applyTheme()
		changed = true
	}
	w.Row(28).Static(130, 260, 100)
	w.LabelColored("UI scale", "LC", a.pal.Dim)
	w.PropertyFloat("x", 0.75, &s.scale, 3, 0.05, 0.01, 2)
	if w.ButtonText("Apply") && s.scale != cfg.Scale {
		cfg.Scale = s.scale
		a.applyTheme()
		changed = true
	}

	if a.fontSettings(w) {
		changed = true
	}

	a.heading(w, "Usernames")
	if a.usersEditor(w) {
		changed = true
	}

	a.heading(w, "Game")
	w.Row(28).Static(130, 260, 20, 260)
	w.LabelColored("Memory", "LC", a.pal.Dim)
	if w.PropertyInt("Min MB:", 256, &cfg.MinMemoryMB, 65536, 256, 64) {
		changed = true
	}
	w.Spacing(1)
	if w.PropertyInt("Max MB:", 512, &cfg.MaxMemoryMB, 65536, 256, 64) {
		changed = true
	}
	w.Row(28).Static(130, 0, 90)
	w.LabelColored("JVM arguments", "LC", a.pal.Dim)
	s.jvmArgs.Edit(w)
	if w.ButtonText("Save") {
		cfg.JVMArgs = fieldText(s.jvmArgs)
		changed = true
	}
	w.Row(28).Static(130, 260)
	w.LabelColored("Downloads", "LC", a.pal.Dim)
	if w.PropertyInt("Parallel:", 1, &cfg.Downloads, 64, 1, 1) {
		changed = true
	}

	a.heading(w, "CurseForge")
	w.Row(28).Static(130, 0, 90)
	w.LabelColored("API key", "LC", a.pal.Dim)
	s.cfKey.Edit(w)
	if w.ButtonText("Save") {
		cfg.CurseForgeKey = fieldText(s.cfKey)
		changed = true
	}
	w.Row(20).Static(130, 0)
	w.Spacing(1)
	w.LabelColored("Free key: console.curseforge.com → API keys. Modrinth needs no key.", "LC", a.pal.Dim)

	a.heading(w, "Logs")
	w.Row(28).Static(130, 0)
	w.LabelColored("Open logs with", "LC", a.pal.Dim)
	sel := 0
	var names []string
	for i, e := range logs.EditorChoices {
		names = append(names, logs.EditorLabel(e))
		if e == cfg.Editor {
			sel = i
		}
	}
	if n := comboList(w, a, names, sel); n != sel {
		cfg.Editor = logs.EditorChoices[n]
		changed = true
	}
	if cfg.Editor == config.EditorCustom {
		w.Row(28).Static(130, 0, 90)
		w.LabelColored("Program", "LC", a.pal.Dim)
		s.customEd.Edit(w)
		if w.ButtonText("Save") {
			cfg.CustomEditor = fieldText(s.customEd)
			changed = true
		}
	}

	a.heading(w, "Discord Rich Presence")
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	if w.CheckboxText("Show PI Launcher on my Discord profile (in the launcher and while playing)", &cfg.DiscordEnabled) {
		changed = true
	}
	w.Row(28).Static(130, 0, 120)
	w.LabelColored("Config file", "LC", a.pal.Dim)
	w.LabelColored(config.DiscordINIPath(), "LC", a.pal.Dim)
	if w.ButtonText("Edit file") {
		config.Discord() // creates it with the defaults if missing
		if err := logs.OpenInEditor(config.DiscordINIPath()); err != nil {
			a.noticeLocked("Could not open the file: "+err.Error(), true)
		}
	}
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	w.LabelColored("Application ID and image are set in that file (client_id, large_image); changes apply while the launcher runs.", "LC", a.pal.Dim)
	w.Row(28).Static(130, 120, 120, 0)
	w.Spacing(1)
	if w.ButtonText("Test") {
		dc := config.Discord()
		id, img := dc.ClientID, dc.LargeImage
		s.discordMsg, s.discordErr = "Connecting to Discord…", false
		go func() {
			discord.Default.Set(id, "settings-test", discord.Activity{
				Details: "Testing PI Launcher", State: "Rich Presence works!", Start: time.Now(), LargeImage: img, LargeText: "PI Launcher",
			})
			err := discord.Default.LastError()
			a.mu.Lock()
			if err != nil {
				s.discordMsg, s.discordErr = err.Error(), true
			} else {
				s.discordMsg, s.discordErr = "Check your Discord profile — press Clear when done", false
			}
			a.mu.Unlock()
			a.wnd.Changed()
		}()
	}
	if w.ButtonText("Clear") {
		s.discordMsg = ""
		go discord.Default.Remove(config.Discord().ClientID, "settings-test")
	}
	if s.discordMsg != "" {
		col := a.pal.OK
		if s.discordErr {
			col = a.pal.Err
		}
		w.LabelColored(s.discordMsg, "LC", col)
	} else {
		w.Spacing(1)
	}

	if a.updateSettings(w) {
		changed = true
	}

	a.heading(w, "Folders")
	w.Row(28).Static(130, 0, 120)
	w.LabelColored("Data folder", "LC", a.pal.Dim)
	w.Label(config.Root(), "LC")
	if w.ButtonText("Open") {
		logs.OpenDefault(config.Root())
	}
	w.Row(28).Static(130, 0, 120)
	w.LabelColored("Launcher log", "LC", a.pal.Dim)
	w.Label(applog.Path(), "LC")
	if w.ButtonText("Open log") {
		if err := logs.OpenInEditor(applog.Path()); err != nil {
			a.noticeLocked("Could not open the log: "+err.Error(), true)
		}
	}
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	if w.CheckboxText("Detailed log (every download and installer line; for bug reports)", &cfg.DebugLog) {
		applog.SetDebug(cfg.DebugLog || strings.EqualFold(os.Getenv("PI_LOG_LEVEL"), "debug"))
		changed = true
	}
	a.portableSettings(w)

	if changed {
		if err := config.Save(*cfg); err != nil {
			a.noticeLocked("Could not save settings: "+err.Error(), true)
		} else {
			a.noticeLocked("Settings saved", false)
		}
	}
}

func validName(n string) error {
	if len(n) < 3 || len(n) > 16 {
		return fmt.Errorf("player names must be 3–16 characters")
	}
	for _, r := range n {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return fmt.Errorf("player names may only contain letters, digits and _")
		}
	}
	return nil
}
