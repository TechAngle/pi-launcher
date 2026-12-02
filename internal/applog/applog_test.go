package applog

import (
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitWritesSlogAndStdLog(t *testing.T) {
	dir := t.TempDir()
	closeFn := Init(dir)
	slog.Info("hello", "n", 1)
	log.Print("from std log")
	slog.Debug("hidden")
	closeFn()
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{"level=INFO msg=hello n=1", "from std log"} {
		if !strings.Contains(s, want) {
			t.Errorf("log lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "hidden") {
		t.Error("debug line written at info level")
	}
}

func TestRotation(t *testing.T) {
	p := filepath.Join(t.TempDir(), FileName)
	crashTo(nil)
	r, err := openRotating(p, 100)
	if err != nil {
		t.Fatal(err)
	}
	crashTo(r.f) // like Init: rotation must work while crash output is set
	line := []byte(strings.Repeat("x", 60) + "\n")
	for i := 0; i < 3; i++ {
		if _, err := r.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	r.Close()
	cur, _ := os.ReadFile(p)
	old, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "PILauncher.1.log"))
	if len(cur) != 61 || len(old) != 61 {
		t.Fatalf("current %d bytes, rotated %d bytes", len(cur), len(old))
	}
	// an oversized file is rotated on open
	os.WriteFile(p, make([]byte, 200), 0o644)
	r, _ = openRotating(p, 100)
	defer r.Close()
	if r.size != 0 {
		t.Fatalf("size after open = %d", r.size)
	}
}
