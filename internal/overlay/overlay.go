// Package overlay is PI Launcher's in-game overlay: a see-through window kept
// over the Minecraft window. Shift+F1 opens a panel with the play time, what
// the player is doing, the game's memory and buttons (screenshots, game
// folder, game log, stop); short notices (a download finished) pop up in the
// corner while playing. It is a separate window, so it works with every
// Minecraft version and loader without touching the game. Windows only; on
// other systems Track and Notify do nothing.
package overlay

import (
	"fmt"
	"sync"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// Game is a running game the overlay can attach to.
type Game interface {
	PID() int
	Name() string       // the instance
	Started() time.Time //
	Status() string     // what the player is doing, e.g. "Singleplayer: My World" ("" if unknown)
	MaxMemoryMB() int   // -Xmx
	Folder() string     // the game directory (saves, screenshots…)
	LogPath() string
	Stop()
	Done() <-chan struct{}
}

// Text translates the overlay's texts.
type Text func(*i18n.LocalizeConfig) string

type tracked struct {
	g    Game
	text Text
}

var (
	mu      sync.Mutex
	games   []tracked
	notices []notice
	started bool
)

type notice struct {
	msg   string
	isErr bool
	at    time.Time
}

// Track shows the overlay over g's window until the game exits.
func Track(g Game, text Text) {
	if text == nil {
		return
	}
	mu.Lock()
	games = append(games, tracked{g, text})
	start := !started
	started = true
	mu.Unlock()
	go func() {
		<-g.Done()
		mu.Lock()
		for i, t := range games {
			if t.g == g {
				games = append(games[:i], games[i+1:]...)
				break
			}
		}
		mu.Unlock()
	}()
	if start {
		go run()
	}
}

// Notify shows msg in the corner of the game window for a few seconds, if a
// game is in front (otherwise the launcher shows it as usual).
func Notify(msg string, isErr bool) {
	if !gameInFront() {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	notices = append(notices, notice{msg, isErr, time.Now()})
	if len(notices) > 5 {
		notices = notices[len(notices)-5:]
	}
}

func snapshot() []tracked {
	mu.Lock()
	defer mu.Unlock()
	return append([]tracked(nil), games...)
}

// nextNotice takes the oldest notice that is still recent.
func nextNotice() (notice, bool) {
	mu.Lock()
	defer mu.Unlock()
	for len(notices) > 0 {
		n := notices[0]
		notices = notices[1:]
		if time.Since(n.at) < 10*time.Second {
			return n, true
		}
	}
	return notice{}, false
}

// formatPlayed is a duration as h:mm:ss (or m:ss under an hour).
func formatPlayed(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
