package discord

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"sync"
	"testing"
)

// fakeDiscord answers the IPC protocol over net.Pipe and records the
// "details" of every SET_ACTIVITY ("" when the activity was cleared).
type fakeDiscord struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeDiscord) open() (io.ReadWriteCloser, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		for {
			var hdr [8]byte
			if _, err := io.ReadFull(server, hdr[:]); err != nil {
				return
			}
			body := make([]byte, binary.LittleEndian.Uint32(hdr[4:]))
			if _, err := io.ReadFull(server, body); err != nil {
				return
			}
			var msg struct {
				Cmd  string `json:"cmd"`
				Args struct {
					Activity *struct {
						Details string `json:"details"`
					} `json:"activity"`
				} `json:"args"`
			}
			json.Unmarshal(body, &msg)
			if msg.Cmd == "SET_ACTIVITY" {
				d := ""
				if msg.Args.Activity != nil {
					d = msg.Args.Activity.Details
				}
				f.mu.Lock()
				f.sent = append(f.sent, d)
				f.mu.Unlock()
			}
			reply, _ := json.Marshal(map[string]any{"evt": "READY"})
			out := make([]byte, 8+len(reply))
			binary.LittleEndian.PutUint32(out[0:], opFrame)
			binary.LittleEndian.PutUint32(out[4:], uint32(len(reply)))
			copy(out[8:], reply)
			if _, err := server.Write(out); err != nil {
				return
			}
		}
	}()
	return client, nil
}

func (f *fakeDiscord) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		return "<none>"
	}
	return f.sent[len(f.sent)-1]
}

func (f *fakeDiscord) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

func TestIdleAndGamePriority(t *testing.T) {
	fake := &fakeDiscord{}
	openIPCFn = fake.open
	defer func() { openIPCFn = openIPC }()

	m := &Manager{acts: map[string]entry{}}
	idle := &Activity{Details: "In the launcher", State: "Choosing an instance"}

	m.SetIdle("id", idle)
	if got := fake.last(); got != "In the launcher" {
		t.Fatalf("launcher open: got %q", got)
	}
	n := fake.count()
	m.SetIdle("id", idle) // unchanged: must not be re-sent (rate limit)
	if fake.count() != n {
		t.Fatal("identical idle activity was sent again")
	}

	m.Set("id", "game", Activity{Details: "Playing Pack"})
	if got := fake.last(); got != "Playing Pack" {
		t.Fatalf("game started: got %q", got)
	}
	// tab change while playing: the game must stay on top
	m.SetIdle("id", &Activity{Details: "In the launcher", State: "Managing mods"})
	if got := fake.last(); got != "Playing Pack" {
		t.Fatalf("idle overrode game: got %q", got)
	}

	m.Remove("id", "game")
	if got := fake.last(); got != "In the launcher" {
		t.Fatalf("game closed: got %q, want launcher status back", got)
	}

	m.Clear()
	if got := fake.last(); got != "" {
		t.Fatalf("disabled: expected cleared activity, got %q", got)
	}
	if err := m.LastError(); err != nil {
		t.Fatal(err)
	}
}
