package skins

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"pi/internal/config"
	"pi/internal/mojang"
)

// The skin server speaks the parts of the Yggdrasil API that authlib-injector
// and the game use (https://github.com/yushijinhun/authlib-injector/wiki):
// the metadata, player profiles with signed textures, the textures, the
// join/hasJoined pair, name lookups, and the minecraftservices calls of newer
// versions. Every name is an offline player with the vanilla offline UUID,
// so worlds keep their player data whether skins are on or off.

type server struct {
	url  string
	key  *rsa.PrivateKey
	meta []byte

	mu       sync.Mutex
	names    map[string]string // undashed UUID -> name
	textures map[string][]byte // sha256 -> PNG
}

var (
	srvOnce sync.Once
	srv     *server
	srvErr  error
)

// Serve starts the skin server (once per launcher run) and returns its URL.
func Serve() (string, error) {
	srvOnce.Do(func() { srv, srvErr = start() })
	if srvErr != nil {
		return "", srvErr
	}
	return srv.url, nil
}

func start() (*server, error) {
	key, err := sharedKey()
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &server{
		url:      "http://" + ln.Addr().String() + "/",
		key:      key,
		names:    map[string]string{},
		textures: map[string][]byte{},
	}
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	s.meta, _ = json.Marshal(map[string]any{
		"meta": map[string]any{
			"serverName":                  "PI Launcher",
			"implementationName":          "PI Launcher",
			"implementationVersion":       "1",
			"feature.legacy_skin_api":     true,
			"feature.no_mojang_namespace": true,
		},
		"skinDomains":        append([]string{"127.0.0.1", "localhost"}, elyDomains...),
		"signaturePublickey": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})),
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.root)
	mux.HandleFunc("GET /sessionserver/session/minecraft/profile/{uuid}", s.profile)
	mux.HandleFunc("POST /sessionserver/session/minecraft/join", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /sessionserver/session/minecraft/hasJoined", s.hasJoined)
	mux.HandleFunc("POST /api/profiles/minecraft", s.lookup)
	mux.HandleFunc("GET /textures/{hash}", s.texture)
	mux.HandleFunc("GET /skins/MinecraftSkins/{file}", s.legacy(false))
	mux.HandleFunc("GET /skins/MinecraftCloaks/{file}", s.legacy(true))
	mux.HandleFunc("GET /minecraftservices/player/attributes", s.attributes)
	mux.HandleFunc("GET /minecraftservices/privacy/blocklist", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"blockedProfiles": []string{}})
	})
	mux.HandleFunc("GET /minecraftservices/publickeys", s.publicKeys)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		slog.Debug("skins: unhandled request", "method", r.Method, "path", r.URL.Path)
		http.NotFound(w, r)
	})
	go func() {
		err := (&http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}).Serve(ln)
		slog.Error("skins: server stopped", "err", err)
	}()
	slog.Info("skins: server started", "url", s.url)
	return s, nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func undash(uuid string) string { return strings.ToLower(strings.ReplaceAll(uuid, "-", "")) }

// remember records a player name so its UUID can be looked up later.
func (s *server) remember(name string) string {
	id := undash(mojang.OfflineUUID(name))
	s.mu.Lock()
	s.names[id] = name
	s.mu.Unlock()
	return id
}

// nameOf finds the player name of an offline UUID among the accounts, the
// players with skins and the names seen before.
func (s *server) nameOf(id string) (string, bool) {
	id = undash(id)
	s.mu.Lock()
	name, ok := s.names[id]
	s.mu.Unlock()
	if ok {
		return name, true
	}
	for _, n := range append(config.Get().Accounts, Players()...) {
		if s.remember(n) == id {
			return n, true
		}
	}
	return "", false
}

func (s *server) root(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(s.meta)
}

// textureURL registers a PNG and returns its URL. The game caches textures
// by the last part of the URL, so it is the content hash.
func (s *server) textureURL(png []byte) string {
	h := sha256.Sum256(png)
	hash := hex.EncodeToString(h[:])
	s.mu.Lock()
	s.textures[hash] = png
	s.mu.Unlock()
	return s.url + "textures/" + hash
}

// wear is what name wears in the game and where the game gets it: the skin
// and cape set on this PC, else the ones on Ely.by. A skin set here that is
// also on Ely.by is given with its Ely.by URL, which works on every PC (a
// LAN host passes the URLs on to the players who join).
func (s *server) wear(name string) (sk Skin, skinURL, capeURL string) {
	sk = Load(name)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	r, err := ElyBy(ctx, name, false)
	cancel()
	if err != nil {
		slog.Warn("skins: Ely.by lookup failed", "player", name, "err", err)
	}
	switch {
	case sk.Skin != nil && SamePicture(sk.Skin, r.Skin.Skin):
		skinURL = r.SkinURL
	case sk.Skin != nil:
		skinURL = s.textureURL(sk.Skin)
	case r.Skin.Skin != nil:
		sk.Skin, sk.Slim, skinURL = r.Skin.Skin, r.Slim, r.SkinURL
	}
	switch {
	case sk.Cape != nil && SamePicture(sk.Cape, r.Cape):
		capeURL = r.CapeURL
	case sk.Cape != nil:
		capeURL = s.textureURL(sk.Cape)
	case r.Cape != nil:
		sk.Cape, capeURL = r.Cape, r.CapeURL
	}
	return sk, skinURL, capeURL
}

// profileJSON is the session server's profile of name; signed if asked.
func (s *server) profileJSON(name string, signed bool) map[string]any {
	id := s.remember(name)
	sk, skinURL, capeURL := s.wear(name)
	tex := map[string]any{}
	if skinURL != "" {
		t := map[string]any{"url": skinURL}
		if sk.Slim {
			t["metadata"] = map[string]string{"model": "slim"}
		}
		tex["SKIN"] = t
	}
	if capeURL != "" {
		tex["CAPE"] = map[string]any{"url": capeURL}
	}
	payload := map[string]any{
		"timestamp":   time.Now().UnixMilli(),
		"profileId":   id,
		"profileName": name,
		"textures":    tex,
	}
	if signed {
		payload["signatureRequired"] = true
	}
	data, _ := json.Marshal(payload)
	prop := map[string]string{"name": "textures", "value": base64.StdEncoding.EncodeToString(data)}
	if signed {
		prop["signature"] = s.sign(prop["value"])
	}
	return map[string]any{"id": id, "name": name, "properties": []any{prop}}
}

func (s *server) sign(value string) string {
	h := sha1.Sum([]byte(value))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA1, h[:])
	if err != nil {
		slog.Error("skins: can't sign", "err", err)
		return ""
	}
	return base64.StdEncoding.EncodeToString(sig)
}

func (s *server) profile(w http.ResponseWriter, r *http.Request) {
	name, ok := s.nameOf(r.PathValue("uuid"))
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	slog.Debug("skins: profile", "player", name)
	writeJSON(w, s.profileJSON(name, r.URL.Query().Get("unsigned") == "false"))
}

// hasJoined lets everyone in: players are offline, so a LAN game opened by
// this launcher accepts friends whatever launcher they use.
func (s *server) hasJoined(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("username")
	if name == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	slog.Info("skins: player joined a LAN game", "player", name)
	writeJSON(w, s.profileJSON(name, true))
}

func (s *server) lookup(w http.ResponseWriter, r *http.Request) {
	var names []string
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&names); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out := []map[string]string{}
	for _, n := range names {
		if n != "" {
			out = append(out, map[string]string{"id": s.remember(n), "name": n})
		}
	}
	writeJSON(w, out)
}

func (s *server) texture(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	png, ok := s.textures[r.PathValue("hash")]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}

// legacy serves the skin URLs of versions older than 1.7.6.
func (s *server) legacy(cape bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(r.PathValue("file"), ".png")
		sk, _, _ := s.wear(name)
		png := sk.Skin
		if cape {
			png = sk.Cape
		}
		if png == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}
}

func (s *server) attributes(w http.ResponseWriter, r *http.Request) {
	on := map[string]bool{"enabled": true}
	writeJSON(w, map[string]any{
		"privileges": map[string]any{
			"onlineChat":        on,
			"multiplayerServer": on,
			"multiplayerRealms": map[string]bool{"enabled": false},
			"telemetry":         map[string]bool{"enabled": false},
		},
		"profanityFilterPreferences": map[string]bool{"profanityFilterOn": false},
	})
}

// publicKeys is what versions from 1.20.2 use to check the textures signature.
func (s *server) publicKeys(w http.ResponseWriter, r *http.Request) {
	pub, _ := x509.MarshalPKIXPublicKey(&s.key.PublicKey)
	k := []map[string]string{{"publicKey": base64.StdEncoding.EncodeToString(pub)}}
	writeJSON(w, map[string]any{"profilePropertyKeys": k, "playerCertificateKeys": k})
}
