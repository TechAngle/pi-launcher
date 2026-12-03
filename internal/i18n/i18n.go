// Package i18n holds the interface translations, using go-i18n
// (github.com/nicksnyder/go-i18n). Each language is a YAML message file in
// locales/ (embedded into the binary); nested keys are joined with dots, so
//
//	tab:
//	  settings: "Settings"
//
// is the message tab.settings. Values are templates: {{.Name}} is filled in
// from the Args passed to T. A message counted by the "Count" argument has
// one entry per plural form of its language (one, few, many, other…).
//
// A message missing from the current language falls back to English, and a
// message missing from English is shown as its key (and makes the tests fail).
package i18n

import (
	"embed"
	"errors"
	"log/slog"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

//go:embed locales/*.yaml
var files embed.FS

// Default is the fallback language.
const Default = "en"

// Args are the named values of a message's {{.Name}} fields. The value under
// "Count" also selects the plural form.
type Args = map[string]any

// Language is one available translation.
type Language struct {
	Code string // "en", "uk", …
	Name string // the language's own name, e.g. "Українська"
}

var (
	loadOnce sync.Once
	bundle   *goi18n.Bundle
	langs    []Language
	english  *goi18n.Localizer
	current  atomic.Pointer[state]
)

type state struct {
	code string
	loc  *goi18n.Localizer
}

func load() {
	loadOnce.Do(func() {
		bundle = goi18n.NewBundle(language.English)
		bundle.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)
		ents, _ := files.ReadDir("locales")
		for _, e := range ents {
			if _, err := bundle.LoadMessageFileFS(files, path.Join("locales", e.Name())); err != nil {
				// caught by the tests; never stop the launcher over a translation
				slog.Error("bad translation file", "file", e.Name(), "err", err)
			}
		}
		english = goi18n.NewLocalizer(bundle, Default)
		for _, tag := range bundle.LanguageTags() {
			code := tag.String()
			name, err := goi18n.NewLocalizer(bundle, code).Localize(&goi18n.LocalizeConfig{MessageID: "language.name"})
			if err != nil || name == "" {
				name = code
			}
			langs = append(langs, Language{code, name})
		}
		sort.Slice(langs, func(i, j int) bool {
			// English first, then by code
			if (langs[i].Code == Default) != (langs[j].Code == Default) {
				return langs[i].Code == Default
			}
			return langs[i].Code < langs[j].Code
		})
	})
}

// Languages lists the available translations, English first.
func Languages() []Language {
	load()
	return langs
}

// Set selects the language by code ("" or an unknown code picks the system
// language when available, else English). It returns the code in use.
func Set(code string) string {
	load()
	if !available(code) {
		code = Detect()
	}
	current.Store(&state{code, goi18n.NewLocalizer(bundle, code, Default)})
	slog.Info("language", "code", code)
	return code
}

func available(code string) bool {
	for _, l := range langs {
		if l.Code == code {
			return true
		}
	}
	return false
}

// Current is the code of the language in use.
func Current() string {
	if s := current.Load(); s != nil {
		return s.code
	}
	return Default
}

// Detect returns the best available language for the system settings.
func Detect() string {
	load()
	var want []language.Tag
	for _, s := range systemLanguages() {
		s, _, _ = strings.Cut(s, ".") // LANG=uk_UA.UTF-8
		if t, err := language.Parse(strings.ReplaceAll(s, "_", "-")); err == nil {
			want = append(want, t)
		}
	}
	tags := bundle.LanguageTags()
	_, i, conf := language.NewMatcher(tags).Match(want...)
	if conf == language.No {
		return Default
	}
	return tags[i].String()
}

func envLanguages() []string {
	var out []string
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" && v != "C" && v != "POSIX" {
			out = append(out, v)
		}
	}
	return out
}

// T returns the message key in the current language, filled in with args.
func T(key string, args ...Args) string {
	load()
	loc := english
	if s := current.Load(); s != nil {
		loc = s.loc
	}
	cfg := &goi18n.LocalizeConfig{MessageID: key}
	if len(args) > 0 {
		cfg.TemplateData = args[0]
		if n, ok := args[0]["Count"]; ok {
			cfg.PluralCount = n
		}
	}
	msg, err := loc.Localize(cfg)
	if msg == "" && err != nil {
		return key
	}
	return msg
}

// Has reports whether key exists in English (used by tests).
func Has(key string) bool {
	load()
	_, err := english.Localize(&goi18n.LocalizeConfig{MessageID: key})
	var nf *goi18n.MessageNotFoundErr
	return !errors.As(err, &nf)
}
