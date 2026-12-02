package gui

import (
	"fmt"
	"time"

	"github.com/aarzilli/nucular"

	"pi/internal/config"
	"pi/internal/discord"
	"pi/internal/logs"
)

type settingsState struct {
	newAccount *nucular.TextEditor
	jvmArgs    *nucular.TextEditor
	cfKey      *nucular.TextEditor
	customEd   *nucular.TextEditor
	discordID  *nucular.TextEditor
	discordImg *nucular.TextEditor
	discordMsg string
	discordErr bool
	fontPath   *nucular.TextEditor
	fontList   []fontChoice // built-in + installed (nil until scanned)
	fontScan   bool
	scale      float64
	accSel     int
}

func (s *settingsState) load(cfg config.Settings) {
	s.newAccount = newField("")
	s.jvmArgs = newField(cfg.JVMArgs)
	s.cfKey = newField(cfg.CurseForgeKey)
	s.cfKey.PasswordChar = '•'
	s.customEd = newField(cfg.CustomEditor)
	s.discordID = newField(cfg.DiscordClientID)
	s.discordImg = newField(cfg.DiscordImage)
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
	w.Row(28).Static(130, 0, 90)
	w.LabelColored("Application ID", "LC", a.pal.Dim)
	s.discordID.Edit(w)
	if w.ButtonText("Save") {
		cfg.DiscordClientID = fieldText(s.discordID)
		changed = true
	}
	w.Row(28).Static(130, 0, 90)
	w.LabelColored("Image (optional)", "LC", a.pal.Dim)
	s.discordImg.Edit(w)
	if w.ButtonText("Save") {
		cfg.DiscordImage = fieldText(s.discordImg)
		changed = true
	}
	w.Row(40).Static(130, 0)
	w.Spacing(1)
	w.LabelWrapColored("Create an application named \"PI Launcher\" at discord.com/developers/applications and paste its Application ID. The image can be an asset key from that app (Rich Presence → Art Assets) or an https link.", a.pal.Dim)
	w.Row(28).Static(130, 120, 120, 0)
	w.Spacing(1)
	if w.ButtonText("Test") {
		id := fieldText(s.discordID)
		img := fieldText(s.discordImg)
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
		id := fieldText(s.discordID)
		s.discordMsg = ""
		go discord.Default.Remove(id, "settings-test")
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

	a.heading(w, "Folders")
	w.Row(28).Static(130, 0, 120)
	w.LabelColored("Data folder", "LC", a.pal.Dim)
	w.Label(config.Root(), "LC")
	if w.ButtonText("Open") {
		logs.OpenDefault(config.Root())
	}
	w.Row(40).Static(130, 0)
	w.Spacing(1)
	w.LabelWrapColored(fmt.Sprintf("Put an empty portable.txt next to the launcher executable to keep data next to it, or set PI_LAUNCHER_HOME. Logs: %s", config.LogsDir()), a.pal.Dim)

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
