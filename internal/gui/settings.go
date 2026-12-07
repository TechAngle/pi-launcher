package gui

import (
	"errors"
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

	a.heading(w, T("set.appearance"))
	if a.languageSettings(w) {
		changed = true
	}
	w.Row(28).Static(130, 95, 95, 95, 95, 95, 95)
	w.LabelColored(T("set.accent"), "LC", a.pal.Dim)
	for _, acc := range config.Accents {
		if w.OptionText(AccentLabel(acc), cfg.Accent == acc) && cfg.Accent != acc {
			cfg.Accent = acc
			a.applyTheme()
			changed = true
		}
	}
	w.Row(28).Static(130, 140, 140)
	w.LabelColored(T("set.background"), "LC", a.pal.Dim)
	if w.OptionText(T("set.light"), !cfg.Dark) && cfg.Dark {
		cfg.Dark = false
		a.applyTheme()
		changed = true
	}
	if w.OptionText(T("set.dark"), cfg.Dark) && !cfg.Dark {
		cfg.Dark = true
		a.applyTheme()
		changed = true
	}
	w.Row(28).Static(130, 260, 100)
	w.LabelColored(T("set.scale"), "LC", a.pal.Dim)
	w.PropertyFloat("x", 0.75, &s.scale, 3, 0.05, 0.01, 2)
	if w.ButtonText(T("common.apply")) && s.scale != cfg.Scale {
		cfg.Scale = s.scale
		a.applyTheme()
		changed = true
	}

	if a.fontSettings(w) {
		changed = true
	}

	a.heading(w, T("set.usernames"))
	if a.usersEditor(w) {
		changed = true
	}

	a.heading(w, T("set.game"))
	w.Row(28).Static(130, 260, 20, 260)
	w.LabelColored(T("set.memory"), "LC", a.pal.Dim)
	if w.PropertyInt(T("set.minMB"), 256, &cfg.MinMemoryMB, 65536, 256, 64) {
		changed = true
	}
	w.Spacing(1)
	if w.PropertyInt(T("set.maxMB"), 512, &cfg.MaxMemoryMB, 65536, 256, 64) {
		changed = true
	}
	w.Row(28).Static(130, 0, 90)
	w.LabelColored(T("set.jvmArgs"), "LC", a.pal.Dim)
	s.jvmArgs.Edit(w)
	if w.ButtonText(T("common.save")) {
		cfg.JVMArgs = fieldText(s.jvmArgs)
		changed = true
	}
	w.Row(28).Static(130, 260)
	w.LabelColored(T("set.downloads"), "LC", a.pal.Dim)
	if w.PropertyInt(T("set.parallel"), 1, &cfg.Downloads, 64, 1, 1) {
		changed = true
	}

	a.heading(w, "CurseForge")
	w.Row(28).Static(130, 0, 90)
	w.LabelColored(T("set.apiKey"), "LC", a.pal.Dim)
	s.cfKey.Edit(w)
	if w.ButtonText(T("common.save")) {
		cfg.CurseForgeKey = fieldText(s.cfKey)
		changed = true
	}
	w.Row(20).Static(130, 0)
	w.Spacing(1)
	w.LabelColored(T("set.cfHint"), "LC", a.pal.Dim)

	a.heading(w, T("tab.logs"))
	w.Row(28).Static(130, 0)
	w.LabelColored(T("set.openLogsWith"), "LC", a.pal.Dim)
	sel := 0
	var names []string
	for i, e := range logs.EditorChoices {
		names = append(names, editorLabel(e))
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
		w.LabelColored(T("set.program"), "LC", a.pal.Dim)
		s.customEd.Edit(w)
		if w.ButtonText(T("common.save")) {
			cfg.CustomEditor = fieldText(s.customEd)
			changed = true
		}
	}

	a.heading(w, T("set.overlay"))
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	showOverlay := !cfg.NoOverlay
	if w.CheckboxText(T("set.overlayShow"), &showOverlay) {
		cfg.NoOverlay = !showOverlay
		changed = true
	}

	a.heading(w, "Discord Rich Presence")
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	if w.CheckboxText(T("set.discordShow"), &cfg.DiscordEnabled) {
		changed = true
	}
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	showNames := !cfg.DiscordHideNames
	if w.CheckboxText(T("set.discordNames"), &showNames) {
		cfg.DiscordHideNames = !showNames
		changed = true
	}
	w.Row(28).Static(130, 0, 120)
	w.LabelColored(T("set.configFile"), "LC", a.pal.Dim)
	w.LabelColored(config.DiscordINIPath(), "LC", a.pal.Dim)
	if w.ButtonText(T("set.editFile")) {
		config.Discord() // creates it with the defaults if missing
		if err := logs.OpenInEditor(config.DiscordINIPath()); err != nil {
			a.noticeLocked(T("notice.openFileError", Args{"Error": err.Error()}), true)
		}
	}
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	w.LabelColored(T("set.discordFileHint"), "LC", a.pal.Dim)
	w.Row(28).Static(130, 120, 120, 0)
	w.Spacing(1)
	if w.ButtonText(T("set.test")) {
		dc := config.Discord()
		id, img := dc.ClientID, dc.LargeImage
		s.discordMsg, s.discordErr = T("set.discordConnecting"), false
		go func() {
			discord.Default.Set(id, "settings-test", discord.Activity{
				Details: T("presence.testDetails"), State: T("presence.testState"), Start: time.Now(), LargeImage: img, LargeText: "PI Launcher",
			})
			err := discord.Default.LastError()
			a.mu.Lock()
			if err != nil {
				s.discordMsg, s.discordErr = err.Error(), true
			} else {
				s.discordMsg, s.discordErr = T("set.discordCheck"), false
			}
			a.mu.Unlock()
			a.wnd.Changed()
		}()
	}
	if w.ButtonText(T("set.clear")) {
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

	a.heading(w, T("set.folders"))
	w.Row(28).Static(130, 0, 120)
	w.LabelColored(T("set.dataFolder"), "LC", a.pal.Dim)
	w.Label(config.Root(), "LC")
	if w.ButtonText(T("common.open")) {
		logs.OpenDefault(config.Root())
	}
	w.Row(28).Static(130, 0, 120)
	w.LabelColored(T("set.launcherLog"), "LC", a.pal.Dim)
	w.Label(applog.Path(), "LC")
	if w.ButtonText(T("set.openLog")) {
		if err := logs.OpenInEditor(applog.Path()); err != nil {
			a.noticeLocked(T("notice.openLogError", Args{"Error": err.Error()}), true)
		}
	}
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	if w.CheckboxText(T("set.debugLog"), &cfg.DebugLog) {
		applog.SetDebug(cfg.DebugLog || strings.EqualFold(os.Getenv("PI_LOG_LEVEL"), "debug"))
		changed = true
	}
	a.portableSettings(w)

	if changed {
		if err := config.Save(*cfg); err != nil {
			a.noticeLocked(T("notice.saveSettingsError", Args{"Error": err.Error()}), true)
		} else {
			a.noticeLocked(T("notice.settingsSaved"), false)
		}
	}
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

// editorLabel is the name of an editor choice for "Open logs with".
func editorLabel(id string) string {
	switch id {
	case config.EditorVSCode:
		return "Visual Studio Code"
	case config.EditorSublime:
		return "Sublime Text"
	case config.EditorNotepad:
		return T("editor.notepad")
	case config.EditorCustom:
		return T("editor.custom")
	default:
		return T("editor.system")
	}
}
