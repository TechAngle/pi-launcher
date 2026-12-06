//go:build integration

// Run with: go test -tags integration -run TestJavaDownload ./internal/launcher/
// It downloads Mojang's Java 8 (about 40 MB) into a temporary folder.
package launcher

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/config"
	"pi/internal/java"
)

func TestJavaDownload(t *testing.T) {
	dir := t.TempDir()
	os.Setenv("PI_LAUNCHER_HOME", dir)
	config.Load()
	// pretend nothing is installed
	javaMu.Lock()
	javaFound, javaInit = nil, true
	javaMu.Unlock()

	var stages []string
	var last, total int
	rep := func(s *i18n.LocalizeConfig, done, tot int) {
		if len(stages) == 0 || stages[len(stages)-1] != s.MessageID {
			stages = append(stages, s.MessageID)
		}
		last, total = done, tot
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	path, why, err := chooseJava(ctx, nil, 8, rep)
	if err != nil {
		t.Fatal(err)
	}
	if why != "downloaded" || !strings.HasPrefix(path, JavaDir()) {
		t.Fatalf("%s (%s)", path, why)
	}
	if len(stages) != 1 || stages[0] != "stage.java" || total < 50 || last != total {
		t.Errorf("progress: %v %d/%d", stages, last, total)
	}
	js := Javas(ctx)
	if len(js) != 1 || js[0].Major != 8 || js[0].Source != javaSource {
		t.Fatalf("known javas %+v", js)
	}

	// now it is simply picked
	if _, why, err := chooseJava(ctx, nil, 8, nil); err != nil || why != "automatic" {
		t.Fatalf("second time: %s, %v", why, err)
	}
	// and a rescan finds it in the launcher's folder
	if js := ScanJava(ctx); !hasMajor(js, 8, javaSource) {
		t.Errorf("rescan: %+v", js)
	}
	// turned off: no download, and the error says what is missing
	s := config.Get()
	s.NoAutoJava = true
	config.Save(s)
	if _, _, err := chooseJava(ctx, nil, 99, nil); err == nil || !strings.Contains(err.Error(), "99") {
		t.Errorf("auto download off: %v", err)
	}
}

func hasMajor(js []java.Install, major int, source string) bool {
	for _, j := range js {
		if j.Major == major && j.Source == source {
			return true
		}
	}
	return false
}
