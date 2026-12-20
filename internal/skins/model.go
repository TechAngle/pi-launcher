package skins

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
)

// A 3D view of the player for the launcher's preview: the six body parts
// as boxes with the skin's faces on them, the outer layer (hat, jacket,
// sleeves, trousers) slightly larger around them and the cape behind. It is
// drawn in software, with an orthographic camera turned by yaw and pitch.

type vec struct{ x, y, z float64 }

func (a vec) add(b vec) vec        { return vec{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec) sub(b vec) vec        { return vec{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec) mul(k float64) vec    { return vec{a.x * k, a.y * k, a.z * k} }
func (a vec) dot(b vec) float64    { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a vec) cross(b vec) vec      { return vec{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x} }
func (a vec) unit() vec            { return a.mul(1 / math.Sqrt(a.dot(a))) }
func rotY(v vec, c, s float64) vec { return vec{v.x*c + v.z*s, v.y, -v.x*s + v.z*c} }
func rotX(v vec, c, s float64) vec { return vec{v.x, v.y*c - v.z*s, v.y*s + v.z*c} }

// quad is one face: o is the corner at the texture's top left, u and v the
// edges along the texture's x and y; the texture rectangle is tex.
type quad struct {
	o, u, v vec
	tex     image.Rectangle
	img     *image.NRGBA
	outer   bool // blended over the rest; inner faces visible through holes
}

// box is a body part in model units (one skin pixel); x is the viewer's
// right when facing the player, y up, z toward the viewer.
type box struct {
	min      vec
	w, h, d  float64
	tu, tv   int // texture origin of the box layout
	tw, th   int // texture size of the faces (w, h, d in pixels)
	td       int //
	grow     float64
	mirror   bool // the legacy left limbs: the right ones mirrored
	tiltBack float64
}

// faces lays out a box like Minecraft does: top and bottom in the first
// row, then right side, front, left side and back.
func (b box) faces(img *image.NRGBA, k int, outer bool) []quad {
	g := b.grow
	x0, y0, z0 := b.min.x-g, b.min.y-g, b.min.z-g
	x1, y1, z1 := b.min.x+b.w+g, b.min.y+b.h+g, b.min.z+b.d+g
	W, H, D := x1-x0, y1-y0, z1-z0
	u, v, w, h, d := b.tu, b.tv, b.tw, b.th, b.td
	r := func(x, y, rw, rh int) image.Rectangle { return image.Rect(x*k, y*k, (x+rw)*k, (y+rh)*k) }
	right := quad{vec{x0, y1, z0}, vec{0, 0, D}, vec{0, -H, 0}, r(u, v+d, d, h), img, outer}
	left := quad{vec{x1, y1, z1}, vec{0, 0, -D}, vec{0, -H, 0}, r(u+d+w, v+d, d, h), img, outer}
	if b.mirror {
		// mirrored: each side shows the other side's picture, flipped
		right = quad{vec{x0, y1, z1}, vec{0, 0, -D}, vec{0, -H, 0}, r(u+d+w, v+d, d, h), img, outer}
		left = quad{vec{x1, y1, z0}, vec{0, 0, D}, vec{0, -H, 0}, r(u, v+d, d, h), img, outer}
	}
	qs := []quad{
		{vec{x0, y1, z0}, vec{W, 0, 0}, vec{0, 0, D}, r(u+d, v, w, d), img, outer},    // top
		{vec{x0, y0, z1}, vec{W, 0, 0}, vec{0, 0, -D}, r(u+d+w, v, w, d), img, outer}, // bottom
		right, //
		{vec{x0, y1, z1}, vec{W, 0, 0}, vec{0, -H, 0}, r(u+d, v+d, w, h), img, outer}, // front
		left, //
		{vec{x1, y1, z0}, vec{-W, 0, 0}, vec{0, -H, 0}, r(u+2*d+w, v+d, w, h), img, outer}, // back
	}
	if b.mirror {
		for i := range qs {
			if i != 2 && i != 4 { // flip the others along their texture x
				qs[i].o, qs[i].u = qs[i].o.add(qs[i].u), qs[i].u.mul(-1)
			}
		}
	}
	if b.tiltBack != 0 {
		// turn about the top edge (the cape hangs from the shoulders)
		c, s := math.Cos(b.tiltBack), math.Sin(b.tiltBack)
		pivot := vec{0, y1, z1}
		for i := range qs {
			q := &qs[i]
			q.o = rotX(q.o.sub(pivot), c, s).add(pivot)
			q.u, q.v = rotX(q.u, c, s), rotX(q.v, c, s)
		}
	}
	return qs
}

// modelQuads lists the faces of the player wearing s.
func modelQuads(s Skin) []quad {
	var qs []quad
	if img := decodeNRGBA(s.Skin); img != nil && img.Bounds().Dx() == 64 {
		legacy := img.Bounds().Dy() == 32
		aw := 4.0
		if s.Slim {
			aw = 3
		}
		iw := int(aw)
		parts := []struct {
			b      box
			ou, ov int // outer layer texture origin, -1 = none
			grow   float64
		}{
			{box{min: vec{-4, 24, -4}, w: 8, h: 8, d: 8, tu: 0, tv: 0, tw: 8, th: 8, td: 8}, 32, 0, 0.5},              // head, hat
			{box{min: vec{-4, 12, -2}, w: 8, h: 12, d: 4, tu: 16, tv: 16, tw: 8, th: 12, td: 4}, 16, 32, 0.25},        // body, jacket
			{box{min: vec{-4 - aw, 12, -2}, w: aw, h: 12, d: 4, tu: 40, tv: 16, tw: iw, th: 12, td: 4}, 40, 32, 0.25}, // right arm
			{box{min: vec{4, 12, -2}, w: aw, h: 12, d: 4, tu: 32, tv: 48, tw: iw, th: 12, td: 4}, 48, 48, 0.25},       // left arm
			{box{min: vec{-4, 0, -2}, w: 4, h: 12, d: 4, tu: 0, tv: 16, tw: 4, th: 12, td: 4}, 0, 32, 0.25},           // right leg
			{box{min: vec{0, 0, -2}, w: 4, h: 12, d: 4, tu: 16, tv: 48, tw: 4, th: 12, td: 4}, 0, 48, 0.25},           // left leg
		}
		if legacy {
			// no left limbs and no outer layer but the hat: the left limbs
			// are the right ones mirrored
			parts[3].b.tu, parts[3].b.tv, parts[3].b.mirror = 40, 16, true
			parts[5].b.tu, parts[5].b.tv, parts[5].b.mirror = 0, 16, true
			for i := 1; i < len(parts); i++ {
				parts[i].ou = -1
			}
		}
		var outer []quad
		for _, p := range parts {
			qs = append(qs, p.b.faces(img, 1, false)...)
			if p.ou >= 0 {
				o := p.b
				o.tu, o.tv, o.grow = p.ou, p.ov, p.grow
				outer = append(outer, o.faces(img, 1, true)...)
			}
		}
		for _, q := range outer {
			if !seeThrough(q) {
				qs = append(qs, q)
			}
		}
	}
	if img := decodeNRGBA(s.Cape); img != nil {
		k := max(1, img.Bounds().Dx()/64)
		cape := box{min: vec{-5, 8, -3}, w: 10, h: 16, d: 1, tu: 0, tv: 0, tw: 10, th: 16, td: 1, tiltBack: 0.12}
		qs = append(qs, cape.faces(img, k, false)...)
	}
	return qs
}

func decodeNRGBA(data []byte) *image.NRGBA {
	if data == nil {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return toNRGBA(img)
}

// Model is a player ready to be drawn from any side. View reuses its
// buffers, so one Model is drawn by one goroutine at a time.
type Model struct {
	quads      []quad
	col, depth []float64
}

// NewModel prepares s for View; it decodes the PNGs once.
func NewModel(s Skin) *Model { return &Model{quads: modelQuads(s)} }

// Empty reports whether there is nothing to draw (no skin and no cape).
func (m *Model) Empty() bool { return m == nil || len(m.quads) == 0 }

// View draws the player w×h pixels large on bg, turned yaw radians to the
// left (0 = facing the viewer) and seen pitch radians from above.
func (m *Model) View(w, h int, yaw, pitch float64, bg color.Color) *image.RGBA {
	const ss = 2 // supersampling, for smooth edges
	W, H := w*ss, h*ss
	if len(m.depth) != W*H {
		m.col, m.depth = make([]float64, W*H*3), make([]float64, W*H)
	}
	col, depth := m.col, m.depth
	br, bgg, bb, _ := bg.RGBA()
	for i := range depth {
		depth[i] = math.Inf(-1)
		col[i*3], col[i*3+1], col[i*3+2] = float64(br>>8), float64(bgg>>8), float64(bb>>8)
	}
	// fit the figure (36 units tall with the hat and some room) into the image
	scale := math.Min(float64(H)/38, float64(W)/24)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	view := func(p vec) vec { return rotX(rotY(p, cy, sy), cp, sp) }
	center := view(vec{0, 16, 0})
	toScreen := func(p vec) vec {
		p = view(p).sub(center)
		return vec{float64(W)/2 + p.x*scale, float64(H)/2 - p.y*scale, p.z}
	}
	light := vec{-0.35, 0.55, 0.75}.unit()

	type drawn struct {
		q       quad
		o, u, v vec // on screen
		shade   float64
		cz      float64
	}
	var solid, blended []drawn
	for _, q := range m.quads {
		n := view(q.v.cross(q.u)).unit()
		if !q.outer && n.z <= 0 {
			continue // facing away; the outer layer shows its inside through holes
		}
		o := toScreen(q.o)
		d := drawn{q: q, o: o, u: toScreen(q.o.add(q.u)).sub(o), v: toScreen(q.o.add(q.v)).sub(o)}
		d.shade = 0.6 + 0.4*math.Max(0, math.Abs(n.dot(light)))
		if n.z <= 0 {
			d.shade *= 0.7 // the inside
		}
		d.cz = o.z + (d.u.z+d.v.z)/2
		if q.outer {
			blended = append(blended, d)
		} else {
			solid = append(solid, d)
		}
	}
	sort.Slice(blended, func(i, j int) bool { return blended[i].cz < blended[j].cz }) // far first

	raster := func(d drawn, blend bool) {
		// pixel p = o + a·u + b·v; solve for a, b
		det := d.u.x*d.v.y - d.u.y*d.v.x
		if math.Abs(det) < 1e-6 {
			return
		}
		xs := []float64{d.o.x, d.o.x + d.u.x, d.o.x + d.v.x, d.o.x + d.u.x + d.v.x}
		ys := []float64{d.o.y, d.o.y + d.u.y, d.o.y + d.v.y, d.o.y + d.u.y + d.v.y}
		minX, maxX := max(0, int(math.Floor(min(xs[0], xs[1], xs[2], xs[3])))), min(W-1, int(math.Ceil(max(xs[0], xs[1], xs[2], xs[3]))))
		minY, maxY := max(0, int(math.Floor(min(ys[0], ys[1], ys[2], ys[3])))), min(H-1, int(math.Ceil(max(ys[0], ys[1], ys[2], ys[3]))))
		tex, img := d.q.tex, d.q.img
		tw, th := float64(tex.Dx()), float64(tex.Dy())
		ib := img.Bounds()
		// a and b are linear in px along a row: a = a0 + ka·px, b = b0 + kb·px
		ka, kb := d.v.y/det, -d.u.y/det
		for y := minY; y <= maxY; y++ {
			py := float64(y) + 0.5 - d.o.y
			a0, b0 := -py*d.v.x/det, d.u.x*py/det
			lo, hi := float64(minX)-d.o.x, float64(maxX)+1-d.o.x
			lo, hi = span(a0, ka, lo, hi)
			lo, hi = span(b0, kb, lo, hi)
			if lo >= hi {
				continue
			}
			x0 := max(minX, int(math.Floor(lo+d.o.x-0.5)))
			x1 := min(maxX, int(math.Ceil(hi+d.o.x-0.5)))
			for x := x0; x <= x1; x++ {
				px := float64(x) + 0.5 - d.o.x
				a, b := a0+ka*px, b0+kb*px
				if a < 0 || a >= 1 || b < 0 || b >= 1 {
					continue
				}
				z := d.o.z + a*d.u.z + b*d.v.z
				i := y*W + x
				if z <= depth[i] {
					continue
				}
				tx, ty := tex.Min.X+int(a*tw), tex.Min.Y+int(b*th)
				if tx < ib.Min.X || ty < ib.Min.Y || tx >= ib.Max.X || ty >= ib.Max.Y {
					continue
				}
				c := img.Pix[img.PixOffset(tx, ty):]
				alpha := 1.0
				if blend {
					if c[3] < 8 {
						continue
					}
					alpha = float64(c[3]) / 255
				}
				r, g, bl := float64(c[0])*d.shade, float64(c[1])*d.shade, float64(c[2])*d.shade
				col[i*3] += (r - col[i*3]) * alpha
				col[i*3+1] += (g - col[i*3+1]) * alpha
				col[i*3+2] += (bl - col[i*3+2]) * alpha
				if alpha > 0.5 {
					depth[i] = z
				}
			}
		}
	}
	for _, d := range solid {
		raster(d, false)
	}
	for _, d := range blended {
		raster(d, true)
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var r, g, b float64
			for dy := range ss {
				for dx := range ss {
					i := ((y*ss+dy)*W + x*ss + dx) * 3
					r, g, b = r+col[i], g+col[i+1], b+col[i+2]
				}
			}
			const n = ss * ss
			o := out.PixOffset(x, y)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = uint8(r/n+0.5), uint8(g/n+0.5), uint8(b/n+0.5), 255
		}
	}
	return out
}

// span narrows [lo, hi) to where 0 <= c + k·x < 1.
func span(c, k, lo, hi float64) (float64, float64) {
	if k == 0 {
		if c < 0 || c >= 1 {
			return 0, 0
		}
		return lo, hi
	}
	x0, x1 := -c/k, (1-c)/k
	if k < 0 {
		x0, x1 = x1, x0
	}
	return max(lo, x0), min(hi, x1)
}

// seeThrough reports whether every pixel of q's texture is see-through (most
// skins leave much of the outer layer empty).
func seeThrough(q quad) bool {
	r := q.tex.Intersect(q.img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if q.img.Pix[q.img.PixOffset(x, y)+3] >= 8 {
				return false
			}
		}
	}
	return true
}
