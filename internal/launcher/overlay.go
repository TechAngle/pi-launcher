package launcher

import (
	"time"

	"pi/internal/overlay"
)

// overlayGame lets the in-game overlay show a running game.
type overlayGame struct {
	s      *Session
	maxMem int
}

var _ overlay.Game = overlayGame{}

func (g overlayGame) PID() int {
	if g.s.cmd.Process == nil {
		return 0
	}
	return g.s.cmd.Process.Pid
}
func (g overlayGame) Name() string          { return g.s.Instance.Name }
func (g overlayGame) Started() time.Time    { return g.s.Started }
func (g overlayGame) Status() string        { return g.s.presence.localStatus() }
func (g overlayGame) MaxMemoryMB() int      { return g.maxMem }
func (g overlayGame) Folder() string        { return g.s.Instance.GameDir() }
func (g overlayGame) LogPath() string       { return g.s.LogPath }
func (g overlayGame) Stop()                 { g.s.Kill() }
func (g overlayGame) Done() <-chan struct{} { return g.s.done }
