package config

import (
	"os"
	"strings"
	"testing"
)

func TestParseDiscordINI(t *testing.T) {
	c := parseDiscordINI([]byte("\xEF\xBB\xBF; comment\r\n[discord]\r\nclient_id = \"123\"\r\nlarge_image=https://x/y.png\r\n"))
	if c.ClientID != "123" || c.LargeImage != "https://x/y.png" {
		t.Fatalf("got %+v", c)
	}
	if c := parseDiscordINI([]byte("client_id=\n")); c.ClientID != DefaultDiscordClientID {
		t.Fatalf("empty id: got %+v", c)
	}
}

func TestDiscordFileAndMigration(t *testing.T) {
	dir := t.TempDir()
	mu.Lock()
	old := rootDir
	rootDir = dir
	mu.Unlock()
	defer func() { mu.Lock(); rootDir = old; mu.Unlock() }()

	// settings.json from an older version with a custom app
	os.WriteFile(settingsPath(), []byte(`{"discordClientId":"42","discordImage":"logo"}`), 0o644)
	Load()
	if c := Discord(); c.ClientID != "42" || c.LargeImage != "logo" {
		t.Fatalf("migration: got %+v", c)
	}
	data, _ := os.ReadFile(settingsPath())
	if strings.Contains(string(data), "discordClientId") {
		t.Error("settings.json still has discordClientId")
	}

	// edits are picked up
	os.WriteFile(DiscordINIPath(), []byte("client_id=7\n"), 0o644)
	if c := Discord(); c.ClientID != "7" || c.LargeImage != "" {
		t.Fatalf("reload: got %+v", c)
	}

	// a deleted file is recreated with the defaults
	os.Remove(DiscordINIPath())
	if c := Discord(); c.ClientID != DefaultDiscordClientID {
		t.Fatalf("default: got %+v", c)
	}
	if _, err := os.Stat(DiscordINIPath()); err != nil {
		t.Error("file not recreated")
	}
}
