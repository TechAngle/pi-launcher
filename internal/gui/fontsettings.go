package gui

import (
	"os"
	"strings"

	"github.com/aarzilli/nucular"
)

const fontPreview = "Aa Бб Її Ґґ Ωω ß Ł € → ✓ ★ ♥ ⚙ ▶ 日本語 한국어"

// fontSettings draws the "Fonts" section of the settings tab.
func (a *App) fontSettings(w *nucular.Window) (changed bool) {
	s := &a.setTab
	cfg := &a.settings
	if s.fontList == nil && !s.fontScan {
		s.fontScan = true
		go func() {
			list := append(append([]fontChoice{}, builtinFonts...), installedFonts()...)
			a.mu.Lock()
			s.fontList = list
			a.mu.Unlock()
			a.wnd.Changed()
		}()
	}

	a.heading(w, "Fonts")
	apply := func() {
		changed = true
		a.applyTheme()
	}
	pick := func(label, cur, def string, set func(string)) {
		w.Row(28).Static(130, 0)
		w.LabelColored(label, "LC", a.pal.Dim)
		if s.fontList == nil {
			w.Label(fontLabel(cur, def)+"   (looking for installed fonts…)", "LC")
			return
		}
		names := make([]string, len(s.fontList))
		sel := -1
		for i, f := range s.fontList {
			names[i] = f.Name
			if f.ID == cur || (cur == "" && f.ID == def) {
				sel = i
			}
		}
		if sel < 0 { // a custom file: show it as an extra entry
			names = append(names, fontLabel(cur, def))
			sel = len(names) - 1
		}
		if n := comboList(w, a, names, sel); n != sel && n < len(s.fontList) {
			set(s.fontList[n].ID)
			apply()
		}
	}
	pick("Interface font", cfg.UIFont, builtinLato, func(id string) { cfg.UIFont = id })
	pick("Log font", cfg.LogFont, builtinDejaVuMono, func(id string) { cfg.LogFont = id })

	w.Row(28).Static(130, 260, 120)
	w.LabelColored("Font size", "LC", a.pal.Dim)
	size := cfg.FontSize
	w.PropertyInt("pt:", 8, &size, 32, 1, 1)
	if size != cfg.FontSize {
		cfg.FontSize = size
		apply()
	}
	if w.ButtonText("Reset fonts") {
		cfg.UIFont, cfg.LogFont, cfg.FontSize = "", "", 13
		apply()
	}

	w.Row(28).Static(130, 0, 90)
	w.LabelColored("Font file", "LC", a.pal.Dim)
	s.fontPath.Edit(w)
	if w.ButtonText("Use") {
		p := strings.Trim(fieldText(s.fontPath), `"`)
		if _, err := os.Stat(p); err != nil {
			a.noticeLocked("Font file not found: "+p, true)
		} else if _, err := fontData(p); err != nil {
			a.noticeLocked(err.Error(), true)
		} else {
			cfg.UIFont = p
			apply()
		}
	}
	w.Row(28).Static(130, 0)
	w.Spacing(1)
	if w.CheckboxText("Chinese / Japanese / Korean fallback (loads a Windows CJK font, ~20 MB more memory)", &cfg.CJKFallback) {
		apply()
	}
	w.Row(28).Static(130, 0)
	w.LabelColored("Preview", "LC", a.pal.Dim)
	w.Label(fontPreview, "LC")
	a.hint(w, 130, "Characters the chosen font doesn't have are taken from DejaVu Sans and Segoe UI Symbol instead of showing \"?\". Only TrueType fonts (.ttf, .ttc) work.", a.pal.Dim)
	return changed
}
