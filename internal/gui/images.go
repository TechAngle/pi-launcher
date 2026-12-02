package gui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // first frame of animated GIFs
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"pi/internal/netx"
)

const (
	maxImageBytes  = 12 << 20 // download limit per image
	maxImagePixels = 12e6     // refuse to decode anything bigger (a 12 MP PNG is 48 MB while decoding)
	maxBaseSide    = 720      // decoded images are kept at most this wide/high
)

// decodeMu lets only one image be decoded at a time: decoding needs the
// full-size bitmap, so parallel decodes would multiply the memory peak.
var decodeMu sync.Mutex

// imageCache downloads and decodes the pictures of the project shown on the
// Modrinth/CurseForge tabs. Only the images of the current page are kept
// (see keep), so memory stays bounded no matter how many packs are browsed.
type imageCache struct {
	mu      sync.Mutex
	entries map[string]*imgEntry
	sem     chan struct{}
	changed func()
}

type imgEntry struct {
	base   *image.RGBA // decoded, downscaled to maxBaseSide
	err    error
	done   bool
	cancel context.CancelFunc

	// last variant handed out: fitted to a box and flattened onto bg
	view   *image.RGBA
	viewW  int
	viewH  int
	viewBg color.RGBA
}

func newImageCache(changed func()) *imageCache {
	return &imageCache{entries: map[string]*imgEntry{}, sem: make(chan struct{}, 4), changed: changed}
}

// get returns the image fitted into maxW×maxH (never upscaled) and flattened
// onto bg, starting the download on first use. ok is false while loading;
// err is set when the image can't be shown (SVG, 404, too big…).
func (c *imageCache) get(url string, maxW, maxH int, bg color.RGBA) (img *image.RGBA, ok bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[url]
	if e == nil {
		ctx, cancel := context.WithCancel(context.Background())
		e = &imgEntry{cancel: cancel}
		c.entries[url] = e
		go c.load(ctx, url, e)
		return nil, false, nil
	}
	if !e.done {
		return nil, false, nil
	}
	if e.err != nil {
		return nil, true, e.err
	}
	if e.view == nil || e.viewW != maxW || e.viewH != maxH || e.viewBg != bg {
		e.view = fit(e.base, maxW, maxH, bg)
		e.viewW, e.viewH, e.viewBg = maxW, maxH, bg
	}
	return e.view, true, nil
}

// keep drops (and cancels) every image whose URL is not in urls.
func (c *imageCache) keep(urls map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for u, e := range c.entries {
		if !urls[u] {
			e.cancel()
			delete(c.entries, u)
		}
	}
}

func (c *imageCache) load(ctx context.Context, url string, e *imgEntry) {
	select {
	case c.sem <- struct{}{}:
	case <-ctx.Done():
		return
	}
	img, err := fetchImage(ctx, url)
	<-c.sem
	if ctx.Err() != nil {
		return // dropped meanwhile
	}
	c.mu.Lock()
	e.base, e.err, e.done = img, err, true
	e.cancel()
	c.mu.Unlock()
	if c.changed != nil {
		c.changed()
	}
}

var errUnsupportedImage = errors.New("unsupported image format")

func fetchImage(ctx context.Context, url string) (*image.RGBA, error) {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return nil, errUnsupportedImage
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", netx.UserAgent)
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp,*/*;q=0.5")
	resp, err := netx.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "svg") {
		return nil, errUnsupportedImage
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, errors.New("image too large")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errUnsupportedImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || float64(cfg.Width)*float64(cfg.Height) > maxImagePixels {
		return nil, errors.New("image too large")
	}
	decodeMu.Lock()
	defer decodeMu.Unlock()
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	data = nil
	out := scaleTo(src, maxBaseSide, maxBaseSide)
	if cfg.Width*cfg.Height > 2_000_000 {
		// hand the full-size bitmap back to Windows right away instead of
		// keeping it in the Go heap until the next GC cycles
		src = nil
		debug.FreeOSMemory()
	}
	return out, nil
}

// scaleTo converts src to RGBA, shrinking it to fit w×h (keeps aspect ratio).
func scaleTo(src image.Image, w, h int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := sw, sh
	if dw > w {
		dw, dh = w, max(1, sh*w/sw)
	}
	if dh > h {
		dw, dh = max(1, dw*h/dh), h
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	if dw == sw && dh == sh {
		xdraw.Draw(dst, dst.Bounds(), src, b.Min, xdraw.Src)
	} else {
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	}
	return dst
}

// fit scales base into maxW×maxH and composites it onto bg. Nucular's
// software renderer copies image pixels as they are, so transparent areas
// must be filled with the panel colour beforehand.
func fit(base *image.RGBA, maxW, maxH int, bg color.RGBA) *image.RGBA {
	img := base
	if base.Bounds().Dx() > maxW || base.Bounds().Dy() > maxH {
		img = scaleTo(base, maxW, maxH)
	}
	out := image.NewRGBA(img.Bounds())
	xdraw.Draw(out, out.Bounds(), &image.Uniform{bg}, image.Point{}, xdraw.Src)
	xdraw.Draw(out, out.Bounds(), img, image.Point{}, xdraw.Over)
	return out
}
