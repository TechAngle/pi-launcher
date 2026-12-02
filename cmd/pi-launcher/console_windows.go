//go:build windows

package main

import (
	"os"
	"syscall"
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
