package gui

import (
	"github.com/aarzilli/nucular"

	"pi/internal/i18n"
)

// Args are the named values of a message's {{.Name}} fields.
type Args = i18n.Args

// T returns an interface text in the current language (see package i18n).
func T(key string, args ...Args) string { return i18n.T(key, args...) }

// HasT reports whether key has a translation.
func HasT(key string) bool { return i18n.Has(key) }

// languageSettings is the "Language" row of the Appearance section.
func (a *App) languageSettings(w *nucular.Window) (changed bool) {
	cfg := &a.settings
	langs := i18n.Languages()
	names := []string{T("lang.auto", Args{"Language": languageName(i18n.Detect())})}
	sel := 0
	for i, l := range langs {
		names = append(names, l.Name)
		if l.Code == cfg.Language {
			sel = i + 1
		}
	}
	w.Row(28).Static(130, 300)
	w.LabelColored(T("lang.label"), "LC", a.pal.Dim)
	if n := comboList(w, a, names, sel); n != sel {
		cfg.Language = ""
		if n > 0 {
			cfg.Language = langs[n-1].Code
		}
		i18n.Set(cfg.Language)
		changed = true
	}
	return changed
}

func languageName(code string) string {
	for _, l := range i18n.Languages() {
		if l.Code == code {
			return l.Name
		}
	}
	return code
}
