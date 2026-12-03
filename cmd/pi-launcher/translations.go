package main

import (
	"embed"
	"io/fs"
	"log/slog"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// The interface texts, one go-i18n message file per language. A new
// language is a new file here; English is the fallback for anything missing.
//
//go:embed locales/*.yaml
var localeFiles embed.FS

// translations loads all locale files into a go-i18n bundle.
func translations() *i18n.Bundle {
	b := i18n.NewBundle(language.English)
	b.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)
	names, _ := fs.Glob(localeFiles, "locales/*.yaml")
	for _, name := range names {
		if _, err := b.LoadMessageFileFS(localeFiles, name); err != nil {
			slog.Error("i18n: can't load translation", "file", name, "err", err)
		}
	}
	return b
}
