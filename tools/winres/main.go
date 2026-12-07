// Command winres makes the Windows icon resource of pi-launcher.exe from
// misc/icon/pi_launcher.png:
//
//	go run ./tools/winres
//
// It writes cmd/pi-launcher/rsrc_windows_<arch>.syso, which go build links
// into the exe by itself. Run it again after changing the picture.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/tc-hib/winres"
	"golang.org/x/image/draw"
)

// The sizes Windows asks for: 16-32 in lists and the title bar (at 100-200%
// scale), 48-256 in Explorer's bigger views.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}

func main() {
	src := flag.String("png", "misc/icon/pi_launcher.png", "square picture, at least 256×256")
	out := flag.String("out", "cmd/pi-launcher", "folder for the .syso files")
	preview := flag.String("preview", "", "also save every size as a PNG in this folder")
	flag.Parse()

	f, err := os.Open(*src)
	if err != nil {
		log.Fatal(err)
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		log.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != b.Dy() || b.Dx() < 256 {
		log.Fatalf("%s is %dx%d; it must be square and at least 256x256", *src, b.Dx(), b.Dy())
	}

	var imgs []image.Image
	for _, n := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, n, n))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		imgs = append(imgs, dst)
		if *preview != "" {
			w, err := os.Create(filepath.Join(*preview, fmt.Sprintf("icon-%d.png", n)))
			if err != nil {
				log.Fatal(err)
			}
			png.Encode(w, dst)
			w.Close()
		}
	}
	icon, err := winres.NewIconFromImages(imgs)
	if err != nil {
		log.Fatal(err)
	}
	var rs winres.ResourceSet
	// the first icon is the exe's; the window loads it by this name too
	if err := rs.SetIcon(winres.Name("APP"), icon); err != nil {
		log.Fatal(err)
	}
	for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64, winres.ArchI386} {
		p := filepath.Join(*out, "rsrc_windows_"+string(arch)+".syso")
		w, err := os.Create(p)
		if err != nil {
			log.Fatal(err)
		}
		if err := rs.WriteObject(w, arch); err != nil {
			log.Fatal(err)
		}
		if err := w.Close(); err != nil {
			log.Fatal(err)
		}
		log.Println("wrote", p)
	}
}
