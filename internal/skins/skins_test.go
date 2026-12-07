package skins

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"pi/internal/mojang"
)

func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "pil-skins")
	os.Setenv("PI_LAUNCHER_HOME", dir)
	fake := httptest.NewServer(http.HandlerFunc(fakeEly.serve))
	elyURL = fake.URL // never the real Ely.by
	code := m.Run()
	fake.Close()
	os.RemoveAll(dir)
	os.Exit(code)
}

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestStore(t *testing.T) {
	if err := SetSkin("Bob", pngOf(t, 64, 48), false); err == nil {
		t.Error("64×48 skin accepted")
	}
	if err := SetSkin("Bob", []byte("nope"), false); err == nil {
		t.Error("non-PNG accepted")
	}
	if err := SetCape("Bob", pngOf(t, 64, 64)); err == nil {
		t.Error("square cape accepted")
	}
	skin, cape := pngOf(t, 64, 64), pngOf(t, 64, 32)
	if err := SetSkin("Bob", skin, true); err != nil {
		t.Fatal(err)
	}
	if err := SetCape("bob", cape); err != nil { // names ignore case
		t.Fatal(err)
	}
	s := Load("BOB")
	if !bytes.Equal(s.Skin, skin) || !bytes.Equal(s.Cape, cape) || !s.Slim {
		t.Fatalf("loaded %d/%d bytes, slim %v", len(s.Skin), len(s.Cape), s.Slim)
	}
	RemoveSkin("Bob")
	RemoveCape("Bob")
	if Has("Bob") {
		t.Error("still has a skin after removing")
	}
	if len(Players()) != 0 {
		t.Errorf("folders left: %v", Players())
	}
}

func get(t *testing.T, url string) (int, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func TestServer(t *testing.T) {
	skin := pngOf(t, 64, 64)
	if err := SetSkin("Alex_1", skin, true); err != nil {
		t.Fatal(err)
	}
	defer RemoveSkin("Alex_1")
	base, err := Serve()
	if err != nil {
		t.Fatal(err)
	}

	// metadata with the public key
	_, data := get(t, base)
	var meta struct {
		Key string `json:"signaturePublickey"`
	}
	json.Unmarshal(data, &meta)
	blk, _ := pem.Decode([]byte(meta.Key))
	if blk == nil {
		t.Fatalf("no public key in %s", data)
	}
	pub, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	// signed profile of a player found through the skins folder
	id := strings.ReplaceAll(mojang.OfflineUUID("alex_1"), "-", "") // the folder name is lower case
	code, _ := get(t, base+"sessionserver/session/minecraft/profile/"+id+"?unsigned=false")
	if code != http.StatusOK {
		t.Fatalf("profile status %d", code)
	}
	id = strings.ReplaceAll(mojang.OfflineUUID("Alex_1"), "-", "")
	if code, _ := get(t, base+"sessionserver/session/minecraft/profile/"+id); code != http.StatusNoContent {
		t.Fatalf("unknown exact name: status %d", code)
	}
	// once the game looked the name up, its UUID is known
	resp, err := http.Post(base+"api/profiles/minecraft", "application/json", strings.NewReader(`["Alex_1"]`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	code, data = get(t, base+"sessionserver/session/minecraft/profile/"+id+"?unsigned=false")
	if code != http.StatusOK {
		t.Fatalf("profile status %d", code)
	}
	var prof struct {
		ID         string
		Name       string
		Properties []struct{ Name, Value, Signature string }
	}
	if err := json.Unmarshal(data, &prof); err != nil || prof.Name != "Alex_1" || prof.ID != id || len(prof.Properties) != 1 {
		t.Fatalf("profile %s (%v)", data, err)
	}
	p := prof.Properties[0]
	sig, _ := base64.StdEncoding.DecodeString(p.Signature)
	h := sha1.Sum([]byte(p.Value))
	if err := rsa.VerifyPKCS1v15(pub.(*rsa.PublicKey), crypto.SHA1, h[:], sig); err != nil {
		t.Fatalf("signature: %v", err)
	}
	raw, _ := base64.StdEncoding.DecodeString(p.Value)
	var tex struct {
		Textures map[string]struct {
			URL      string
			Metadata map[string]string
		}
	}
	json.Unmarshal(raw, &tex)
	s := tex.Textures["SKIN"]
	if s.Metadata["model"] != "slim" || tex.Textures["CAPE"].URL != "" {
		t.Fatalf("textures %s", raw)
	}
	if code, data := get(t, s.URL); code != http.StatusOK || !bytes.Equal(data, skin) {
		t.Fatalf("texture: status %d, %d bytes", code, len(data))
	}
	if code, data := get(t, base+"skins/MinecraftSkins/Alex_1.png"); code != http.StatusOK || !bytes.Equal(data, skin) {
		t.Fatalf("legacy skin: status %d", code)
	}
	if code, _ := get(t, base+"skins/MinecraftCloaks/Alex_1.png"); code != http.StatusNotFound {
		t.Fatalf("legacy cape: status %d", code)
	}
}

func TestAgent(t *testing.T) {
	args, err := JVMArgs()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(args[0], "-javaagent:") || !strings.Contains(args[0], "authlib-injector.jar=http://127.0.0.1:") {
		t.Fatalf("args %v", args)
	}
	if len(agentJar) < 100_000 {
		t.Fatalf("bundled jar is only %d bytes", len(agentJar))
	}
}
