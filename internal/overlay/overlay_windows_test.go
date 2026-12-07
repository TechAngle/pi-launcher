//go:build windows

package overlay

import (
	"os"
	"runtime"
	"testing"
)

func TestMemoryOf(t *testing.T) {
	if m := memoryOf(os.Getpid()); m < 1<<20 {
		t.Errorf("own working set %d bytes", m)
	}
	if m := memoryOf(-5); m != 0 {
		t.Errorf("no such process: %d", m)
	}
}

// The window is created and drawn into, but never shown.
func TestLayeredWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u := &ui{fonts: loadFonts(), hover: -1}
	theUI = u
	defer func() { theUI = nil }()
	if err := u.create(); err != nil {
		t.Fatal(err)
	}
	if err := u.present(u.fonts.toast(1, "test", false), point{-2000, -2000}); err != nil {
		t.Fatal(err)
	}
	img, _ := u.fonts.panel(800, 600, 1, panelView{Hover: -1})
	if err := u.present(img, point{-2000, -2000}); err != nil {
		t.Fatal(err)
	}
	u.tick() // no games: nothing to show
	if u.mode != hidden || u.hotkey {
		t.Errorf("mode %v, hotkey %v", u.mode, u.hotkey)
	}
}
