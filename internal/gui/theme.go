package gui

import (
	_ "embed"
	"image"
	"image/color"

	"github.com/aarzilli/nucular/font"
	nstyle "github.com/aarzilli/nucular/style"

	"pi/internal/config"
)

// Embedded fonts (see fonts/NOTICE.md for licenses):
//   - Lato Semibold for the UI (Latin + Cyrillic, SIL OFL);
//   - DejaVu Sans Bold as fallback for symbols Lato lacks (♥ ■ ▶ ✕ ★ …);
//   - DejaVu Sans Mono for the log viewer.
//
// nucular's default font (Droid Sans Mono) has none of those symbols.

//go:embed fonts/Lato-Semibold.ttf
var latoSemibold []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var dejaVuSansBold []byte

//go:embed fonts/DejaVuSansMono.ttf
var dejaVuSansMono []byte

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

// mix blends a towards b by t (0..1).
func mix(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + 0.5) }
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func luminance(c color.RGBA) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

// palette holds the colours used for custom-drawn text.
type palette struct {
	Text, Dim, Accent, OK, Warn, Err, Debug, Stack, Launcher, Bg color.RGBA
}

// accentColors: [light-background variant, dark-background variant].
var accentColors = map[string][2]color.RGBA{
	config.AccentPink:   {rgb(232, 62, 140), rgb(255, 105, 180)},
	config.AccentRed:    {rgb(214, 40, 52), rgb(255, 88, 88)},
	config.AccentGray:   {rgb(105, 110, 120), rgb(170, 175, 186)},
	config.AccentLime:   {rgb(96, 172, 16), rgb(168, 238, 60)},
	config.AccentYellow: {rgb(222, 170, 0), rgb(255, 212, 60)},
	config.AccentBlue:   {rgb(38, 108, 228), rgb(92, 160, 255)},
}

// AccentLabel is the display name of an accent.
func AccentLabel(a string) string {
	switch a {
	case config.AccentRed:
		return "Red"
	case config.AccentGray:
		return "Gray"
	case config.AccentLime:
		return "Lime"
	case config.AccentYellow:
		return "Yellow"
	case config.AccentBlue:
		return "Blue"
	}
	return "Pink"
}

func lightTheme(acc color.RGBA) (nstyle.ColorTable, palette) {
	white := rgb(255, 255, 255)
	text := mix(rgb(28, 22, 28), acc, 0.15)
	m := func(t float64) color.RGBA { return mix(white, acc, t) }
	// bright accents (yellow, lime) need a darker shade to be readable on white
	label := mix(acc, rgb(0, 0, 0), 0.2)
	if luminance(acc) > 0.5 {
		label = mix(acc, rgb(0, 0, 0), 0.42)
	}
	tbl := nstyle.ColorTable{
		ColorText:                  text,
		ColorWindow:                m(0.03),
		ColorHeader:                m(0.25),
		ColorHeaderFocused:         m(0.35),
		ColorBorder:                m(0.45),
		ColorButton:                m(0.16),
		ColorButtonHover:           m(0.30),
		ColorButtonActive:          m(0.60),
		ColorToggle:                m(0.12),
		ColorToggleHover:           m(0.25),
		ColorToggleCursor:          acc,
		ColorSelect:                m(0.07),
		ColorSelectActive:          m(0.35),
		ColorSlider:                m(0.15),
		ColorSliderCursor:          acc,
		ColorSliderCursorHover:     mix(acc, rgb(0, 0, 0), 0.1),
		ColorSliderCursorActive:    mix(acc, rgb(0, 0, 0), 0.25),
		ColorProperty:              m(0.12),
		ColorEdit:                  white,
		ColorEditCursor:            label,
		ColorCombo:                 m(0.12),
		ColorChart:                 m(0.12),
		ColorChartColor:            acc,
		ColorChartColorHighlight:   label,
		ColorScrollbar:             m(0.07),
		ColorScrollbarCursor:       m(0.35),
		ColorScrollbarCursorHover:  m(0.55),
		ColorScrollbarCursorActive: acc,
		ColorTabHeader:             m(0.25),
	}
	pal := palette{
		Text: text, Dim: mix(text, white, 0.45), Accent: label,
		OK: rgb(25, 140, 80), Warn: rgb(190, 110, 0), Err: rgb(205, 30, 55), Debug: rgb(115, 115, 155),
		Stack: mix(text, white, 0.35), Launcher: label, Bg: m(0.03),
	}
	return tbl, pal
}

func darkTheme(acc color.RGBA) (nstyle.ColorTable, palette) {
	base := rgb(18, 17, 20)
	text := mix(rgb(240, 238, 242), acc, 0.10)
	m := func(t float64) color.RGBA { return mix(base, acc, t) }
	label := mix(acc, rgb(255, 255, 255), 0.15)
	tbl := nstyle.ColorTable{
		ColorText:                  text,
		ColorWindow:                m(0.04),
		ColorHeader:                m(0.22),
		ColorHeaderFocused:         m(0.32),
		ColorBorder:                m(0.40),
		ColorButton:                m(0.16),
		ColorButtonHover:           m(0.28),
		ColorButtonActive:          m(0.55),
		ColorToggle:                m(0.14),
		ColorToggleHover:           m(0.26),
		ColorToggleCursor:          acc,
		ColorSelect:                m(0.06),
		ColorSelectActive:          m(0.38),
		ColorSlider:                m(0.14),
		ColorSliderCursor:          acc,
		ColorSliderCursorHover:     mix(acc, rgb(255, 255, 255), 0.2),
		ColorSliderCursorActive:    mix(acc, rgb(0, 0, 0), 0.2),
		ColorProperty:              m(0.12),
		ColorEdit:                  m(0.08),
		ColorEditCursor:            acc,
		ColorCombo:                 m(0.12),
		ColorChart:                 m(0.12),
		ColorChartColor:            acc,
		ColorChartColorHighlight:   label,
		ColorScrollbar:             m(0.08),
		ColorScrollbarCursor:       m(0.35),
		ColorScrollbarCursorHover:  m(0.50),
		ColorScrollbarCursorActive: acc,
		ColorTabHeader:             m(0.22),
	}
	pal := palette{
		Text: text, Dim: mix(text, base, 0.45), Accent: label,
		OK: rgb(110, 220, 150), Warn: rgb(255, 196, 90), Err: rgb(255, 95, 110), Debug: rgb(150, 150, 205),
		Stack: mix(text, base, 0.35), Launcher: label, Bg: m(0.04),
	}
	return tbl, pal
}

// fontSet holds the faces used outside the regular widgets.
type fontSet struct {
	UI, Mono, H1, H2 font.Face
}

// makeStyle builds the nucular style, the text palette and the extra fonts
// (monospace for logs, bigger faces for description headings).
func makeStyle(cfg config.Settings) (*nstyle.Style, palette, fontSet, error) {
	accent, dark, scale := cfg.Accent, cfg.Dark, cfg.Scale
	cols, ok := accentColors[accent]
	if !ok {
		cols = accentColors[config.AccentPink]
	}
	var tbl nstyle.ColorTable
	var pal palette
	if dark {
		tbl, pal = darkTheme(cols[1])
	} else {
		tbl, pal = lightTheme(cols[0])
	}
	st := nstyle.FromTable(tbl, scale)
	base := float64(cfg.FontSize)
	if base <= 0 {
		base = 13
	}
	px := func(pt float64) int { return int(pt * scale) }
	var fs fontSet
	var err error
	fs.UI, err = newChainFace(cfg.UIFont, builtinLato, px(base), false, cfg.CJKFallback)
	fs.H1, _ = newChainFace(cfg.UIFont, builtinLato, px(base*19/13), false, cfg.CJKFallback)
	fs.H2, _ = newChainFace(cfg.UIFont, builtinLato, px(base*15.5/13), false, cfg.CJKFallback)
	var monoErr error
	fs.Mono, monoErr = newChainFace(cfg.LogFont, builtinDejaVuMono, px(base*12/13), true, cfg.CJKFallback)
	if err == nil {
		err = monoErr
	}
	st.Font = fs.UI
	addSpacing(st, scale)
	return st, pal, fs, err
}

// addSpacing gives widgets more breathing room than nucular's 2–4px defaults.
// FromTable has already scaled the style, so the values are scaled here too.
func addSpacing(st *nstyle.Style, scale float64) {
	pt := func(x, y int) image.Point { return image.Point{int(float64(x) * scale), int(float64(y) * scale)} }
	st.NormalWindow.Padding = pt(12, 10)
	st.NormalWindow.Spacing = pt(10, 8)
	st.GroupWindow.Padding = pt(10, 8)
	st.GroupWindow.Spacing = pt(8, 7)
	st.ComboWindow.Padding = pt(6, 6)
	st.ComboWindow.Spacing = pt(4, 4)
	st.ContextualWindow.Padding = pt(6, 6)
	st.ContextualWindow.Spacing = pt(4, 4)
	st.MenuWindow.Padding = pt(6, 6)
	st.MenuWindow.Spacing = pt(4, 4)
	st.Button.Padding = pt(8, 6)
	st.Button.Rounding = uint16(4 * scale)
	st.Selectable.Padding = pt(6, 4)
	st.Edit.Padding = pt(6, 4)
	st.Edit.Rounding = uint16(3 * scale)
}
