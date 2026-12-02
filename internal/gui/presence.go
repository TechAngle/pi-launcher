package gui

import (
	"time"

	"pi/internal/config"
	"pi/internal/discord"
	"pi/internal/launcher"
)

// tabPresence holds the translation keys of the second line of the Discord
// status while in the launcher.
var tabPresence = [tabCount]string{
	tabInstances:  "presence.instances",
	tabCreate:     "presence.create",
	tabModrinth:   "presence.modrinth",
	tabCurseForge: "presence.curseforge",
	tabMods:       "presence.mods",
	tabJava:       "presence.java",
	tabLogs:       "presence.logs",
	tabSettings:   "presence.settings",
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
			dc := config.Discord()
			a.mu.Lock()
			act := discord.Activity{
				Details:    T("presence.inLauncher"),
				State:      T(tabPresence[a.tab]),
				Start:      opened,
				LargeImage: dc.LargeImage,
				LargeText:  launcher.Name + " " + launcher.Version,
			}
			a.mu.Unlock()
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
