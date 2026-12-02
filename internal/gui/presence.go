package gui

import (
	"time"

	"pi/internal/config"
	"pi/internal/discord"
	"pi/internal/launcher"
)

// tabPresence is the second line of the Discord status while in the launcher.
var tabPresence = [tabCount]string{
	tabInstances:  "Choosing an instance",
	tabCreate:     "Creating a new instance",
	tabModrinth:   "Browsing Modrinth modpacks",
	tabCurseForge: "Browsing CurseForge modpacks",
	tabMods:       "Managing mods",
	tabJava:       "Setting up Java",
	tabLogs:       "Reading logs",
	tabSettings:   "In settings",
}

// presenceLoop shows "In the launcher" on Discord from the moment the window
// opens. Running games (set by the launcher package) take priority over it.
// Updates are sent at most every 4 seconds because Discord rate-limits them.
func (a *App) presenceLoop() {
	opened := time.Now()
	var last discord.Activity
	lastID, wasOn := "", false
	lastRetry := time.Now()
	for {
		cfg := config.Get()
		if !cfg.DiscordEnabled {
			if wasOn {
				discord.Default.Clear()
				wasOn, last, lastID = false, discord.Activity{}, ""
			}
		} else {
			a.mu.Lock()
			act := discord.Activity{
				Details:    "In the launcher",
				State:      tabPresence[a.tab],
				Start:      opened,
				LargeImage: cfg.DiscordImage,
				LargeText:  launcher.Name + " " + launcher.Version,
			}
			a.mu.Unlock()
			if !wasOn || act != last || cfg.DiscordClientID != lastID {
				discord.Default.SetIdle(cfg.DiscordClientID, &act)
				wasOn, last, lastID = true, act, cfg.DiscordClientID
			} else if time.Since(lastRetry) > 15*time.Second {
				// Discord may have been started (or restarted) after the launcher
				discord.Default.Retry(cfg.DiscordClientID)
				lastRetry = time.Now()
			}
		}
		time.Sleep(4 * time.Second)
	}
}
