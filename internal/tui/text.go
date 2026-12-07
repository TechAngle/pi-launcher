package tui

import (
	"sort"
	"sync/atomic"

	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/netx"
)

// The texts come from the same go-i18n bundle as the GUI's (main loads it
// from cmd/pi-launcher/locales); see internal/gui/text.go.
var (
	bundle    *i18n.Bundle
	localizer atomic.Pointer[i18n.Localizer]
	sysLangs  func() []string
)

// Args are the named values of a message's {{.Name}} fields.
type Args = map[string]any

func setLanguage(code string) {
	if bundle == nil {
		return
	}
	netx.SetBlockedText(func() string { return T("net.blocked") })
	localizer.Store(i18n.NewLocalizer(bundle, append([]string{code}, sysLangs()...)...))
}

// T returns message id in the current language, filled in with args; the
// "Count" value also picks the plural form.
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

func localize(cfg *i18n.LocalizeConfig) string {
	loc := localizer.Load()
	if loc == nil {
		return cfg.MessageID
	}
	s, _ := loc.Localize(cfg)
	if s == "" {
		return cfg.MessageID
	}
	return s
}

func hasT(id string) bool { return localize(&i18n.LocalizeConfig{MessageID: id}) != id }

type language struct{ code, name string }

// languages lists the translations, English first.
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

func languageName(langs ...string) string {
	s, err := i18n.NewLocalizer(bundle, langs...).Localize(&i18n.LocalizeConfig{MessageID: "language.name"})
	if err != nil || s == "" {
		return langs[0]
	}
	return s
}
