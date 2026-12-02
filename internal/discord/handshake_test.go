//go:build integration

package discord

import (
	"testing"

	"pi/internal/config"
)

// The built-in application ID must be accepted by Discord. Only the handshake
// is done: no activity is set, so nothing shows on the profile.
func TestHandshakeDefaultApp(t *testing.T) {
	c, err := dial(config.DefaultDiscordClientID)
	if err != nil {
		t.Fatal(err)
	}
	c.conn.Close()
}
