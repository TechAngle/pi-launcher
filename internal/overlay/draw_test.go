package overlay

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Set OVERLAY_PNG to a folder to look at the pictures.
func save(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("OVERLAY_PNG")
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

func TestPanel(t *testing.T) {
	v := panelView{
		Name: "Better MC [FABRIC] 1.20.1 with a very long instance name that does not fit", Status: "Singleplayer: My World",
		PlayedLabel: "Played", Played: formatPlayed(time.Hour + 2*time.Minute + 33*time.Second),
		MemoryLabel: "Memory (max 4.0 GB)", Memory: "1.9 GB", Clock: "21:04",
		Buttons: [nButtons]string{"Screenshots", "Game folder", "Game log", "Stop game"},
		Hint:    "Shift+F1 or Esc closes the overlay", Hover: btnFolder,
	}
	for _, c := range []struct {
		name  string
		w, h  int
		scale float64
	}{{"panel-100.png", 1280, 720, 1}, {"panel-150.png", 1920, 1080, 1.5}, {"panel-small.png", 640, 400, 1}} {
		img, lay := loadFonts().panel(c.w, c.h, c.scale, v)
		if !lay.card.In(img.Bounds()) {
			t.Errorf("%s: card %v outside %v", c.name, lay.card, img.Bounds())
		}
		for i, b := range lay.buttons {
			if !b.In(lay.card) || b.Dx() < 40 {
				t.Errorf("%s: button %d at %v, card %v", c.name, i, b, lay.card)
			}
		}
		// the card is opaque-ish, the game around it only dimmed
		if a := img.RGBAAt(lay.card.Min.X+lay.card.Dx()/2, lay.card.Min.Y+5).A; a < 200 {
			t.Errorf("%s: card alpha %d", c.name, a)
		}
		if a := img.RGBAAt(2, 2).A; a == 0 || a > 160 {
			t.Errorf("%s: backdrop alpha %d", c.name, a)
		}
		save(t, c.name, img)
	}
	v.Armed, v.Buttons[btnStop] = true, "Click again to stop"
	img, _ := loadFonts().panel(1280, 720, 1, v)
	save(t, "panel-armed.png", img)
}

func TestToast(t *testing.T) {
	img := loadFonts().toast(1, "Installing Fabric 1.20.1: done", false)
	if img.Bounds().Dx() != 380 {
		t.Errorf("width %d", img.Bounds().Dx())
	}
	save(t, "toast.png", img)
	save(t, "toast-err.png", loadFonts().toast(1.25, "Downloading Java 21 failed: no internet connection, try again later please", true))
}

func TestFormatPlayed(t *testing.T) {
	for d, want := range map[time.Duration]string{
		59 * time.Second:                    "0:59",
		12*time.Minute + 5*time.Second:      "12:05",
		3*time.Hour + 4*time.Minute + 500e6: "3:04:01",
	} {
		if got := formatPlayed(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}
