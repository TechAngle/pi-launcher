// Package skins gives offline players their own skins and capes.
//
// The launcher keeps a skin (and optionally a cape) per player name and
// serves them from a small Yggdrasil-compatible server on 127.0.0.1. Games
// started with skins enabled get the authlib-injector Java agent pointed at
// that server, so Minecraft asks it, not Mojang, for the players' textures.
package skins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"pi/internal/config"
)

// Dir is the folder with the skins, one subfolder per player name.
func Dir() string { return filepath.Join(config.Root(), "skins") }

func playerDir(name string) string { return filepath.Join(Dir(), strings.ToLower(name)) }

// PlayerDir is the folder with name's skin.png and cape.png.
func PlayerDir(name string) string { return playerDir(name) }

// Skin is what a player wears. Skin and Cape are PNG files; nil when unset.
type Skin struct {
	Skin []byte
	Cape []byte
	// Slim selects the "Alex" model with 3 pixel wide arms.
	Slim bool
}

type info struct {
	Slim bool `json:"slim"`
}

// Load returns the player's skin and cape; both nil when none are set.
func Load(name string) Skin {
	d := playerDir(name)
	var s Skin
	s.Skin, _ = os.ReadFile(filepath.Join(d, "skin.png"))
	s.Cape, _ = os.ReadFile(filepath.Join(d, "cape.png"))
	if data, err := os.ReadFile(filepath.Join(d, "skin.json")); err == nil {
		var i info
		if json.Unmarshal(data, &i) == nil {
			s.Slim = i.Slim
		}
	}
	return s
}

// Has reports whether the player has a skin or a cape.
func Has(name string) bool {
	s := Load(name)
	return s.Skin != nil || s.Cape != nil
}

// Players lists the names that have a skin or cape folder (in lower case).
func Players() []string {
	ents, _ := os.ReadDir(Dir())
	var out []string
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// ErrNotPNG is returned for files that aren't PNG images.
var ErrNotPNG = errors.New("not a PNG image")

// SizeError is returned for an image of a size Minecraft can't use.
type SizeError struct {
	Cape          bool
	Width, Height int
}

func (e *SizeError) Error() string {
	if e.Cape {
		return fmt.Sprintf("a cape must be 64×32 pixels (or 22×17), not %d×%d", e.Width, e.Height)
	}
	return fmt.Sprintf("a skin must be 64×64 or 64×32 pixels, not %d×%d", e.Width, e.Height)
}

// CheckSkin verifies that data is a PNG skin Minecraft accepts.
func CheckSkin(data []byte) error {
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ErrNotPNG
	}
	if c.Width != 64 || (c.Height != 64 && c.Height != 32) {
		return &SizeError{false, c.Width, c.Height}
	}
	return nil
}

// CheckCape verifies that data is a PNG cape.
func CheckCape(data []byte) error {
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ErrNotPNG
	}
	ok := (c.Width == 22 && c.Height == 17) || (c.Width >= 64 && c.Width <= 2048 && c.Width == 2*c.Height && c.Width%64 == 0)
	if !ok {
		return &SizeError{true, c.Width, c.Height}
	}
	return nil
}

// SetSkin stores the player's skin.
func SetSkin(name string, data []byte, slim bool) error {
	if err := CheckSkin(data); err != nil {
		return err
	}
	if err := write(name, "skin.png", data); err != nil {
		return err
	}
	slog.Info("skin set", "player", name, "slim", slim, "bytes", len(data))
	return SetSlim(name, slim)
}

// SetSlim switches the player's model between classic and slim.
func SetSlim(name string, slim bool) error {
	data, _ := json.Marshal(info{Slim: slim})
	return write(name, "skin.json", data)
}

// SetCape stores the player's cape.
func SetCape(name string, data []byte) error {
	if err := CheckCape(data); err != nil {
		return err
	}
	slog.Info("cape set", "player", name, "bytes", len(data))
	return write(name, "cape.png", data)
}

// RemoveSkin goes back to the default skin.
func RemoveSkin(name string) error {
	slog.Info("skin removed", "player", name)
	return remove(name, "skin.png", "skin.json")
}

// RemoveCape takes the cape off.
func RemoveCape(name string) error {
	slog.Info("cape removed", "player", name)
	return remove(name, "cape.png")
}

func write(name, file string, data []byte) error {
	d := playerDir(name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(d, file+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(d, file))
}

func remove(name string, files ...string) error {
	d := playerDir(name)
	for _, f := range files {
		if err := os.Remove(filepath.Join(d, f)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	os.Remove(d) // only when empty
	return nil
}
