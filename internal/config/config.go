// Package config stores launcher-wide settings and well-known paths.
package config

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
)

// Accent colours. Each can be combined with a light (white) or dark (black) background.
const (
	AccentPink   = "pink"
	AccentRed    = "red"
	AccentGray   = "gray"
	AccentLime   = "lime"
	AccentYellow = "yellow"
	AccentBlue   = "blue"
)

// Accents lists every accent in display order.
var Accents = []string{AccentPink, AccentRed, AccentGray, AccentLime, AccentYellow, AccentBlue}

// legacy theme names (v0.1.0)
const (
	themePinkWhite = "pink-white"
	themePinkBlack = "pink-black"
)

// DefaultDiscordClientID is the PI Launcher application on Discord.
const DefaultDiscordClientID = "700342616775983196"

// NewDefaultUsername returns "PIL_player" followed by a random 4-digit number
// (14 characters, within Minecraft's 16 character limit).
func NewDefaultUsername() string {
	return fmt.Sprintf("PIL_player%04d", rand.IntN(10000))
}

// Editors that can be used to open log files.
const (
	EditorVSCode  = "vscode"
	EditorSublime = "sublime"
	EditorNotepad = "notepad"
	EditorSystem  = "system"
	EditorCustom  = "custom"
)

// Settings is persisted in <root>/settings.json.
type Settings struct {
	Accent string  `json:"accent"`
	Dark   bool    `json:"dark"`
	Theme  string  `json:"theme,omitempty"` // legacy, migrated into Accent/Dark
	Scale  float64 `json:"scale"`
	// Fonts: "" = built-in default, "builtin:<id>" or a path to a .ttf/.ttc file.
	UIFont      string   `json:"uiFont"`
	LogFont     string   `json:"logFont"`
	FontSize    int      `json:"fontSize"`    // interface font size before UI scaling
	CJKFallback bool     `json:"cjkFallback"` // also fall back to a Windows CJK font
	Accounts    []string `json:"accounts"`
	Active      int      `json:"activeAccount"`

	MinMemoryMB int    `json:"minMemoryMB"`
	MaxMemoryMB int    `json:"maxMemoryMB"`
	JVMArgs     string `json:"jvmArgs"`
	// DefaultJava is a java executable path; empty means "pick automatically".
	DefaultJava  string `json:"defaultJava"`
	WindowWidth  int    `json:"windowWidth"`
	WindowHeight int    `json:"windowHeight"`

	CurseForgeKey string `json:"curseforgeApiKey"`

	// Discord Rich Presence on/off. The Application ID and image live in
	// discord_config.ini (see Discord).
	DiscordEnabled bool `json:"discordEnabled"`

	Editor       string `json:"editor"`
	CustomEditor string `json:"customEditor"`

	Downloads     int  `json:"parallelDownloads"`
	ShowSnapshots bool `json:"showSnapshots"`
}

func defaults() Settings {
	return Settings{
		Accent:      AccentPink,
		Scale:       1.25,
		FontSize:    13,
		Accounts:    []string{NewDefaultUsername()},
		MinMemoryMB: 512,
		MaxMemoryMB: 4096,
		JVMArgs:     "-XX:+UseG1GC -XX:+UnlockExperimentalVMOptions -XX:G1NewSizePercent=20 -XX:G1ReservePercent=20 -XX:MaxGCPauseMillis=50",
		Editor:      EditorSystem,
		Downloads:   12,

		DiscordEnabled: true,
	}
}

var (
	mu       sync.Mutex
	rootDir  string
	settings Settings
)

// Root returns the launcher data directory.
//
// If a file named "portable.txt" lives next to the executable, the directory of
// the executable is used ("portable mode"), otherwise %APPDATA%/PILauncher
// (or the OS equivalent).
func Root() string {
	mu.Lock()
	defer mu.Unlock()
	if rootDir != "" {
		return rootDir
	}
	if v := os.Getenv("PI_LAUNCHER_HOME"); v != "" {
		rootDir = v
	} else if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(dir, "portable.txt")); err == nil {
			rootDir = filepath.Join(dir, "data")
		}
	}
	if rootDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base = "."
		}
		rootDir = filepath.Join(base, "PILauncher")
	}
	os.MkdirAll(rootDir, 0o755)
	return rootDir
}

func InstancesDir() string { return filepath.Join(Root(), "instances") }
func SharedDir() string    { return filepath.Join(Root(), "shared") }
func LogsDir() string      { return filepath.Join(Root(), "logs") }
func CacheDir() string     { return filepath.Join(Root(), "cache") }

func settingsPath() string { return filepath.Join(Root(), "settings.json") }

// Load reads settings from disk (or defaults).
func Load() Settings {
	s := defaults()
	migrated := false
	if data, err := os.ReadFile(settingsPath()); err == nil {
		_ = json.Unmarshal(data, &s)
		// older versions kept these in settings.json
		var old struct {
			ID  string `json:"discordClientId"`
			Img string `json:"discordImage"`
		}
		if json.Unmarshal(data, &old) == nil {
			migrateDiscord(old.ID, old.Img)
			migrated = old.ID != "" || old.Img != ""
		}
	}
	// v0.1.0 created a placeholder "Player" account; replace it with a real default name
	_, statErr := os.Stat(settingsPath())
	persist := statErr != nil || migrated // first run: save so the random default name stays the same
	if len(s.Accounts) == 0 || (len(s.Accounts) == 1 && s.Accounts[0] == "Player") {
		s.Accounts = []string{NewDefaultUsername()}
		persist = true
	}
	if s.Active < 0 || s.Active >= len(s.Accounts) {
		s.Active = 0
	}
	if s.Scale < 0.75 || s.Scale > 3 {
		s.Scale = 1.25
	}
	if s.Downloads <= 0 {
		s.Downloads = 12
	}
	if s.FontSize < 8 || s.FontSize > 32 {
		s.FontSize = 13
	}
	switch s.Theme {
	case themePinkBlack:
		s.Accent, s.Dark = AccentPink, true
	case themePinkWhite:
		s.Accent, s.Dark = AccentPink, false
	}
	s.Theme = ""
	valid := false
	for _, a := range Accents {
		valid = valid || a == s.Accent
	}
	if !valid {
		s.Accent = AccentPink
	}
	mu.Lock()
	settings = s
	mu.Unlock()
	if persist {
		_ = Save(s)
	}
	return s
}

// Get returns a copy of the current settings.
func Get() Settings {
	mu.Lock()
	defer mu.Unlock()
	s := settings
	s.Accounts = append([]string(nil), settings.Accounts...)
	return s
}

// Save stores the settings in memory and on disk.
func Save(s Settings) error {
	mu.Lock()
	settings = s
	mu.Unlock()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath(), data, 0o644)
}

// Username returns the active offline account name.
func (s Settings) Username() string {
	if s.Active >= 0 && s.Active < len(s.Accounts) {
		return s.Accounts[s.Active]
	}
	return NewDefaultUsername()
}
