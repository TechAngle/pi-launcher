package skins

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// A flat front and back view of a skin, for the launcher's preview.

type face struct {
	x, y, w, h int // in the skin texture
	dx, dy     int // where it goes in the 16×32 figure
	mirror     bool
}

// figure lists the faces of one side of the player, base layer first and
// the outer layer (hat, jacket, sleeves, trousers) after.
func figure(back, slim, legacy bool) []face {
	aw := 4
	if slim {
		aw = 3
	}
	// front faces of each part, and how far the back face is to the right
	type part struct {
		x, y, w, h int // front face, base layer
		ox, oy     int // outer layer offset (0,0 = none)
		back       int // back face = x + back
		dx, dy     int // position seen from the front
		mirrorOf   *part
	}
	head := part{8, 8, 8, 8, 32, 0, 16, 4, 0, nil}
	body := part{20, 20, 8, 12, 0, 16, 12, 4, 8, nil}
	rArm := part{44, 20, aw, 12, 0, 16, aw + 4, 4 - aw, 8, nil}
	lArm := part{36, 52, aw, 12, 16, 0, aw + 4, 12, 8, nil}
	rLeg := part{4, 20, 4, 12, 0, 16, 8, 4, 20, nil}
	lLeg := part{20, 52, 4, 12, -16, 0, 8, 8, 20, nil}
	if legacy {
		// 64×32 skins have no left limbs and no outer layer but the hat:
		// the left limbs are the right ones mirrored
		body.ox, body.oy = 0, 0
		rArm.ox, rArm.oy = 0, 0
		rLeg.ox, rLeg.oy = 0, 0
		lArm = rArm
		lArm.dx, lArm.mirrorOf = 12, &rArm
		lLeg = rLeg
		lLeg.dx, lLeg.mirrorOf = 8, &rLeg
	}
	parts := []part{head, body, rArm, lArm, rLeg, lLeg}
	var base, outer []face
	for _, p := range parts {
		x, dx := p.x, p.dx
		if back {
			x += p.back
			dx = 16 - p.dx - p.w // seen from behind, left and right swap
		}
		mirror := p.mirrorOf != nil
		base = append(base, face{x, p.y, p.w, p.h, dx, p.dy, mirror})
		if p.ox != 0 || p.oy != 0 {
			outer = append(outer, face{x + p.ox, p.y + p.oy, p.w, p.h, dx, p.dy, mirror})
		}
	}
	return append(base, outer...)
}

// Preview draws the front and the back of the player side by side, scale
// pixels per skin pixel, on bg. The cape (may be nil) shows on the back.
func Preview(s Skin, scale int, bg color.Color) *image.RGBA {
	const gap = 6 // between the two views, in skin pixels
	out := image.NewRGBA(image.Rect(0, 0, (32+gap)*scale, 32*scale))
	draw.Draw(out, out.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	skin, err := png.Decode(bytes.NewReader(s.Skin))
	for i, back := range []bool{false, true} {
		ox := i * (16 + gap) * scale
		if err != nil {
			skin = nil
		}
		for j, f := range figure(back, s.Slim, skin != nil && skin.Bounds().Dy() == 32) {
			if skin == nil {
				break
			}
			outerLayer := j >= 6
			blit(out, skin, f, ox, scale, outerLayer)
		}
		if back && s.Cape != nil {
			if cape, err := png.Decode(bytes.NewReader(s.Cape)); err == nil {
				// the back face of the cape (10×16 at 12,1 in a 64×32 texture,
				// k times that in a larger one) hangs from the shoulders
				cb := cape.Bounds()
				k := max(1, cb.Dx()/64)
				for y := 0; y < 16*scale; y++ {
					for x := 0; x < 10*scale; x++ {
						c := cape.At(cb.Min.X+12*k+x*k/scale, cb.Min.Y+k+y*k/scale)
						fill(out, ox+3*scale+x, 8*scale+y, 1, c, true)
					}
				}
			}
		}
	}
	return out
}

func blit(out *image.RGBA, skin image.Image, f face, ox, scale int, outer bool) {
	b := skin.Bounds()
	for y := 0; y < f.h; y++ {
		for x := 0; x < f.w; x++ {
			sx := x
			if f.mirror {
				sx = f.w - 1 - x
			}
			c := skin.At(b.Min.X+f.x+sx, b.Min.Y+f.y+y)
			fill(out, ox+(f.dx+x)*scale, (f.dy+y)*scale, scale, c, outer)
		}
	}
}

// fill paints a size×size square. The base layer is opaque in the game, so
// its alpha is ignored; the outer layer is blended over it.
func fill(out *image.RGBA, x, y, size int, c color.Color, blend bool) {
	r, g, b, a := c.RGBA()
	if blend && a == 0 {
		return
	}
	col := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
	op := draw.Src
	src := image.Image(image.NewUniform(col))
	if blend && a < 0xffff {
		src, op = image.NewUniform(c), draw.Over
	}
	draw.Draw(out, image.Rect(x, y, x+size, y+size), src, image.Point{}, op)
}
