package gui

import (
	"sort"
	"sync/atomic"

	"github.com/aarzilli/nucular"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/netx"
)

// The interface texts come from the go-i18n bundle that main loads from
// cmd/pi-launcher/locales. Messages are templates: {{.Name}} is filled in
// from Args, and the "Count" value also picks the plural form.
var (
	bundle    *i18n.Bundle
	localizer atomic.Pointer[i18n.Localizer]
)

// Args are the named values of a message's {{.Name}} fields.
type Args = map[string]any

// setLanguage switches the interface language. An empty code follows the
// system languages; anything missing falls back to English.
func setLanguage(code string) {
	if bundle == nil {
		return
	}
	netx.SetBlockedText(func() string { return T("net.blocked") })
	localizer.Store(i18n.NewLocalizer(bundle, append([]string{code}, SystemLanguages()...)...))
	m := &nucular.EditMenu
	m.Cut, m.Copy, m.Paste, m.Find = T("field.cut"), T("field.copy"), T("field.paste"), T("field.find")
}

// T returns the message id in the current language, filled in with args.
func T(id string, args ...Args) string {
	cfg := &i18n.LocalizeConfig{MessageID: id}
	if len(args) > 0 {
		cfg.TemplateData = args[0]
		if n, ok := args[0]["Count"]; ok {
			cfg.PluralCount = n
		}
	}
	return localize(cfg)
}

// localize renders a message; one that is missing everywhere shows its id.
func localize(cfg *i18n.LocalizeConfig) string {
	loc := localizer.Load()
	if loc == nil {
		return cfg.MessageID
	}
	s, _ := loc.Localize(cfg) // a message missing here comes back in English
	if s == "" {
		return cfg.MessageID
	}
	return s
}

// HasT reports whether message id exists.
func HasT(id string) bool { return localize(&i18n.LocalizeConfig{MessageID: id}) != id }

// stages turns a progress callback of the GUI into one for the core
// packages, which report their stages as untranslated messages.
func stages(rep func(string, int, int)) func(*i18n.LocalizeConfig, int, int) {
	return func(stage *i18n.LocalizeConfig, done, total int) { rep(localize(stage), done, total) }
}

type language struct {
	code string // "en", "uk", …
	name string // the language's own name, e.g. "Українська"
}

// languages lists the translations in the bundle, English first.
func languages() []language {
	var out []language
	for _, tag := range bundle.LanguageTags() {
		out = append(out, language{tag.String(), languageName(tag.String())})
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].code == "en") != (out[j].code == "en") {
			return out[i].code == "en"
		}
		return out[i].code < out[j].code
	})
	return out
}

// languageName is the own name of the best translation for langs.
func languageName(langs ...string) string {
	s, err := i18n.NewLocalizer(bundle, langs...).Localize(&i18n.LocalizeConfig{MessageID: "language.name"})
	if err != nil || s == "" {
		return langs[0]
	}
	return s
}

// languageSettings is the "Language" row of the Appearance section.
func (a *App) languageSettings(w *nucular.Window) (changed bool) {
	cfg := &a.settings
	langs := languages()
	names := []string{T("lang.auto", Args{"Language": languageName(append(SystemLanguages(), "en")...)})}
	sel := 0
	for i, l := range langs {
		names = append(names, l.name)
		if l.code == cfg.Language {
			sel = i + 1
		}
	}
	w.Row(28).Static(130, 300)
	w.LabelColored(T("lang.label"), "LC", a.pal.Dim)
	if n := comboList(w, a, names, sel); n != sel {
		cfg.Language = ""
		if n > 0 {
			cfg.Language = langs[n-1].code
		}
		setLanguage(cfg.Language)
		changed = true
	}
	return changed
}
