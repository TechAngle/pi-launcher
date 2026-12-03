//go:build !windows

package gui

import (
	"os"
	"strings"
)

// SystemLanguages returns the languages of LC_ALL, LC_MESSAGES and LANG.
func SystemLanguages() []string {
	var out []string
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v, _, _ := strings.Cut(os.Getenv(k), ".") // uk_UA.UTF-8
		if v != "" && v != "C" && v != "POSIX" {
			out = append(out, strings.ReplaceAll(v, "_", "-"))
		}
	}
	return out
}
