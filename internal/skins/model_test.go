package skins

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testSkin paints every face of the 64×64 layout in its own colour, with a
// dark pixel in each face's top left corner (to see how faces are turned)
// and eyes on the face. The outer layer is empty but for a hat brim.
func testSkin(t testing.TB, legacy bool) []byte {
	t.Helper()
	h := 64
	if legacy {
		h = 32
	}
	img := image.NewNRGBA(image.Rect(0, 0, 64, h))
	face := func(x, y, w, hh int, c color.NRGBA) {
		for j := range hh {
			for i := range w {
				img.SetNRGBA(x+i, y+j, c)
			}
		}
		img.SetNRGBA(x, y, color.NRGBA{20, 20, 20, 255})
	}
	// each box: top, bottom, right, front, left, back
	boxCol := func(u, v, w, hh, d int, base color.NRGBA) {
		shade := func(k float64) color.NRGBA {
			return color.NRGBA{uint8(float64(base.R) * k), uint8(float64(base.G) * k), uint8(float64(base.B) * k), 255}
		}
		face(u+d, v, w, d, shade(1))
		face(u+d+w, v, w, d, shade(0.5))
		face(u, v+d, d, hh, shade(0.8))
		face(u+d, v+d, w, hh, shade(0.95))
		face(u+d+w, v+d, d, hh, shade(0.65))
		face(u+2*d+w, v+d, w, hh, shade(0.4))
	}
	boxCol(0, 0, 8, 8, 8, color.NRGBA{240, 200, 160, 255})   // head
	boxCol(16, 16, 8, 12, 4, color.NRGBA{60, 160, 230, 255}) // body
	boxCol(40, 16, 4, 12, 4, color.NRGBA{230, 80, 80, 255})  // right arm: red
	boxCol(0, 16, 4, 12, 4, color.NRGBA{80, 200, 90, 255})   // right leg: green
	if !legacy {
		boxCol(32, 48, 4, 12, 4, color.NRGBA{240, 220, 60, 255}) // left arm: yellow
		boxCol(16, 48, 4, 12, 4, color.NRGBA{170, 90, 220, 255}) // left leg: purple
		for i := range 8 {                                       // hat brim, front
			img.SetNRGBA(40+i, 15, color.NRGBA{30, 30, 30, 200})
		}
	}
	img.SetNRGBA(10, 12, color.NRGBA{0, 0, 255, 255}) // eyes, on the right…
	img.SetNRGBA(13, 12, color.NRGBA{0, 160, 0, 255}) // …and left
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func testCape() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			img.SetNRGBA(x, y, color.NRGBA{120, 20, 40, 255})
		}
	}
	for y := 1; y < 17; y++ { // the outside, with a stripe on its left
		img.SetNRGBA(12, y, color.NRGBA{250, 250, 250, 255})
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func saveModel(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("SKIN_PNG")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func TestModel(t *testing.T) {
	bg := color.RGBA{30, 30, 36, 255}
	m := NewModel(Skin{Skin: testSkin(t, false), Cape: testCape()})
	// straight from the front the faces are where the flat preview has them
	front := m.View(160, 320, 0, 0, bg)
	at := func(img *image.RGBA, x, y float64) color.RGBA {
		// a model point (x right, y up, on the front) to the image
		s := math.Min(320.0/38, 160.0/24)
		return img.RGBAAt(int(80+x*s), int(160-(y-16)*s))
	}
	for _, c := range []struct {
		name string
		x, y float64
		red  bool // R is the largest channel
	}{{"right arm (viewer's left)", -6, 18, true}, {"left arm", 6, 18, false}} {
		p := at(front, c.x, c.y)
		if (p.R > p.B && p.R > 150 && p.G < 120) != c.red {
			t.Errorf("%s: %v", c.name, p)
		}
	}
	if p := at(front, 0, 18); p.B < 150 {
		t.Errorf("body: %v", p)
	}
	if p := at(front, 0, 30); p.R < 150 {
		t.Errorf("head: %v", p)
	}
	saveModel(t, "front.png", front)
	saveModel(t, "back.png", m.View(160, 320, math.Pi, 0, bg))
	saveModel(t, "turned.png", m.View(240, 360, -0.5, 0.25, bg))
	saveModel(t, "side.png", m.View(240, 360, math.Pi/2, 0.15, bg))
	saveModel(t, "back-turned.png", m.View(240, 360, math.Pi-0.6, 0.3, bg))
	saveModel(t, "legacy.png", NewModel(Skin{Skin: testSkin(t, true), Slim: false}).View(240, 360, -0.5, 0.25, bg))
	saveModel(t, "slim.png", NewModel(Skin{Skin: testSkin(t, false), Slim: true}).View(240, 360, 0.4, 0.2, bg))

	start := time.Now()
	for i := range 10 {
		m.View(300, 420, float64(i)/10, 0.2, bg)
	}
	t.Logf("one frame of 300×420: %v", time.Since(start)/10)
	if !NewModel(Skin{}).Empty() || m.Empty() {
		t.Error("Empty")
	}
}
