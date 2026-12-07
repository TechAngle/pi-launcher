//go:build !windows

package winicon

// Set does nothing outside Windows.
func Set(hwnd uintptr) bool { return false }

// SetWhenOpen does nothing outside Windows.
func SetWhenOpen(class string) {}
