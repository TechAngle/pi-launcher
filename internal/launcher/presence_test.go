package launcher

import (
	"testing"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/config"
	"pi/internal/instance"
	"pi/internal/platform"
)

func TestGameState(t *testing.T) {
	steps := []struct {
		line  string
		phase gamePhase
		name  string
	}{
		{"[PI] Command: java -jar ... Connecting to evil.example, 1", phaseLoading, ""},
		{"[12:00:01] [Render thread/INFO]: Setting user: Steve", phaseLoading, ""},
		// Fabric's log format
		{"[12:00:09] [Render thread/INFO] (Minecraft) Sound engine started", phaseMenu, ""},
		{"[12:00:20] [Server thread/INFO]: Starting integrated minecraft server version 1.20.1", phaseSingle, ""},
		{`[12:00:20] [Server thread/INFO]: Preparing level "My World"`, phaseSingle, "My World"},
		{"[12:00:30] [Render thread/INFO]: [System] [CHAT] Connecting to fake.example, 25565", phaseSingle, "My World"},
		{"[12:05:00] [Server thread/INFO]: Stopping server", phaseMenu, ""},
		// 1.20.2+ connects from its own thread; Forge names the logger
		{"[12:06:00] [Server Connector #1/INFO] [net.minecraft.client.gui.screens.ConnectScreen/]: Connecting to mc.example.net, 25565", phaseMulti, "mc.example.net"},
		{"[12:07:00] [Render thread/INFO]: Stopping server", phaseMulti, "mc.example.net"}, // not ours on a server
		{"[12:08:00] [Render thread/INFO]: Client disconnected with reason: Kicked", phaseMenu, ""},
		// 1.8-1.12
		{"[12:09:00] [Client thread/INFO]: Connecting to play.example.org, 25566", phaseMulti, "play.example.org:25566"},
	}
	var g gameState
	for _, s := range steps {
		g.feed(s.line)
		if g.phase != s.phase || g.name != s.name {
			t.Fatalf("after %q: %v %q, want %v %q", s.line, g.phase, g.name, s.phase, s.name)
		}
	}
	if g.feed("[12:10:00] [Render thread/INFO]: Loaded 7 advancements") {
		t.Error("an unrelated line changed the state")
	}
}

func TestPublicServer(t *testing.T) {
	for addr, want := range map[string]bool{
		"mc.hypixel.net":         true,
		"play.example.org:25566": true,
		"192.168.1.20":           false,
		"203.0.113.7:25565":      false,
		"[2001:db8::1]:25565":    false,
		"localhost":              false,
		"myserver":               false,
		"box.local":              false,
	} {
		if publicServer(addr) != want {
			t.Errorf("%s: %v", addr, !want)
		}
	}
}

func TestGameActivity(t *testing.T) {
	in := &instance.Instance{Name: "Pack", MCVersion: "1.20.1", Loader: "fabric", LoaderVersion: "0.15.0"}
	text := func(c *i18n.LocalizeConfig) string {
		s := c.MessageID
		for k, v := range c.TemplateData.(map[string]any) {
			s += " " + k + "=" + v.(string)
		}
		return s
	}
	p := &gamePresence{in: in, details: "Playing Pack", start: time.Unix(100, 0),
		text: func(c *i18n.LocalizeConfig) string {
			if c.TemplateData == nil {
				c.TemplateData = map[string]any{}
			}
			return text(c)
		}}
	dc := config.DiscordConfig{ClientID: "1", LargeImage: "logo"}

	a := p.activity(dc, false)
	if a.Details != "Playing Pack" || a.State != "presence.loading" || a.LargeImage != "logo" || a.LargeText == "" || a.SmallImage != "" {
		t.Errorf("loading: %+v", a)
	}
	p.state = gameState{phase: phaseMulti, name: "mc.example.net"}
	if a := p.activity(dc, false); a.State != "presence.server Server=mc.example.net" {
		t.Errorf("server: %q", a.State)
	}
	if a := p.activity(dc, true); a.State != "presence.multiplayer" {
		t.Errorf("names hidden: %q", a.State)
	}
	p.state = gameState{phase: phaseMulti, name: "10.0.0.5"}
	if a := p.activity(dc, false); a.State != "presence.multiplayer" {
		t.Errorf("IP address shown: %q", a.State)
	}

	// a modpack: its picture, the launcher's in the corner, and a link
	p.pack = &platform.Details{IconURL: "https://cdn.example/icon.png", WebURL: "https://modrinth.com/modpack/pack"}
	a = p.activity(dc, false)
	if a.LargeImage != "https://cdn.example/icon.png" || a.SmallImage != "logo" || a.Buttons[0].URL != "https://modrinth.com/modpack/pack" || a.Buttons[0].Label != "presence.viewPack" {
		t.Errorf("modpack: %+v", a)
	}

	// without a translator (old callers) the version shows, as before
	p.text = nil
	if a := p.activity(dc, false); a.State != "Minecraft 1.20.1 · "+in.LoaderLabel() || a.Buttons[0].Label != "" {
		t.Errorf("no text: %+v", a)
	}
}
