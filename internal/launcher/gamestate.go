package launcher

import (
	"net"
	"regexp"
	"strings"
)

// gamePhase is what the player is doing, as far as the game log tells.
type gamePhase int

const (
	phaseLoading gamePhase = iota // from the start until the title screen
	phaseMenu                     // title screen and other menus
	phaseSingle                   // in a singleplayer world
	phaseMulti                    // on a server
)

// gameState follows the game's log output. The lines it looks for are
// written by Minecraft itself (1.7 to today) with or without a mod loader;
// chat messages are ignored, so nobody can fake them by typing.
type gameState struct {
	phase gamePhase
	name  string // world or server
}

var (
	reWorld   = regexp.MustCompile(`Preparing level "(.+)"`)
	reConnect = regexp.MustCompile(`Connecting to ([^\s,]+), ?(\d+)\s*$`)
)

// feed reads one line of output and reports whether the state changed.
func (g *gameState) feed(line string) bool {
	if strings.Contains(line, "[CHAT]") || strings.HasPrefix(line, "[PI]") {
		return false
	}
	old := *g
	switch {
	case strings.Contains(line, "Sound engine started"):
		// the last step of loading; it happens once, with the title screen
		if g.phase == phaseLoading {
			g.phase = phaseMenu
		}
	case strings.Contains(line, "Starting integrated minecraft server"):
		g.phase, g.name = phaseSingle, ""
	case strings.Contains(line, "Preparing level"):
		if m := reWorld.FindStringSubmatch(line); m != nil {
			g.phase, g.name = phaseSingle, m[1]
		}
	case strings.Contains(line, "Connecting to "):
		if m := reConnect.FindStringSubmatch(line); m != nil {
			host := m[1]
			if m[2] != "25565" {
				host += ":" + m[2]
			}
			g.phase, g.name = phaseMulti, host
		}
	case g.phase == phaseSingle && strings.Contains(line, "Stopping server"),
		g.phase == phaseMulti && strings.Contains(line, "Client disconnected"):
		// back to the menu (leaving a server without being kicked isn't
		// logged by the game, so that shows until the next world or server)
		g.phase, g.name = phaseMenu, ""
	}
	return *g != old
}

// publicServer reports whether a server address may be shown to others:
// host names are, but raw IP addresses and LAN or local servers are not.
func publicServer(addr string) bool {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if net.ParseIP(host) != nil {
		return false
	}
	h := strings.ToLower(host)
	return strings.Contains(h, ".") && h != "localhost" && !strings.HasSuffix(h, ".local") && !strings.HasSuffix(h, ".lan") && !strings.HasSuffix(h, ".localhost")
}
