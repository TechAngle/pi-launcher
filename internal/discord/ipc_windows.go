//go:build windows

package discord

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// openIPC opens the first available Discord named pipe (\\.\pipe\discord-ipc-0..9).
func openIPC() (io.ReadWriteCloser, error) {
	for i := 0; i < 10; i++ {
		f, err := os.OpenFile(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i), os.O_RDWR, 0)
		if err == nil {
			return f, nil
		}
	}
	return nil, errors.New("Discord is not running")
}
