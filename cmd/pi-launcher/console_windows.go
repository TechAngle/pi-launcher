//go:build windows

package main

import (
	"os"
	"syscall"

	"pi/internal/winicon"
)

// attachConsole connects stdout/stderr to the parent console when the binary
// was built as a GUI application (-H windowsgui) and started from cmd/PowerShell.
func attachConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	attach := kernel32.NewProc("AttachConsole")
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	if r, _, _ := attach.Call(attachParentProcess); r == 0 {
		return // already has a console, or no parent console
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}

// ownConsole gives the terminal interface a console of its own. The GUI build
// has none, so it opens a new console window; sharing the parent's console
// wouldn't work, because the shell keeps reading the same keyboard.
func ownConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	if r, _, _ := kernel32.NewProc("GetConsoleWindow").Call(); r != 0 {
		return // the console build, or started with a console already
	}
	if r, _, _ := kernel32.NewProc("AllocConsole").Call(); r == 0 {
		return
	}
	if h, _, _ := kernel32.NewProc("GetConsoleWindow").Call(); h != 0 {
		winicon.Set(h) // instead of the console host's icon
	}
	if f, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
		os.Stdin = f
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}
