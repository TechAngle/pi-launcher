//go:build !windows

package overlay

// run does nothing: the overlay needs Windows' layered windows.
func run() {}

func gameInFront() bool { return false }
