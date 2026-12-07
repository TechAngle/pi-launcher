package launcher

import (
	"context"
	"sync"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/config"
	"pi/internal/discord"
	"pi/internal/instance"
	"pi/internal/platform"
)

// gamePresence keeps a running game's Discord status up to date: what the
// player is doing (loading, menu, world, server), plus the modpack's picture
// and a link to its page. Updates are sent from one goroutine, so a slow
// Discord client never holds up the game's output.
type gamePresence struct {
	key     string
	in      *instance.Instance
	details string
	start   time.Time
	text    func(*i18n.LocalizeConfig) string

	mu    sync.Mutex
	state gameState
	pack  *platform.Details // nil until fetched (or not a modpack)
	dirty chan struct{}
	done  chan struct{}
}

// presenceStart shows the game on the user's Discord profile (if enabled).
func presenceStart(in *instance.Instance, s *Session, opts LaunchOptions) {
	details := opts.Presence
	if details == "" {
		details = in.Name
	}
	p := &gamePresence{key: presenceKey(s), in: in, details: details, start: s.Started, text: opts.Text,
		dirty: make(chan struct{}, 1), done: make(chan struct{})}
	s.presence = p
	go p.run()
	p.changed()
	if in.PackProjectID != "" && (in.Source == instance.SourceModrinth || in.Source == instance.SourceCurseForge) {
		go func() {
			if d := packDetails(in); d != nil {
				p.mu.Lock()
				p.pack = d
				p.mu.Unlock()
				p.changed()
			}
		}()
	}
}

func presenceKey(s *Session) string { return s.LogPath }

// line follows the game's output.
func (p *gamePresence) line(l string) {
	p.mu.Lock()
	ch := p.state.feed(l)
	p.mu.Unlock()
	if ch {
		p.changed()
	}
}

func (p *gamePresence) changed() {
	select {
	case p.dirty <- struct{}{}:
	default: // an update is pending already; it will read the newest state
	}
}

func (p *gamePresence) run() {
	for {
		select {
		case <-p.done:
			// always drop the entry (presence may have been disabled
			// meanwhile); with nothing left the manager just disconnects
			discord.Default.Remove(config.Discord().ClientID, p.key)
			return
		case <-p.dirty:
			if !config.Get().DiscordEnabled {
				continue
			}
			dc := config.Discord()
			discord.Default.Set(dc.ClientID, p.key, p.activity(dc, config.Get().DiscordHideNames))
		}
	}
}

func (p *gamePresence) stop() { close(p.done) }

// activity builds the status: "Playing <instance>" over what the player is
// doing, the time played, and Minecraft's version on the picture's tooltip.
func (p *gamePresence) activity(dc config.DiscordConfig, hideNames bool) discord.Activity {
	p.mu.Lock()
	st, pack := p.state, p.pack
	p.mu.Unlock()
	version := "Minecraft " + p.in.MCVersion
	if l := p.in.LoaderLabel(); l != "Vanilla" {
		version += " · " + l
	}
	act := discord.Activity{
		Details:    p.details,
		State:      version,
		Start:      p.start,
		LargeImage: dc.LargeImage,
		LargeText:  Name + " " + Version,
	}
	if p.text != nil {
		act.State = p.phaseText(st, hideNames, false)
		act.LargeText = version
	}
	if pack != nil && pack.IconURL != "" {
		// the modpack's own picture, with the launcher's in the corner
		act.LargeImage, act.LargeText = pack.IconURL, version
		act.SmallImage, act.SmallText = dc.LargeImage, Name+" "+Version
	}
	if pack != nil && pack.WebURL != "" && p.text != nil {
		act.Buttons[0] = discord.Button{Label: p.text(&i18n.LocalizeConfig{MessageID: "presence.viewPack"}), URL: pack.WebURL}
	}
	return act
}

// localStatus is what the player is doing, for the player's own eyes (the
// overlay): names and addresses are always shown.
func (p *gamePresence) localStatus() string {
	if p.text == nil {
		return ""
	}
	p.mu.Lock()
	st := p.state
	p.mu.Unlock()
	return p.phaseText(st, false, true)
}

// phaseText says what the player is doing. Server addresses that are IP
// addresses are left out unless showIP.
func (p *gamePresence) phaseText(st gameState, hideNames, showIP bool) string {
	t := func(id string, args map[string]any) string {
		return p.text(&i18n.LocalizeConfig{MessageID: id, TemplateData: args})
	}
	switch st.phase {
	case phaseMenu:
		return t("presence.menu", nil)
	case phaseSingle:
		if st.name == "" || hideNames {
			return t("presence.singleplayer", nil)
		}
		return t("presence.world", map[string]any{"World": st.name})
	case phaseMulti:
		if st.name == "" || hideNames || (!showIP && !publicServer(st.name)) {
			return t("presence.multiplayer", nil)
		}
		return t("presence.server", map[string]any{"Server": st.name})
	}
	return t("presence.loading", nil)
}

var (
	packMu    sync.Mutex
	packCache = map[string]*platform.Details{}
)

// packDetails fetches a modpack's icon and page link once per run; nil if
// they can't be had (offline, or CurseForge without an API key).
func packDetails(in *instance.Instance) *platform.Details {
	key := in.Source + "/" + in.PackProjectID
	packMu.Lock()
	d, ok := packCache[key]
	packMu.Unlock()
	if ok {
		return d
	}
	cfKey := config.Get().CurseForgeKey
	if in.Source == instance.SourceCurseForge && cfKey == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	d, err := platform.Get(in.Source, cfKey).Details(ctx, in.PackProjectID)
	if err != nil {
		return nil // try again next launch
	}
	d = &platform.Details{IconURL: d.IconURL, WebURL: d.WebURL} // the description isn't needed
	packMu.Lock()
	packCache[key] = d
	packMu.Unlock()
	return d
}

// LauncherPresence shows the launcher on Discord from the moment it opens:
// status returns the two lines (e.g. "In the launcher" and "Browsing Modrinth
// modpacks"). Running games take priority over it. It checks every 4
// seconds, because Discord rate-limits updates, and never returns.
func LauncherPresence(status func() (details, state string)) {
	opened := time.Now()
	var last discord.Activity
	lastID, wasOn := "", false
	lastRetry := time.Now()
	for {
		if !config.Get().DiscordEnabled {
			if wasOn {
				discord.Default.Clear()
				wasOn, last, lastID = false, discord.Activity{}, ""
			}
		} else {
			dc := config.Discord()
			details, state := status()
			act := discord.Activity{
				Details:    details,
				State:      state,
				Start:      opened,
				LargeImage: dc.LargeImage,
				LargeText:  Name + " " + Version,
			}
			if !wasOn || act != last || dc.ClientID != lastID {
				discord.Default.SetIdle(dc.ClientID, &act)
				wasOn, last, lastID = true, act, dc.ClientID
			} else if time.Since(lastRetry) > 15*time.Second {
				// Discord may have been started (or restarted) after the launcher
				discord.Default.Retry(dc.ClientID)
				lastRetry = time.Now()
			}
		}
		time.Sleep(4 * time.Second)
	}
}
