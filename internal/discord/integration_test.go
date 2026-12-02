//go:build integration

// Needs the Discord desktop client running. Run with:
//
//	go test -tags integration ./internal/discord/
package discord

import (
	"testing"
	"time"
)

// A made-up application ID must be rejected by Discord with a readable error,
// which proves the IPC framing and handshake work end to end.
func TestHandshakeRejectsUnknownApp(t *testing.T) {
	m := &Manager{acts: map[string]entry{}}
	done := make(chan struct{})
	go func() {
		m.Set("1", "test", Activity{Details: "test", Start: time.Now()})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("discord IPC hung")
	}
	err := m.LastError()
	if err == nil {
		t.Fatal("expected Discord to reject client id 1")
	}
	t.Log("Discord answered:", err)
	m.Remove("1", "test")
}
