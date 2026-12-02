package gui

import (
	"image/color"
	"strings"
	"unicode/utf8"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/font"
	"github.com/aarzilli/nucular/rect"
	xfont "golang.org/x/image/font"

	"pi/internal/richdoc"
)

// descView lays out and draws a parsed project description: wrapped text
// with headings, lists, quotes and code, plus images from the image cache.
// The layout is recomputed only when the width, fonts or content change.
type descView struct {
	blocks []richdoc.Block

	rows    []descRow
	layoutW int
	layoutF fontSet
}

type descRow struct {
	kind   richdoc.Kind
	lines  []string
	face   font.Face
	lineH  int
	indent int
	url    string
}

func (d *descView) set(blocks []richdoc.Block) {
	d.blocks, d.rows, d.layoutW = blocks, nil, 0
}

// urls lists the images the description shows.
func (d *descView) urls() []string {
	var out []string
	for _, b := range d.blocks {
		if b.Kind == richdoc.Image {
			out = append(out, b.URL)
		}
	}
	return out
}

func (d *descView) layout(width int, fs fontSet, scale float64) {
	if width == d.layoutW && fs == d.layoutF && d.rows != nil {
		return
	}
	d.layoutW, d.layoutF = width, fs
	d.rows = d.rows[:0]
	sc := func(x int) int { return int(float64(x) * scale) }
	for _, b := range d.blocks {
		r := descRow{kind: b.Kind, face: fs.UI, url: b.URL}
		text := b.Text
		switch b.Kind {
		case richdoc.Heading:
			switch {
			case b.Level <= 2:
				r.face = fs.H1
			case b.Level <= 4:
				r.face = fs.H2
			}
		case richdoc.Bullet:
			r.indent = sc(14) + b.Level*sc(18)
		case richdoc.Quote:
			r.indent = sc(14)
		case richdoc.Code:
			r.face, r.indent = fs.Mono, sc(8)
		case richdoc.Rule, richdoc.Image:
			d.rows = append(d.rows, r)
			continue
		}
		r.lineH = nucular.FontHeight(r.face) + sc(3)
		r.lines = wrapText(r.face, text, width-r.indent-sc(4))
		if len(r.lines) > 0 {
			d.rows = append(d.rows, r)
		}
	}
}

// draw renders the description into w (a scrolling group).
func (a *App) drawDesc(w *nucular.Window, d *descView) {
	// measure the real row width once: a 1px row whose widget is skipped
	w.RowScaled(1).Dynamic(1)
	width := w.WidgetBounds().W
	w.Spacing(1)
	d.layout(width, a.fonts, a.settings.Scale)

	pal := a.pal
	for _, r := range d.rows {
		switch r.kind {
		case richdoc.Rule:
			w.RowScaled(a.sc(9)).Dynamic(1)
			if bounds, out := w.Custom(0); out != nil {
				// a filled 1px rect: the software renderer draws thin lines too thick
				out.FillRect(rect.Rect{X: bounds.X, Y: bounds.Y + bounds.H/2, W: bounds.W, H: max(1, a.sc(1))}, 0, mix(pal.Dim, pal.Bg, 0.5))
			}
		case richdoc.Image:
			img, ok, err := a.images.get(r.url, width, a.sc(480), pal.Bg)
			switch {
			case !ok:
				w.Row(20).Dynamic(1)
				w.LabelColored(T("common.loadingImage"), "LC", pal.Dim)
			case err == nil && img != nil:
				a.centeredImage(w, img)
			}
			// failed images (SVG badges, dead links) are left out
		default:
			col := pal.Text
			switch r.kind {
			case richdoc.Heading:
				col = pal.Accent
			case richdoc.Quote, richdoc.Code:
				col = pal.Dim
			}
			w.RowScaled(len(r.lines) * r.lineH).Dynamic(1)
			bounds, out := w.Custom(0)
			if out == nil {
				continue
			}
			switch r.kind {
			case richdoc.Code:
				out.FillRect(bounds, uint16(a.sc(3)), mix(pal.Bg, pal.Text, 0.06))
			case richdoc.Quote:
				out.FillRect(rect.Rect{X: bounds.X + a.sc(3), Y: bounds.Y, W: a.sc(3), H: bounds.H}, 0, mix(pal.Accent, pal.Bg, 0.4))
			case richdoc.Bullet:
				out.DrawText(rect.Rect{X: bounds.X + r.indent - a.sc(11), Y: bounds.Y, W: a.sc(12), H: r.lineH}, "•", r.face, pal.Accent)
			}
			for i, l := range r.lines {
				lr := rect.Rect{X: bounds.X + r.indent, Y: bounds.Y + i*r.lineH, W: bounds.W - r.indent, H: r.lineH}
				out.DrawText(lr, l, r.face, col)
			}
		}
	}
}

// wrapText breaks s into lines no wider than width (keeps '\n' breaks).
func wrapText(face font.Face, s string, width int) []string {
	if width < 20 {
		width = 20
	}
	measure := func(t string) int { return xfont.MeasureString(face.Face, t).Ceil() }
	space := measure(" ")
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		var line strings.Builder
		lineW := 0
		for _, word := range words {
			ww := measure(word)
			// a single word wider than the line is split by characters
			for ww > width {
				if lineW > 0 {
					out = append(out, line.String())
					line.Reset()
					lineW = 0
				}
				cut := fitRunes(word, width, measure)
				out = append(out, word[:cut])
				word = word[cut:]
				ww = measure(word)
			}
			if word == "" {
				continue
			}
			if lineW > 0 && lineW+space+ww > width {
				out = append(out, line.String())
				line.Reset()
				lineW = 0
			}
			if lineW > 0 {
				line.WriteByte(' ')
				lineW += space
			}
			line.WriteString(word)
			lineW += ww
		}
		if lineW > 0 {
			out = append(out, line.String())
		}
	}
	// drop trailing empty lines
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// fitRunes returns how many bytes of word fit into width (at least one rune).
func fitRunes(word string, width int, measure func(string) int) int {
	cut := 0
	for i := range word {
		if i > 0 && measure(word[:i]) > width {
			break
		}
		cut = i
	}
	if cut == 0 {
		_, n := utf8.DecodeRuneInString(word)
		return n
	}
	return cut
}

// hint draws text wrapped at word boundaries, one row per line,
// optionally indented by indent (unscaled) pixels. LabelWrap needs a fixed
// row height that may be too short for the font and breaks words apart.
func (a *App) hint(w *nucular.Window, indent int, text string, col color.RGBA) {
	w.RowScaled(1).Dynamic(1)
	width := w.WidgetBounds().W
	w.Spacing(1)
	st := a.wnd.Style()
	width -= a.sc(indent) + 2*st.Text.Padding.X + st.GroupWindow.Spacing.X + 4
	lineH := nucular.FontHeight(st.Font) + 2*st.Text.Padding.Y + 1
	for _, l := range wrapText(st.Font, text, width) {
		if indent > 0 {
			w.RowScaled(lineH).StaticScaled(a.sc(indent), 0)
			w.Spacing(1)
		} else {
			w.RowScaled(lineH).Dynamic(1)
		}
		w.LabelColored(l, "LC", col)
	}
}
