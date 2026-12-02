package gui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuiltinChain(t *testing.T) {
	for _, c := range builtinFonts {
		if _, err := newChainFace(c.ID, builtinLato, 13, false, false); err != nil {
			t.Errorf("%s: %v", c.ID, err)
		}
	}
	if _, err := newChainFace(`C:\missing.ttf`, builtinLato, 13, false, false); err == nil {
		t.Error("missing font file should report an error")
	}
}

func TestCollection(t *testing.T) {
	p := filepath.Join(os.Getenv("WINDIR"), "Fonts", "msgothic.ttc")
	if _, err := os.Stat(p); err != nil {
		t.Skip("no msgothic.ttc")
	}
	if _, err := newChainFace(p, builtinLato, 13, false, true); err != nil {
		t.Fatal(err)
	}
	if fontName(p) == "" {
		t.Error("no name read from collection")
	}
}

func TestInstalledFonts(t *testing.T) {
	if len(installedFonts()) == 0 && os.Getenv("WINDIR") != "" {
		t.Error("no installed fonts found")
	}
}
