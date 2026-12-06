package discord

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPayload(t *testing.T) {
	a := Activity{
		Details: strings.Repeat("x", 200), State: "Playing on mc.example.net",
		LargeImage: "https://cdn.example/icon.png", LargeText: "Minecraft 1.20.1",
		SmallImage: "logo", SmallText: "PI Launcher",
		Buttons: [2]Button{{Label: "View the modpack", URL: "https://modrinth.com/modpack/x"}, {Label: "no link"}},
	}
	data, _ := json.Marshal(a.payload())
	var got struct {
		Details string
		Assets  map[string]string
		Buttons []map[string]string
	}
	json.Unmarshal(data, &got)
	if n := len([]rune(got.Details)); n != 128 {
		t.Errorf("details: %d characters", n)
	}
	if got.Assets["small_image"] != "logo" || got.Assets["small_text"] != "PI Launcher" || got.Assets["large_image"] != a.LargeImage {
		t.Errorf("assets %v", got.Assets)
	}
	if len(got.Buttons) != 1 || got.Buttons[0]["url"] != "https://modrinth.com/modpack/x" {
		t.Errorf("buttons %v", got.Buttons)
	}
	// nothing optional set: no assets or buttons at all
	data, _ = json.Marshal((&Activity{Details: "a"}).payload())
	if s := string(data); strings.Contains(s, "assets") || strings.Contains(s, "buttons") {
		t.Errorf("empty activity: %s", s)
	}
}
