package gui

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/aarzilli/nucular/font"
	"github.com/golang/freetype/truetype"
)

// Font selection.
//
// A font setting is "" (the built-in default), "builtin:<id>" or a path to a
// .ttf/.ttc file. Every face is built as a fallback chain: the chosen font
// first, then the built-in DejaVu font (Latin, Cyrillic, Greek, many
// symbols), then Windows' Segoe UI Symbol and, if enabled, a CJK font. A
// character the chosen font lacks is taken from the next font that has it
// instead of being drawn as "?" or an empty box.

const (
	builtinLato       = "builtin:lato"
	builtinDejaVu     = "builtin:dejavu-bold"
	builtinDejaVuMono = "builtin:dejavu-mono"
)

type fontChoice struct {
	ID   string // setting value
	Name string // shown in the list
}

var builtinFonts = []fontChoice{
	{builtinLato, "Lato Semibold (built-in)"},
	{builtinDejaVu, "DejaVu Sans Bold (built-in)"},
	{builtinDejaVuMono, "DejaVu Sans Mono (built-in)"},
}

// fontData returns the bytes of a font setting (cached: system fonts are read
// from disk only once per run).
func fontData(id string) ([]byte, error) {
	switch id {
	case "", builtinLato:
		return latoSemibold, nil
	case builtinDejaVu:
		return dejaVuSansBold, nil
	case builtinDejaVuMono:
		return dejaVuSansMono, nil
	}
	fileCacheMu.Lock()
	defer fileCacheMu.Unlock()
	if b, ok := fileCache[id]; ok {
		return b, nil
	}
	b, err := os.ReadFile(id)
	if err != nil {
		return nil, err
	}
	if b, err = firstFontOf(b); err != nil {
		return nil, err
	}
	if _, err := truetype.Parse(b); err != nil {
		return nil, errors.New(filepath.Base(id) + ": unsupported font (only TrueType outlines work)")
	}
	fileCache[id] = b
	return b, nil
}

var (
	fileCacheMu sync.Mutex
	fileCache   = map[string][]byte{}
)

// firstFontOf returns a TrueType font from a .ttf or the first font of a
// .ttc collection. freetype can't read collections, but the table offsets
// inside a .ttc are absolute, so moving the first font's table directory to
// the start of the file yields a valid single font.
func firstFontOf(b []byte) ([]byte, error) {
	if len(b) < 12 || string(b[:4]) != "ttcf" {
		return b, nil
	}
	if binary.BigEndian.Uint32(b[8:]) == 0 || len(b) < 16 {
		return nil, errors.New("empty font collection")
	}
	off := int(binary.BigEndian.Uint32(b[12:]))
	if off+12 > len(b) {
		return nil, errors.New("broken font collection")
	}
	n := int(binary.BigEndian.Uint16(b[off+4:]))
	dirLen := 12 + 16*n
	if off+dirLen > len(b) {
		return nil, errors.New("broken font collection")
	}
	out := append([]byte(nil), b...)
	copy(out, b[off:off+dirLen])
	return out, nil
}

// fallbackFonts are appended after the chosen font.
func fallbackFonts(mono, cjk bool) [][]byte {
	var out [][]byte
	if mono {
		out = append(out, dejaVuSansMono)
	}
	out = append(out, dejaVuSansBold)
	if b := systemFont("seguisym.ttf"); b != nil { // arrows, stars, dingbats…
		out = append(out, b)
	}
	if cjk {
		for _, name := range []string{"msyh.ttc", "YuGothM.ttc", "msgothic.ttc", "malgun.ttf", "simsun.ttc"} {
			if b := systemFont(name); b != nil {
				out = append(out, b)
				break
			}
		}
	}
	return out
}

// systemFont loads a font from the Windows fonts folder (nil if missing).
func systemFont(name string) []byte {
	dir := os.Getenv("WINDIR")
	if dir == "" {
		return nil
	}
	b, err := fontData(filepath.Join(dir, "Fonts", name))
	if err != nil {
		return nil
	}
	return b
}

// newChainFace builds a face for the chosen font plus fallbacks. If the
// chosen font can't be loaded, def is used and the error is returned too.
func newChainFace(id, def string, size int, mono, cjk bool) (font.Face, error) {
	main, err := fontData(id)
	if err != nil {
		main, _ = fontData(def)
	}
	chain := append([][]byte{main}, fallbackFonts(mono, cjk)...)
	f, ferr := font.NewFallbackFace(size, chain...)
	if ferr != nil {
		f, _ = font.NewFallbackFace(size, latoSemibold, dejaVuSansBold)
		if err == nil {
			err = ferr
		}
	}
	return f, err
}

// ---- installed fonts ----

var (
	sysFontsOnce sync.Once
	sysFonts     []fontChoice
)

// installedFonts lists the TrueType fonts installed on the system (system
// wide and per user). The first call parses every file, so run it off the UI
// thread; the result is cached.
func installedFonts() []fontChoice {
	sysFontsOnce.Do(func() {
		var dirs []string
		if w := os.Getenv("WINDIR"); w != "" {
			dirs = append(dirs, filepath.Join(w, "Fonts"))
		}
		if l := os.Getenv("LOCALAPPDATA"); l != "" {
			dirs = append(dirs, filepath.Join(l, "Microsoft", "Windows", "Fonts"))
		}
		if h, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, filepath.Join(h, ".fonts"), filepath.Join(h, ".local", "share", "fonts"), filepath.Join(h, "Library", "Fonts"))
		}
		dirs = append(dirs, "/usr/share/fonts", "/Library/Fonts")
		seen := map[string]bool{}
		for _, d := range dirs {
			filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
				if err != nil || e.IsDir() {
					return nil
				}
				ext := strings.ToLower(filepath.Ext(p))
				if ext != ".ttf" && ext != ".ttc" {
					return nil
				}
				name := fontName(p)
				if name == "" || seen[name] {
					return nil
				}
				seen[name] = true
				sysFonts = append(sysFonts, fontChoice{ID: p, Name: name})
				return nil
			})
		}
		sort.Slice(sysFonts, func(i, j int) bool { return strings.ToLower(sysFonts[i].Name) < strings.ToLower(sysFonts[j].Name) })
	})
	return sysFonts
}

// fontName reads the full name of a font file ("" if unusable).
func fontName(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if b, err = firstFontOf(b); err != nil {
		return ""
	}
	f, err := truetype.Parse(b)
	if err != nil {
		return ""
	}
	name := f.Name(truetype.NameIDFontFullName)
	if name == "" {
		name = f.Name(truetype.NameIDFontFamily)
	}
	return strings.TrimSpace(name)
}

// fontLabel is the display name of a font setting.
func fontLabel(id, def string) string {
	if id == "" {
		id = def
	}
	for _, c := range builtinFonts {
		if c.ID == id {
			return c.Name
		}
	}
	for _, c := range sysFonts {
		if c.ID == id {
			return c.Name
		}
	}
	return filepath.Base(id)
}
