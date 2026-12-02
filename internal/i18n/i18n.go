// Package i18n holds the interface translations. Each language is a YAML
// file in locales/ (embedded into the binary); nested keys are joined with
// dots, so
//
//	settings:
//	  heading: Settings
//
// is looked up as T("settings.heading"). Values are fmt format strings; use
// %[1]s style verbs when a translation needs the arguments in another order.
//
// A key missing from the current language falls back to English, and a key
// missing from English is shown as is (and makes the tests fail).
package i18n

import (
	"embed"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

//go:embed locales/*.yaml
var files embed.FS

// Default is the fallback language.
const Default = "en"

// Language is one available translation.
type Language struct {
	Code string // "en", "uk", …
	Name string // the language's own name, e.g. "Українська"
}

var (
	loadOnce sync.Once
	tables   map[string]map[string]string
	langs    []Language
	current  atomic.Pointer[string]
)

func load() {
	loadOnce.Do(func() {
		tables = map[string]map[string]string{}
		ents, _ := files.ReadDir("locales")
		for _, e := range ents {
			code := strings.TrimSuffix(e.Name(), ".yaml")
			data, err := files.ReadFile("locales/" + e.Name())
			if err != nil {
				continue
			}
			t, err := parse(data)
			if err != nil {
				// caught by the tests; never stop the launcher over a translation
				slog.Error("bad translation file", "file", e.Name(), "err", err)
				continue
			}
			tables[code] = t
			name := t["language.name"]
			if name == "" {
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

// parse flattens a YAML document into dotted keys.
func parse(data []byte) (map[string]string, error) {
	var root map[string]any
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	out := map[string]string{}
	var walk func(prefix string, v any) error
	walk = func(prefix string, v any) error {
		switch v := v.(type) {
		case map[string]any:
			for k, sub := range v {
				key := k
				if prefix != "" {
					key = prefix + "." + k
				}
				if err := walk(key, sub); err != nil {
					return err
				}
			}
		case string:
			out[prefix] = v
		case nil:
			out[prefix] = ""
		default:
			out[prefix] = fmt.Sprint(v)
		}
		return nil
	}
	return out, walk("", root)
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
	if _, ok := tables[code]; !ok {
		code = Detect()
	}
	current.Store(&code)
	slog.Info("language", "code", code)
	return code
}

// Current is the code of the language in use.
func Current() string {
	if p := current.Load(); p != nil {
		return *p
	}
	return Default
}

// Detect returns the best available language for the system settings.
func Detect() string {
	load()
	for _, tag := range systemLanguages() {
		tag = strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
		base, _, _ := strings.Cut(tag, "-")
		base, _, _ = strings.Cut(base, ".") // LANG=uk_UA.UTF-8
		if _, ok := tables[base]; ok {
			return base
		}
	}
	return Default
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

// T translates key and formats it with args.
func T(key string, args ...any) string {
	load()
	s, ok := tables[Current()][key]
	if !ok {
		if s, ok = tables[Default][key]; !ok {
			s = key
		}
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// Has reports whether key exists in English (used by tests).
func Has(key string) bool {
	load()
	_, ok := tables[Default][key]
	return ok
}
