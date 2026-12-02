package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetPortable(t *testing.T) {
	m := PortableMarker()
	if m == "" {
		t.Skip("no executable path")
	}
	if PortableEnabled() {
		t.Skip("portable.txt already next to the test binary")
	}
	defer os.Remove(m)
	if err := SetPortable(true); err != nil {
		t.Fatal(err)
	}
	if !PortableEnabled() {
		t.Fatal("marker not created")
	}
	if PortableDir() != filepath.Join(filepath.Dir(m), "data") {
		t.Errorf("PortableDir = %s", PortableDir())
	}
	if err := SetPortable(false); err != nil || PortableEnabled() {
		t.Fatalf("disable: %v", err)
	}
	if err := SetPortable(false); err != nil {
		t.Fatalf("disable twice: %v", err)
	}
}
