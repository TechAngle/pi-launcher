package config

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DiscordConfig is read from <root>/discord_config.ini. It isn't shown in the
// launcher's settings: most people never need it, and whoever does can edit
// the file. Changes are picked up while the launcher runs.
type DiscordConfig struct {
	// ClientID is the Application ID of an app from
	// discord.com/developers/applications (its name is what Discord shows).
	ClientID string
	// LargeImage is an asset key of that app (Rich Presence → Art Assets) or
	// an https:// link; empty shows no image.
	LargeImage string
}

const discordININame = "discord_config.ini"

const discordINITemplate = `; Discord Rich Presence for PI Launcher.
; Turn it on or off in the launcher: Settings -> Discord Rich Presence.
; Changes in this file are applied while the launcher runs.

; Application ID of an app created at https://discord.com/developers/applications
; (Discord shows the app's name). Default: the PI Launcher app.
client_id=%ID%

; Optional big picture: an asset key from that app (Rich Presence -> Art Assets)
; or an https:// link to an image. Leave empty for none.
large_image=%IMG%
`

var (
	discordMu   sync.Mutex
	discordCfg  DiscordConfig
	discordMod  time.Time
	discordSize int64
	discordRead bool
)

// DiscordINIPath is <data folder>/discord_config.ini.
func DiscordINIPath() string { return filepath.Join(Root(), discordININame) }

// Discord returns the Rich Presence configuration, creating discord_config.ini
// with the defaults if it doesn't exist. The file is re-read only when it
// changes, so calling this often is cheap.
func Discord() DiscordConfig {
	p := DiscordINIPath()
	discordMu.Lock()
	defer discordMu.Unlock()
	st, err := os.Stat(p)
	if err != nil {
		writeDiscordINI(p, DiscordConfig{ClientID: DefaultDiscordClientID})
		discordCfg, discordRead = DiscordConfig{ClientID: DefaultDiscordClientID}, false
		return discordCfg
	}
	if discordRead && st.ModTime().Equal(discordMod) && st.Size() == discordSize {
		return discordCfg
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return DiscordConfig{ClientID: DefaultDiscordClientID}
	}
	discordCfg = parseDiscordINI(data)
	discordMod, discordSize, discordRead = st.ModTime(), st.Size(), true
	return discordCfg
}

// parseDiscordINI reads key=value lines; ';' and '#' start comments and
// [sections] are ignored. A missing or empty client_id means the default.
func parseDiscordINI(data []byte) DiscordConfig {
	c := DiscordConfig{}
	sc := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == ';' || line[0] == '#' || line[0] == '[' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "client_id", "application_id":
			c.ClientID = v
		case "large_image", "image":
			c.LargeImage = v
		}
	}
	if c.ClientID == "" {
		c.ClientID = DefaultDiscordClientID
	}
	return c
}

func writeDiscordINI(p string, c DiscordConfig) error {
	s := strings.NewReplacer("%ID%", c.ClientID, "%IMG%", c.LargeImage).Replace(discordINITemplate)
	s = strings.ReplaceAll(s, "\n", "\r\n") // Notepad-friendly
	return os.WriteFile(p, []byte(s), 0o644)
}

// migrateDiscord moves the Application ID / image that older versions kept in
// settings.json into discord_config.ini (only if the file doesn't exist yet).
func migrateDiscord(id, img string) {
	if (id == "" || id == DefaultDiscordClientID) && img == "" {
		return
	}
	p := DiscordINIPath()
	if _, err := os.Stat(p); err == nil {
		return
	}
	if id == "" {
		id = DefaultDiscordClientID
	}
	writeDiscordINI(p, DiscordConfig{ClientID: id, LargeImage: img})
}
