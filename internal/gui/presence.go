package gui

import "pi/internal/launcher"

// tabPresence holds the translation keys of the second line of the Discord
// status while in the launcher.
var tabPresence = [tabCount]string{
	tabInstances:  "presence.instances",
	tabCreate:     "presence.create",
	tabModrinth:   "presence.modrinth",
	tabCurseForge: "presence.curseforge",
	tabMods:       "presence.mods",
	tabSkins:      "presence.skins",
	tabJava:       "presence.java",
	tabLogs:       "presence.logs",
	tabSettings:   "presence.settings",
}

// presenceLoop keeps the launcher's Discord status current.
func (a *App) presenceLoop() {
	launcher.LauncherPresence(func() (string, string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		return T("presence.inLauncher"), a.presenceState()
	})
}

// presenceState is the second line of the launcher's status: the running
// download (in steps of 10% so Discord's rate limit isn't hit), the modpack
// being looked at, or else the tab. Called with mu held.
func (a *App) presenceState() string {
	for _, t := range a.tasks {
		if t.finished.IsZero() {
			if t.total > 1 {
				return T("presence.task", Args{"Task": t.title, "Percent": t.done * 10 / t.total * 10})
			}
			return t.title
		}
	}
	if a.tab == tabModrinth || a.tab == tabCurseForge {
		b := a.browse[0]
		if a.tab == tabCurseForge {
			b = a.browse[1]
		}
		if b.selected >= 0 && b.selected < len(b.results) {
			return T("presence.viewing", Args{"Project": b.results[b.selected].Title})
		}
	}
	return T(tabPresence[a.tab])
}
