//go:build !windows

package gui

// pickFile has no dialog outside Windows; the path field is used instead.
func pickFile(title, filter string) string { return "" }

const canPickFile = false
