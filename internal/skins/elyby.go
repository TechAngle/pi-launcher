package skins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"pi/internal/config"
	"pi/internal/netx"
)

// Ely.by (https://ely.by) is a free skin service that many offline launchers
// use: a player uploads a skin to an Ely.by account, and anyone can look it
// up by the account's name (https://docs.ely.by/en/skins-system.html). PI
// Launcher shares skins through it: a player without a skin of their own on
// this PC wears their Ely.by skin, in the Skins tab and in the game. Other
// PI Launcher players see your skin when you upload it to Ely.by under your
// player name. Settings can turn the lookups off (config.NoElyBy).

// ElyByUpload is the page where a signed-in Ely.by user adds a skin.
const ElyByUpload = "https://ely.by/skins/add"

var elyURL = "https://skinsystem.ely.by" // tests point it at a fake server

// Remote is a player's skin on Ely.by: the PNGs and the URLs the game
// downloads them from.
type Remote struct {
	Skin
	SkinURL, CapeURL string
}

// Found reports whether Ely.by has a skin or cape for the name.
func (r Remote) Found() bool { return r.Skin.Skin != nil || r.Skin.Cape != nil }

type elyEntry struct {
	r    Remote
	err  error
	at   time.Time
	busy chan struct{} // closed when the lookup is done
}

var (
	elyMu    sync.Mutex
	elyCache = map[string]*elyEntry{}
)

// How long a lookup is reused: Ely.by itself updates textures at most once
// a minute; failures are retried sooner.
const (
	elyFresh     = 10 * time.Minute
	elyRetryFail = time.Minute
)

// ElyByEnabled reports whether skins may be looked up on Ely.by.
func ElyByEnabled() bool { return !config.Get().NoElyBy }

// ElyBy returns the name's skin on Ely.by (an empty Remote when it has none),
// from the cache when it was looked up a short while ago, unless fresh.
func ElyBy(ctx context.Context, name string, fresh bool) (Remote, error) {
	if !ElyByEnabled() || name == "" {
		return Remote{}, nil
	}
	key := strings.ToLower(name)
	elyMu.Lock()
	e := elyCache[key]
	if e != nil && e.busy == nil {
		age := time.Since(e.at)
		if !fresh && (age < elyRetryFail || (e.err == nil && age < elyFresh)) {
			elyMu.Unlock()
			return e.r, e.err
		}
		e = nil
	}
	if e == nil {
		e = &elyEntry{busy: make(chan struct{})}
		elyCache[key] = e
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			r, err := fetchElyBy(ctx, name)
			elyMu.Lock()
			e.r, e.err, e.at = r, err, time.Now()
			close(e.busy)
			e.busy = nil
			elyMu.Unlock()
		}()
	}
	busy := e.busy
	elyMu.Unlock()
	select {
	case <-busy:
	case <-ctx.Done():
		return Remote{}, ctx.Err()
	}
	elyMu.Lock()
	defer elyMu.Unlock()
	return e.r, e.err
}

func fetchElyBy(ctx context.Context, name string) (Remote, error) {
	var r Remote
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, elyURL+"/textures/"+url.PathEscape(name), nil)
	if err != nil {
		return r, err
	}
	req.Header.Set("User-Agent", netx.UserAgent)
	resp, err := netx.Client.Do(req)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return r, nil
	}
	if resp.StatusCode != http.StatusOK {
		return r, fmt.Errorf("Ely.by: HTTP %d", resp.StatusCode)
	}
	var tex map[string]struct {
		URL      string            `json:"url"`
		Metadata map[string]string `json:"metadata"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&tex); err != nil {
		return r, fmt.Errorf("Ely.by: %w", err)
	}
	if t, ok := tex["SKIN"]; ok && t.URL != "" {
		if r.Skin.Skin, err = elyTexture(ctx, t.URL, CheckSkin); err != nil {
			return Remote{}, err
		}
		r.SkinURL, r.Slim = t.URL, t.Metadata["model"] == "slim"
	}
	if t, ok := tex["CAPE"]; ok && t.URL != "" {
		if r.Cape, err = elyTexture(ctx, t.URL, CheckCape); err != nil {
			return Remote{}, err
		}
		r.CapeURL = t.URL
	}
	return r, nil
}

// elyTexture downloads a texture the game will be pointed at, so only from
// the hosts the game is allowed to load skins from.
func elyTexture(ctx context.Context, u string, check func([]byte) error) ([]byte, error) {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || !elyHost(p.Hostname()) {
		return nil, fmt.Errorf("Ely.by: unexpected texture URL %q", u)
	}
	// the API gives http:// links; fetch the same file over https
	if p.Scheme == "http" && elyURL == "https://skinsystem.ely.by" {
		p.Scheme = "https"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", netx.UserAgent)
	resp, err := netx.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ely.by texture: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if err := check(data); err != nil {
		return nil, fmt.Errorf("Ely.by texture: %w", err)
	}
	return data, nil
}

// elyDomains are the texture hosts besides the launcher's own, for the
// game's whitelist (a leading dot also allows subdomains).
var elyDomains = []string{"ely.by", ".ely.by"}

func elyHost(h string) bool {
	h = strings.ToLower(h)
	if h == "127.0.0.1" || h == "localhost" { // the fake server of the tests
		return elyURL != "https://skinsystem.ely.by"
	}
	return h == "ely.by" || strings.HasSuffix(h, ".ely.by")
}

// SamePicture reports whether two PNGs show the same pixels (Ely.by may store
// an uploaded skin with other PNG settings). Fully transparent pixels count
// as equal whatever their colour.
func SamePicture(a, b []byte) bool {
	if a == nil || b == nil {
		return false
	}
	if bytes.Equal(a, b) {
		return true
	}
	ia, err1 := png.Decode(bytes.NewReader(a))
	ib, err2 := png.Decode(bytes.NewReader(b))
	if err1 != nil || err2 != nil || ia.Bounds().Size() != ib.Bounds().Size() {
		return false
	}
	na, nb := toNRGBA(ia), toNRGBA(ib)
	for i := 0; i < len(na.Pix); i += 4 {
		pa, pb := na.Pix[i:i+4], nb.Pix[i:i+4]
		if pa[3] == 0 && pb[3] == 0 {
			continue
		}
		if !bytes.Equal(pa, pb) {
			return false
		}
	}
	return true
}

func toNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

// Shared tells how a player's skin on this PC relates to Ely.by.
type Shared int

const (
	SharedUnknown Shared = iota // not looked up (off, or Ely.by unreachable)
	SharedNone                  // no skin here and none on Ely.by
	SharedElyOnly               // no skin here; the Ely.by one is worn
	SharedYes                   // the skin here is the one on Ely.by
	SharedLocal                 // only this PC has the skin; Ely.by has none
	SharedDiffers               // Ely.by has another skin for the name
)

// Compare tells how local relates to the Ely.by skin r.
func Compare(local Skin, r Remote) Shared {
	switch {
	case local.Skin == nil && r.Skin.Skin == nil:
		return SharedNone
	case local.Skin == nil:
		return SharedElyOnly
	case r.Skin.Skin == nil:
		return SharedLocal
	case SamePicture(local.Skin, r.Skin.Skin):
		return SharedYes
	}
	return SharedDiffers
}
