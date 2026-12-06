//go:build integration

// Run with: go test -tags integration ./internal/tui/
// It uses the network: the version list, Fabric versions, a Modrinth search
// and the start of an install, which is cancelled.

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestNetwork(t *testing.T) {
	m, sent := newModel(t, "en")
	var lock = make(chan struct{}, 1)
	lock <- struct{}{}
	inner := m.send
	m.send = func(msg tea.Msg) { <-lock; inner(msg); lock <- struct{}{} }
	take := func() []tea.Msg { <-lock; s := *sent; *sent = nil; lock <- struct{}{}; return s }
	wait := func(what string, cond func() bool) {
		deadline := time.Now().Add(90 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatalf("timeout: %s; notice %q\n%s", what, m.notice, m.View())
			}
			time.Sleep(50 * time.Millisecond)
			for _, msg := range take() {
				m.Update(msg)
			}
		}
	}
	// DUMP=<folder> saves the screens for a look
	dump := func(name string) {
		if d := os.Getenv("DUMP"); d != "" {
			os.WriteFile(filepath.Join(d, name+".txt"), []byte(m.View()), 0o644)
		}
	}

	go m.startup()
	wait("manifest", func() bool { return m.manifest != nil })
	press(m, "2")
	dump("create0")
	press(m, "down", "down", "down", "right") // loader → fabric
	wait("fabric versions", func() bool { return !m.create.lvLoading })
	if len(m.create.lvs) == 0 || !strings.Contains(m.create.name.Value(), "Fabric") {
		t.Fatalf("fabric versions %v name %q err %v", len(m.create.lvs), m.create.name.Value(), m.create.lvErr)
	}
	dump("create1")
	press(m, "up", "enter") // minecraft picker
	press(m, "1", ".", "2", "0", ".", "1")
	dump("mcpicker")
	press(m, "enter")
	wait("fabric for 1.20.1", func() bool { return !m.create.lvLoading })
	if m.create.mc != "1.20.1" || m.create.lv == "" {
		t.Fatalf("mc %q lv %q", m.create.mc, m.create.lv)
	}
	dump("create2")

	press(m, "3")
	wait("modrinth", func() bool { return !m.browse.loading })
	if len(m.browse.results) == 0 {
		t.Fatalf("no packs: %v", m.browse.err)
	}
	dump("modrinth0")
	press(m, "/", "f", "a", "b", "u", "l", "o", "u", "s", "l", "y", " ", "o", "p", "t", "i", "m", "i", "z", "e", "d", "enter")
	wait("search", func() bool { return !m.browse.loading })
	dump("modrinth1")
	press(m, "enter")
	wait("pack versions", func() bool { return m.picker != nil })
	dump("packversions")
	press(m, "esc")

	// a task, cancelled
	press(m, "2", "down", "down", "down", "down", "down", "enter") // create & install
	if m.task == nil {
		t.Fatalf("no task: %q", m.notice)
	}
	wait("progress", func() bool { return m.task != nil && m.task.total > 1 })
	dump("task")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	wait("cancel", func() bool { return m.task == nil })
	dump("cancelled")
	if !strings.Contains(m.notice, "cancelled") {
		t.Errorf("notice %q", m.notice)
	}
	for _, in := range m.instances {
		in.Delete()
	}
}
