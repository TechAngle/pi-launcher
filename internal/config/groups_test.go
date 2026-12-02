package config

import "testing"

func TestParseColor(t *testing.T) {
	for in, want := range map[string]string{"#e84a8a": "#e84a8a", "29B6F6": "#29b6f6", "#abc": "#aabbcc"} {
		c, ok := ParseColor(in)
		if !ok || FormatColor(c) != want {
			t.Errorf("%s: got %s %v", in, FormatColor(c), ok)
		}
	}
	for _, bad := range []string{"", "#12345", "#gggggg", "red"} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestGroupsRoundTrip(t *testing.T) {
	mu.Lock()
	old := rootDir
	rootDir = t.TempDir()
	mu.Unlock()
	defer func() { mu.Lock(); rootDir = old; mu.Unlock() }()

	if gs := LoadGroups(); len(gs) != 0 {
		t.Fatal("expected no groups")
	}
	in := []Group{{ID: "x", Name: "A", Color: "#010203"}, {ID: "x", Name: "dup"}, {ID: "y", Name: "B", Color: "zz!", Collapsed: true}}
	if err := SaveGroups(in); err != nil {
		t.Fatal(err)
	}
	gs := LoadGroups()
	if len(gs) != 2 || gs[0].Name != "A" || gs[1].Color != GroupColors[0] || !gs[1].Collapsed {
		t.Fatalf("got %+v", gs)
	}
}
