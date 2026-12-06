// Package discord implements Discord Rich Presence over the local IPC socket
// of the desktop client (no third-party libraries).
//
// Protocol: frames of [opcode uint32 LE][length uint32 LE][JSON payload].
// Opcode 0 is the handshake {"v":1,"client_id":...}, opcode 1 a command such
// as SET_ACTIVITY, opcode 2 close.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sort"
	"sync"
	"time"
)

const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
)

// Activity is what is shown on the user's profile.
type Activity struct {
	Details    string // first line, e.g. "Playing My Pack"
	State      string // second line, e.g. "Minecraft 1.20.1 · Fabric"
	Start      time.Time
	LargeImage string // asset key uploaded to the Discord application, or an https URL
	LargeText  string
	SmallImage string // the round badge on the big picture's corner
	SmallText  string
	// Buttons are links under the status (Discord shows at most two, and
	// only to others, not on your own profile).
	Buttons [2]Button
}

// Button is a link button; an empty one is left out.
type Button struct {
	Label string // up to 32 characters
	URL   string
}

func (a *Activity) payload() map[string]any {
	act := map[string]any{}
	if a.Details != "" {
		act["details"] = clip(a.Details, 128)
	}
	if a.State != "" {
		act["state"] = clip(a.State, 128)
	}
	if !a.Start.IsZero() {
		act["timestamps"] = map[string]any{"start": a.Start.Unix()}
	}
	if a.LargeImage != "" {
		assets := map[string]any{"large_image": a.LargeImage}
		if a.LargeText != "" {
			assets["large_text"] = clip(a.LargeText, 128)
		}
		if a.SmallImage != "" {
			assets["small_image"] = a.SmallImage
			if a.SmallText != "" {
				assets["small_text"] = clip(a.SmallText, 128)
			}
		}
		act["assets"] = assets
	}
	var buttons []map[string]string
	for _, b := range a.Buttons {
		if b.Label != "" && b.URL != "" {
			buttons = append(buttons, map[string]string{"label": clip(b.Label, 32), "url": b.URL})
		}
	}
	if buttons != nil {
		act["buttons"] = buttons
	}
	return act
}

// clip shortens s to at most n characters (Discord rejects longer texts).
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// client is a single IPC connection.
type client struct {
	conn     io.ReadWriteCloser
	clientID string
	nonce    int
}

func (c *client) send(op uint32, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	buf := make([]byte, 8+len(data))
	binary.LittleEndian.PutUint32(buf[0:], op)
	binary.LittleEndian.PutUint32(buf[4:], uint32(len(data)))
	copy(buf[8:], data)
	_, err = c.conn.Write(buf)
	return err
}

func (c *client) recv() (uint32, map[string]any, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(c.conn, hdr[:]); err != nil {
		return 0, nil, err
	}
	op := binary.LittleEndian.Uint32(hdr[0:])
	n := binary.LittleEndian.Uint32(hdr[4:])
	if n > 1<<20 {
		return 0, nil, errors.New("discord: frame too large")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		return 0, nil, err
	}
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	return op, m, nil
}

// openIPCFn is replaceable in tests.
var openIPCFn = openIPC

func dial(clientID string) (*client, error) {
	conn, err := openIPCFn()
	if err != nil {
		return nil, err
	}
	c := &client{conn: conn, clientID: clientID}
	if err := c.send(opHandshake, map[string]any{"v": 1, "client_id": clientID}); err != nil {
		conn.Close()
		return nil, err
	}
	op, m, err := c.recv()
	if err != nil {
		conn.Close()
		return nil, err
	}
	if op == opClose || (m != nil && m["evt"] == "ERROR") {
		conn.Close()
		return nil, fmt.Errorf("discord rejected the handshake: %v", m["message"])
	}
	return c, nil
}

func (c *client) setActivity(a *Activity) error {
	c.nonce++
	args := map[string]any{"pid": os.Getpid()}
	if a != nil {
		args["activity"] = a.payload()
	}
	if err := c.send(opFrame, map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": fmt.Sprint(c.nonce)}); err != nil {
		return err
	}
	_, m, err := c.recv()
	if err != nil {
		return err
	}
	if m != nil && m["evt"] == "ERROR" {
		if d, ok := m["data"].(map[string]any); ok {
			return fmt.Errorf("discord: %v", d["message"])
		}
		return errors.New("discord: SET_ACTIVITY failed")
	}
	return nil
}

// Manager shows the activity of the most recently started game. When no game
// runs it falls back to the idle activity (e.g. "In the launcher"), and clears
// the presence when there is neither. Errors (Discord not running, …) are
// remembered in LastError but never block the launcher.
type Manager struct {
	mu      sync.Mutex
	c       *client
	acts    map[string]entry
	seq     int
	lastErr error
	idle    *Activity // lowest priority, shown only when acts is empty
	shown   *Activity // what Discord currently shows (nil = nothing / unknown)
	logged  string    // last connection state written to the launcher log
}

type entry struct {
	act Activity
	seq int
}

// Default is the process-wide manager.
var Default = &Manager{acts: map[string]entry{}}

// Set registers (or replaces) the activity for key and shows it.
func (m *Manager) Set(clientID, key string, a Activity) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	m.acts[key] = entry{a, m.seq}
	m.refresh(clientID)
}

// Remove drops the activity for key, showing the previous one or clearing.
func (m *Manager) Remove(clientID, key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.acts, key)
	m.refresh(clientID)
}

// SetIdle sets (or with nil clears) the fallback activity shown while no game runs.
func (m *Manager) SetIdle(clientID string, a *Activity) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a != nil {
		cp := *a
		a = &cp
	}
	m.idle = a
	m.refresh(clientID)
}

// Clear removes every activity and the idle one and disconnects.
func (m *Manager) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acts = map[string]entry{}
	m.idle = nil
	if m.c != nil {
		m.c.setActivity(nil)
		m.c.conn.Close()
		m.c = nil
	}
	m.shown, m.lastErr = nil, nil
}

// Retry re-sends the current activity if the last attempt failed
// (e.g. Discord was started after the launcher).
func (m *Manager) Retry(clientID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lastErr != nil {
		m.refresh(clientID)
	}
}

// LastError returns the last connection/update error (nil when fine).
func (m *Manager) LastError() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErr
}

func (m *Manager) refresh(clientID string) {
	if clientID == "" {
		m.lastErr = errors.New("no Discord application ID set")
		return
	}
	var cur Activity
	switch {
	case len(m.acts) > 0:
		var list []entry
		for _, e := range m.acts {
			list = append(list, e)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].seq > list[j].seq })
		cur = list[0].act
	case m.idle != nil:
		cur = *m.idle
	default:
		if m.c != nil {
			m.c.setActivity(nil)
			m.c.conn.Close()
			m.c = nil
			m.logState("disconnected", nil)
		}
		m.shown, m.lastErr = nil, nil
		return
	}
	// Discord rate-limits SET_ACTIVITY (about 5 per 20s): skip no-op updates
	if m.c != nil && m.c.clientID == clientID && m.shown != nil && *m.shown == cur {
		return
	}

	for attempt := 0; attempt < 2; attempt++ {
		if m.c == nil || m.c.clientID != clientID {
			if m.c != nil {
				m.c.conn.Close()
			}
			c, err := dial(clientID)
			if err != nil {
				m.c, m.shown, m.lastErr = nil, nil, err
				m.logState("unavailable", err)
				return
			}
			m.c = c
			m.logState("connected", nil)
		}
		err := m.c.setActivity(&cur)
		if err == nil {
			m.shown, m.lastErr = &cur, nil
			return
		}
		// connection may have gone stale (Discord restarted): reconnect once
		m.c.conn.Close()
		m.c, m.shown, m.lastErr = nil, nil, err
	}
}

// logState writes connection changes to the launcher log once (Discord being
// closed would otherwise log a failure every retry).
func (m *Manager) logState(state string, err error) {
	key := state
	if err != nil {
		key += ": " + err.Error()
	}
	if key == m.logged {
		return
	}
	m.logged = key
	if err != nil {
		slog.Info("discord rich presence "+state, "err", err)
	} else {
		slog.Info("discord rich presence " + state)
	}
}
