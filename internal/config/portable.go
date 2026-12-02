package config

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
)

// Where the data folder came from (see Root).
const (
	RootDefault  = "default"  // %APPDATA%\PILauncher
	RootPortable = "portable" // <exe dir>\data, because of portable.txt
	RootEnv      = "env"      // PI_LAUNCHER_HOME
)

// portableMarkerName is the file next to the executable that turns on
// portable mode.
const portableMarkerName = "portable.txt"

const portableMarkerText = "PI Launcher portable mode: while this file exists, all launcher data\r\n" +
	"(settings, instances, logs, cache) is kept in the \"data\" folder next to the launcher.\r\n" +
	"Delete this file (or turn portable mode off in Settings) to use the default folder again.\r\n"

// RootMode tells where the current data folder comes from.
func RootMode() string {
	Root()
	mu.Lock()
	defer mu.Unlock()
	return rootMode
}

func exeDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return filepath.Dir(exe), nil
}

// PortableMarker is the path of portable.txt next to the executable.
func PortableMarker() string {
	dir, err := exeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, portableMarkerName)
}

// PortableDir is the data folder used in portable mode.
func PortableDir() string {
	dir, err := exeDir()
	if err != nil {
		return "data"
	}
	return filepath.Join(dir, "data")
}

// DefaultRoot is the data folder used without portable mode.
func DefaultRoot() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "PILauncher")
}

// PortableEnabled reports whether portable.txt exists right now. It takes
// effect on the next start (the data folder of a running launcher doesn't
// change).
func PortableEnabled() bool {
	m := PortableMarker()
	if m == "" {
		return false
	}
	_, err := os.Stat(m)
	return err == nil
}

// SetPortable creates or removes portable.txt. Existing data is not moved.
func SetPortable(on bool) error {
	err := setPortable(on)
	if err != nil {
		slog.Error("can't change portable mode", "on", on, "marker", PortableMarker(), "err", err)
	} else {
		slog.Info("portable mode changed, applies after restart", "on", on, "marker", PortableMarker())
	}
	return err
}

func setPortable(on bool) error {
	m := PortableMarker()
	if m == "" {
		return errors.New("can't find the launcher executable")
	}
	if !on {
		if err := os.Remove(m); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.WriteFile(m, []byte(portableMarkerText), 0o644); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return errors.New("the launcher folder is read-only (move the launcher to a folder you can write to, e.g. not Program Files)")
		}
		return err
	}
	return nil
}
