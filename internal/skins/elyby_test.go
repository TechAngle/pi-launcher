package skins

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"sync"
	"testing"

	"pi/internal/config"
)

// fakeEly plays Ely.by's skin system: /textures/{name} and the PNGs.
var fakeEly = &elyFake{players: map[string]elyPlayer{}, files: map[string][]byte{}}

type elyFake struct {
	mu       sync.Mutex
	players  map[string]elyPlayer // lower-case name
	files    map[string][]byte    // path → PNG
	requests int
}

type elyPlayer struct {
	skin, cape []byte
	slim       bool
}

func (f *elyFake) set(name string, p elyPlayer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.players[strings.ToLower(name)] = p
	f.files["/storage/skins/"+strings.ToLower(name)+".png"] = p.skin
	f.files["/storage/cloaks/"+strings.ToLower(name)+".png"] = p.cape
}

func (f *elyFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name, ok := strings.CutPrefix(r.URL.Path, "/textures/"); ok {
		f.requests++
		p, ok := f.players[strings.ToLower(name)]
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		base := "http://" + r.Host + "/storage/"
		tex := map[string]any{}
		if p.skin != nil {
			t := map[string]any{"url": base + "skins/" + strings.ToLower(name) + ".png"}
			if p.slim {
				t["metadata"] = map[string]string{"model": "slim"}
			}
			tex["SKIN"] = t
		}
		if p.cape != nil {
			tex["CAPE"] = map[string]any{"url": base + "cloaks/" + strings.ToLower(name) + ".png"}
		}
		json.NewEncoder(w).Encode(tex)
		return
	}
	if data := f.files[r.URL.Path]; data != nil {
		w.Write(data)
		return
	}
	http.NotFound(w, r)
}

// skinPNG is a 64×64 skin of one colour; compress picks the PNG settings,
// so the same pixels can be stored as different files.
func skinPNG(t *testing.T, c color.NRGBA, compress png.CompressionLevel) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []byte{c.R, c.G, c.B, c.A})
	}
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: compress}).Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestElyBy(t *testing.T) {
	red := skinPNG(t, color.NRGBA{200, 0, 0, 255}, png.DefaultCompression)
	fakeEly.set("Ely_Red", elyPlayer{skin: red, cape: pngOf(t, 64, 32), slim: true})
	ctx := context.Background()

	r, err := ElyBy(ctx, "ely_red", false)
	if err != nil || !r.Found() || !bytes.Equal(r.Skin.Skin, red) || !r.Slim || r.Cape == nil {
		t.Fatalf("got %+v, %v", r.SkinURL, err)
	}
	if !strings.HasSuffix(r.SkinURL, "/storage/skins/ely_red.png") || r.CapeURL == "" {
		t.Errorf("URLs %q %q", r.SkinURL, r.CapeURL)
	}
	// looked up once, then cached
	fakeEly.mu.Lock()
	n := fakeEly.requests
	fakeEly.mu.Unlock()
	ElyBy(ctx, "Ely_Red", false)
	fakeEly.mu.Lock()
	if fakeEly.requests != n {
		t.Errorf("not cached: %d requests, then %d", n, fakeEly.requests)
	}
	fakeEly.mu.Unlock()
	if r, _ := ElyBy(ctx, "Ely_Red", true); !r.Found() {
		t.Error("fresh lookup lost the skin")
	}

	if r, err := ElyBy(ctx, "Nobody_There", false); err != nil || r.Found() {
		t.Errorf("unknown player: %+v, %v", r, err)
	}

	cfg := config.Get()
	cfg.NoElyBy = true
	config.Save(cfg)
	if r, _ := ElyBy(ctx, "Ely_Red", false); r.Found() || ElyByEnabled() {
		t.Error("looked up with Ely.by off")
	}
	cfg.NoElyBy = false
	config.Save(cfg)
}

func TestElyTextureHosts(t *testing.T) {
	for h, want := range map[string]bool{"ely.by": true, "skins.ely.by": true, "ely.by.evil.com": false, "evilely.by": false} {
		if got := elyHost(h); got != want {
			t.Errorf("%s: %v", h, got)
		}
	}
}

func TestCompare(t *testing.T) {
	red := skinPNG(t, color.NRGBA{200, 0, 0, 255}, png.DefaultCompression)
	redAgain := skinPNG(t, color.NRGBA{200, 0, 0, 255}, png.NoCompression)
	blue := skinPNG(t, color.NRGBA{0, 0, 200, 255}, png.DefaultCompression)
	if bytes.Equal(red, redAgain) || !SamePicture(red, redAgain) || SamePicture(red, blue) {
		t.Fatal("SamePicture")
	}
	// see-through pixels match whatever colour they keep
	if !SamePicture(skinPNG(t, color.NRGBA{1, 2, 3, 0}, 0), skinPNG(t, color.NRGBA{9, 9, 9, 0}, 0)) {
		t.Error("transparent pixels differ")
	}
	ely := Remote{Skin: Skin{Skin: red}}
	for _, c := range []struct {
		local Skin
		r     Remote
		want  Shared
	}{
		{Skin{}, Remote{}, SharedNone},
		{Skin{}, ely, SharedElyOnly},
		{Skin{Skin: redAgain}, ely, SharedYes},
		{Skin{Skin: blue}, ely, SharedDiffers},
		{Skin{Skin: blue}, Remote{}, SharedLocal},
	} {
		if got := Compare(c.local, c.r); got != c.want {
			t.Errorf("Compare: %v, want %v", got, c.want)
		}
	}
}

// The skin server dresses players without a skin here in their Ely.by one,
// and gives a skin that is also on Ely.by with the Ely.by URL.
func TestServerElyBy(t *testing.T) {
	green := skinPNG(t, color.NRGBA{0, 160, 0, 255}, png.DefaultCompression)
	fakeEly.set("Ely_Green", elyPlayer{skin: green})
	base, err := Serve()
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Domains []string `json:"skinDomains"`
	}
	_, data := get(t, base)
	json.Unmarshal(data, &meta)
	if !strings.Contains(strings.Join(meta.Domains, " "), ".ely.by") {
		t.Errorf("skin domains %v", meta.Domains)
	}

	skinURL := func() string {
		t.Helper()
		code, data := get(t, base+"sessionserver/session/minecraft/hasJoined?username=Ely_Green&serverId=x")
		if code != http.StatusOK {
			t.Fatalf("hasJoined: status %d", code)
		}
		var prof struct{ Properties []struct{ Value string } }
		json.Unmarshal(data, &prof)
		raw, _ := base64.StdEncoding.DecodeString(prof.Properties[0].Value)
		var tex struct {
			Textures map[string]struct{ URL string }
		}
		json.Unmarshal(raw, &tex)
		return tex.Textures["SKIN"].URL
	}
	if u := skinURL(); !strings.HasSuffix(u, "/storage/skins/ely_green.png") {
		t.Errorf("no skin here: %q, want the Ely.by URL", u)
	}
	// the same pixels set here, as another file: still the Ely.by URL
	if err := SetSkin("Ely_Green", skinPNG(t, color.NRGBA{0, 160, 0, 255}, png.NoCompression), false); err != nil {
		t.Fatal(err)
	}
	defer RemoveSkin("Ely_Green")
	if u := skinURL(); !strings.HasSuffix(u, "/storage/skins/ely_green.png") {
		t.Errorf("same skin here: %q, want the Ely.by URL", u)
	}
	// another skin here: the launcher's own URL
	SetSkin("Ely_Green", skinPNG(t, color.NRGBA{9, 9, 9, 255}, png.DefaultCompression), false)
	if u := skinURL(); !strings.HasPrefix(u, base+"textures/") {
		t.Errorf("own skin here: %q", u)
	}
	// the legacy URLs serve the Ely.by skin too
	RemoveSkin("Ely_Green")
	if code, data := get(t, base+"skins/MinecraftSkins/Ely_Green.png"); code != http.StatusOK || !bytes.Equal(data, green) {
		t.Errorf("legacy: status %d", code)
	}
}
