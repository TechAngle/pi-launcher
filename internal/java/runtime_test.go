package java

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

const testIndex = `{
 "windows-x64": {
  "java-runtime-beta":  [{"availability":{"progress":100},"manifest":{"url":"https://x/beta"},"version":{"name":"17.0.21.1-1","released":"2026-01-01T00:00:00Z"}}],
  "java-runtime-gamma": [{"availability":{"progress":100},"manifest":{"url":"https://x/gamma"},"version":{"name":"17.0.21.1-1","released":"2026-01-01T00:00:00Z"}}],
  "java-runtime-gamma-snapshot": [{"availability":{"progress":100},"manifest":{"url":"https://x/snap"},"version":{"name":"17.0.99","released":"2027-01-01T00:00:00Z"}}],
  "java-runtime-delta": [{"availability":{"progress":100},"manifest":{"url":"https://x/delta"},"version":{"name":"21.0.13.1-1","released":"2026-11-30T00:00:00Z"}}],
  "java-runtime-epsilon": [{"availability":{"progress":50},"manifest":{"url":"https://x/eps"},"version":{"name":"25.0.5","released":"2026-11-30T00:00:00Z"}}],
  "jre-legacy": [{"availability":{"progress":100},"manifest":{"url":"https://x/legacy"},"version":{"name":"8u51","released":"2015-01-01T00:00:00Z"}}],
  "minecraft-java-exe": [{"availability":{"progress":100},"manifest":{"url":"https://x/exe"},"version":{"name":"14","released":"2015-01-01T00:00:00Z"}}]
 },
 "windows-arm64": {
  "java-runtime-delta": [{"availability":{"progress":100},"manifest":{"url":"https://x/delta-arm"},"version":{"name":"21.0.13.1-1","released":"2026-11-30T00:00:00Z"}}],
  "jre-legacy": []
 }
}`

func TestPickRuntimes(t *testing.T) {
	var idx map[string]map[string][]indexEntry
	if err := json.Unmarshal([]byte(testIndex), &idx); err != nil {
		t.Fatal(err)
	}
	got := map[int]string{}
	for _, r := range pickRuntimes(idx, []string{"windows-x64"}) {
		got[r.Major] = r.Component
	}
	want := map[int]string{8: "jre-legacy", 17: "java-runtime-gamma", 21: "java-runtime-delta"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v (no snapshots, half-rolled-out builds or the old launcher)", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("Java %d: %q, want %q", k, got[k], v)
		}
	}

	// Windows on ARM: native 21, x64 Java 8 and 17 because there is no ARM build
	plats := map[int]string{}
	for _, r := range pickRuntimes(idx, []string{"windows-arm64", "windows-x64"}) {
		plats[r.Major] = r.Platform
	}
	if plats[21] != "windows-arm64" || plats[8] != "windows-x64" || plats[17] != "windows-x64" {
		t.Errorf("platforms %v", plats)
	}
}

func TestWithin(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "java-runtime-delta")
	for _, ok := range []string{"bin/java.exe", "lib/security/cacerts", "legal"} {
		if _, err := within(dir, ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"../evil.exe", "bin/../../evil.exe", ".."} {
		if _, err := within(dir, bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
