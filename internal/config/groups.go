package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
)

// Group is a named, coloured group of instances shown on the Instances tab.
// Instances refer to a group by ID, so renaming a group doesn't touch them.
type Group struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"` // "#rrggbb"
	Collapsed bool   `json:"collapsed,omitempty"`
}

// GroupColors are the preset colours offered when creating a group.
var GroupColors = []string{
	"#e84a8a", "#e53935", "#fb8c00", "#fdd835", "#7cb342",
	"#26a69a", "#29b6f6", "#3f51b5", "#8e24aa", "#8d6e63", "#78909c",
}

func groupsPath() string { return filepath.Join(Root(), "groups.json") }

// LoadGroups reads <root>/groups.json (empty if missing or broken).
func LoadGroups() []Group {
	data, err := os.ReadFile(groupsPath())
	if err != nil {
		return nil
	}
	var gs []Group
	if json.Unmarshal(data, &gs) != nil {
		return nil
	}
	out := gs[:0]
	seen := map[string]bool{}
	for _, g := range gs {
		if g.ID == "" || seen[g.ID] {
			continue
		}
		seen[g.ID] = true
		if _, ok := ParseColor(g.Color); !ok {
			g.Color = GroupColors[0]
		}
		out = append(out, g)
	}
	return out
}

// SaveGroups writes the groups in display order.
func SaveGroups(gs []Group) error {
	if gs == nil {
		gs = []Group{}
	}
	data, err := json.MarshalIndent(gs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(groupsPath(), data, 0o644)
}

// NewGroupID returns a random identifier for a new group.
func NewGroupID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ParseColor reads "#rgb" or "#rrggbb" (the "#" is optional).
func ParseColor(s string) (color.RGBA, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.RGBA{}, false
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{b[0], b[1], b[2], 255}, true
}

// FormatColor writes c as "#rrggbb".
func FormatColor(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
