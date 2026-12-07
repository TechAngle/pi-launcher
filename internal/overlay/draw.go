package overlay

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"pi/internal/fonts"
)

var (
	colBackdrop = color.NRGBA{0, 0, 0, 110}
	colCard     = color.NRGBA{26, 21, 30, 238}
	colAccent   = color.NRGBA{236, 72, 146, 255}
	colText     = color.NRGBA{244, 240, 246, 255}
	colDim      = color.NRGBA{178, 166, 186, 255}
	colButton   = color.NRGBA{255, 255, 255, 24}
	colHover    = color.NRGBA{255, 255, 255, 52}
	colDanger   = color.NRGBA{222, 64, 78, 255}
)

// fontSet draws text in Lato, taking characters Lato lacks (♥, ✕ …) from
// DejaVu Sans.
type fontSet struct {
	mu    sync.Mutex
	main  *truetype.Font
	alt   *truetype.Font
	faces map[faceKey]font.Face
}

type faceKey struct {
	alt  bool
	size int // in 1/4 px
}

var loadFonts = sync.OnceValue(func() *fontSet {
	main, _ := truetype.Parse(fonts.LatoSemibold)
	alt, _ := truetype.Parse(fonts.DejaVuSansBold)
	return &fontSet{main: main, alt: alt, faces: map[faceKey]font.Face{}}
})

func (f *fontSet) face(alt bool, px float64) font.Face {
	k := faceKey{alt, int(px * 4)}
	if fc, ok := f.faces[k]; ok {
		return fc
	}
	ft := f.main
	if alt {
		ft = f.alt
	}
	fc := truetype.NewFace(ft, &truetype.Options{Size: px, DPI: 72, Hinting: font.HintingFull})
	f.faces[k] = fc
	return fc
}

// runs splits s into pieces drawn with the same font.
func (f *fontSet) runs(s string) (out []struct {
	alt  bool
	text string
}) {
	start, curAlt := 0, false
	for i, r := range s {
		alt := f.main.Index(r) == 0 && f.alt.Index(r) != 0
		if i > 0 && alt != curAlt {
			out = append(out, struct {
				alt  bool
				text string
			}{curAlt, s[start:i]})
			start = i
		}
		curAlt = alt
	}
	if start < len(s) {
		out = append(out, struct {
			alt  bool
			text string
		}{curAlt, s[start:]})
	}
	return out
}

func (f *fontSet) width(px float64, s string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	var w fixed.Int26_6
	for _, r := range f.runs(s) {
		w += font.MeasureString(f.face(r.alt, px), r.text)
	}
	return w.Ceil()
}

// text draws s with its baseline at y.
func (f *fontSet) text(img draw.Image, x, y int, px float64, col color.Color, s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	dot := fixed.P(x, y)
	for _, r := range f.runs(s) {
		d := &font.Drawer{Dst: img, Src: image.NewUniform(col), Face: f.face(r.alt, px), Dot: dot}
		d.DrawString(r.text)
		dot = d.Dot
	}
}

// fit shortens s with "…" until it is at most w pixels wide.
func (f *fontSet) fit(px float64, s string, w int) string {
	if f.width(px, s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && f.width(px, string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// roundRect fills r with rounded corners (antialiased).
func roundRect(img *image.RGBA, r image.Rectangle, radius float64, col color.NRGBA) {
	r = r.Intersect(img.Bounds())
	src := image.NewUniform(col)
	mask := image.NewAlpha(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			// distance outside the rounded corner, if in one
			cx, cy := float64(x)+0.5, float64(y)+0.5
			dx := math.Max(math.Max(float64(r.Min.X)+radius-cx, cx-(float64(r.Max.X)-radius)), 0)
			dy := math.Max(math.Max(float64(r.Min.Y)+radius-cy, cy-(float64(r.Max.Y)-radius)), 0)
			a := 1.0
			if dx > 0 && dy > 0 {
				a = math.Min(math.Max(radius-math.Hypot(dx, dy)+0.5, 0), 1)
			}
			mask.SetAlpha(x, y, color.Alpha{uint8(a * 255)})
		}
	}
	draw.DrawMask(img, r, src, image.Point{}, mask, r.Min, draw.Over)
}

// panelView is what the panel shows; all texts are translated already.
type panelView struct {
	Name, Status string
	PlayedLabel  string
	Played       string
	MemoryLabel  string
	Memory       string
	Clock        string
	Buttons      [nButtons]string
	Hint         string
	Hover        int  // the button under the mouse, -1 for none
	Armed        bool // Stop was clicked once; the next click stops the game
}

const (
	btnScreenshots = iota
	btnFolder
	btnLog
	btnStop
	nButtons
)

// panelLayout is where the card and its buttons are, in window pixels.
type panelLayout struct {
	card    image.Rectangle
	buttons [nButtons]image.Rectangle
}

// panel draws the open overlay: the dimmed game with a card in the middle.
// s is the scale (the game window's DPI / 96).
func (f *fontSet) panel(w, h int, s float64, v panelView) (*image.RGBA, panelLayout) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(colBackdrop), image.Point{}, draw.Src)
	px := func(v float64) int { return int(math.Round(v * s)) }

	cw := min(px(580), w-px(24))
	pad := px(26)
	ch := px(292) // header 40, name 40, status 30, stats 64, buttons 66, hint 30, bottom 22
	x0, y0 := (w-cw)/2, (h-ch)/2
	var lay panelLayout
	lay.card = image.Rect(x0, y0, x0+cw, y0+ch)
	roundRect(img, lay.card, float64(px(14)), colCard)
	inner := cw - 2*pad

	y := y0 + pad + px(14)
	f.text(img, x0+pad, y, 15*s, colAccent, "♥ PI Launcher")
	f.text(img, x0+cw-pad-f.width(15*s, v.Clock), y, 15*s, colDim, v.Clock)
	y += px(40)
	f.text(img, x0+pad, y, 27*s, colText, f.fit(27*s, v.Name, inner))
	y += px(30)
	f.text(img, x0+pad, y, 17*s, colDim, f.fit(17*s, v.Status, inner))

	y += px(36)
	half := inner / 2
	f.text(img, x0+pad, y, 13*s, colDim, v.PlayedLabel)
	f.text(img, x0+pad+half, y, 13*s, colDim, v.MemoryLabel)
	y += px(28)
	f.text(img, x0+pad, y, 22*s, colText, v.Played)
	f.text(img, x0+pad+half, y, 22*s, colText, v.Memory)

	y += px(24)
	gap := px(10)
	bw := (inner - gap*(nButtons-1)) / nButtons
	bh := px(42)
	for i := range nButtons {
		r := image.Rect(x0+pad+i*(bw+gap), y, x0+pad+i*(bw+gap)+bw, y+bh)
		lay.buttons[i] = r
		bg, fg := colButton, colText
		if i == v.Hover {
			bg = colHover
		}
		if i == btnStop {
			fg = colDanger
			if v.Armed {
				bg, fg = colDanger, colText
			}
		}
		roundRect(img, r, float64(px(8)), bg)
		label := f.fit(14*s, v.Buttons[i], bw-px(12))
		tw := f.width(14*s, label)
		f.text(img, r.Min.X+(bw-tw)/2, r.Min.Y+bh/2+px(5), 14*s, fg, label)
	}
	y += bh + px(30)
	f.text(img, x0+pad, y, 13*s, colDim, f.fit(13*s, v.Hint, inner))
	return img, lay
}

// toast draws a notice for the corner of the game window.
func (f *fontSet) toast(s float64, msg string, isErr bool) *image.RGBA {
	px := func(v float64) int { return int(math.Round(v * s)) }
	w, h := px(380), px(62)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	roundRect(img, img.Bounds(), float64(px(10)), colCard)
	bar := colAccent
	if isErr {
		bar = colDanger
	}
	roundRect(img, image.Rect(px(8), px(10), px(12), h-px(10)), float64(px(2)), bar)
	f.text(img, px(24), px(24), 12*s, bar, "♥ PI Launcher")
	f.text(img, px(24), px(46), 15*s, colText, f.fit(15*s, msg, w-px(36)))
	return img
}
