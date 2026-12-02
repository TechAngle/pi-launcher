//go:build !windows

package discord

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// openIPC connects to the Discord unix socket, also checking Flatpak/Snap locations.
func openIPC() (io.ReadWriteCloser, error) {
	var dirs []string
	for _, env := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		if v := os.Getenv(env); v != "" {
			dirs = append(dirs, v)
		}
	}
	dirs = append(dirs, "/tmp")
	var all []string
	for _, d := range dirs {
		all = append(all, d, filepath.Join(d, "app", "com.discordapp.Discord"), filepath.Join(d, "snap.discord"))
	}
	for _, d := range all {
		for i := 0; i < 10; i++ {
			c, err := net.DialTimeout("unix", filepath.Join(d, fmt.Sprintf("discord-ipc-%d", i)), time.Second)
			if err == nil {
				return c, nil
			}
		}
	}
	return nil, errors.New("Discord is not running")
}
