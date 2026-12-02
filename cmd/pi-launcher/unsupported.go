//go:build !windows

package main

// PI Launcher is Windows-only for now. The non-Windows code paths
// (*_other.go, *_unix.go) are kept so support can come back later; delete
// this file to build for other systems again.
var _ int = "PI Launcher currently builds for Windows only"
