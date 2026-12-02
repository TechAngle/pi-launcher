//go:build integration

// Run with: go test -tags integration ./internal/platform/
package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pi/internal/instance"
	"pi/internal/loaders"
)

func TestLoaderVersions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, c := range []struct{ loader, mc string }{
		{loaders.Fabric, "1.20.1"}, {loaders.Quilt, "1.20.1"}, {loaders.Forge, "1.20.1"}, {loaders.NeoForge, "1.21.1"},
	} {
		vs, err := loaders.Versions(ctx, c.loader, c.mc)
		if err != nil || len(vs) == 0 {
			t.Errorf("%s %s: %v (%d versions)", c.loader, c.mc, err, len(vs))
			continue
		}
		t.Logf("%s %s: newest %s (%d)", c.loader, c.mc, vs[0], len(vs))
	}
}

func TestModrinthInstallWithDeps(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	t.Setenv("PI_LAUNCHER_HOME", t.TempDir())
	in, err := instance.New("test", instance.FormatInstance, "1.20.1", loaders.Fabric, "")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Modrinth{}.Search(ctx, KindMod, "mod menu", "1.20.1", loaders.Fabric, 0)
	if err != nil || len(res) == 0 {
		t.Fatalf("search: %v", err)
	}
	t.Logf("first hit: %s (%s)", res[0].Title, res[0].ID)
	// Sodium Extra requires Sodium
	if err := (Modrinth{}).InstallModWithDeps(ctx, in, "sodium-extra", "Sodium Extra", KindMod, func(s string) { t.Log(s) }); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(in.GameDir(), "mods"))
	if len(ents) < 2 {
		t.Fatalf("expected mod + dependency, got %d files", len(ents))
	}
	for _, e := range ents {
		t.Log("installed", e.Name())
	}
	ups, err := CheckModUpdates(ctx, in, "")
	if err != nil || len(ups) != 0 {
		t.Fatalf("fresh install should have no updates: %v %v", ups, err)
	}
	if _, err := (CurseForge{}).Search(ctx, KindMod, "jei", "", "", 0); err != ErrNoKey {
		t.Fatalf("expected ErrNoKey, got %v", err)
	}
}
