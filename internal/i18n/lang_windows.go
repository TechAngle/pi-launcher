package i18n

import "golang.org/x/sys/windows"

// systemLanguages returns the user's Windows display languages (e.g. "uk-UA"),
// then LANG-style variables.
func systemLanguages() []string {
	out, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return append(out, envLanguages()...)
}
