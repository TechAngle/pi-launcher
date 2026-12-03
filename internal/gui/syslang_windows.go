package gui

import "golang.org/x/sys/windows"

// SystemLanguages returns the user's Windows display languages (e.g.
// "uk-UA"), most preferred first.
func SystemLanguages() []string {
	out, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return out
}
