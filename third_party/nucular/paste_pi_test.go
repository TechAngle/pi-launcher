package nucular

import (
	"testing"

	"github.com/aarzilli/nucular/command"
	"github.com/aarzilli/nucular/rect"
)

// PI Launcher patch: clipboard text is cleaned up for the field it goes in.
func TestPasteText(t *testing.T) {
	digits := func(r rune) bool { return r >= '0' && r <= '9' }
	for _, c := range []struct {
		in     string
		single bool
		filter FilterFunc
		want   string
	}{
		{"hello", true, nil, "hello"},
		{"C:\\Games\\java.exe\r\n", true, nil, "C:\\Games\\java.exe"},
		{"\n  sodium \n", true, nil, "  sodium "},
		{"one\r\ntwo\tthree", true, nil, "one two three"},
		{"one\r\ntwo\rthree\n", false, nil, "one\ntwo\nthree\n"},
		{"a\tb", false, nil, "a\tb"},
		{"bell\a and\x16 del\x7f", true, nil, "bell and del"},
		{"Привіт, світ", true, nil, "Привіт, світ"},
		{"12a3\n", true, digits, "123"},
		{"", true, nil, ""},
	} {
		if got := string(pasteText(c.in, c.single, c.filter)); got != c.want {
			t.Errorf("pasteText(%q, single=%v) = %q, want %q", c.in, c.single, got, c.want)
		}
	}
}

func TestPasteIntoField(t *testing.T) {
	ed := &TextEditor{Flags: EditField, SingleLine: true, Buffer: []rune("ab")}
	ed.Cursor = 1
	ed.Paste("XY\r\n")
	if got := string(ed.Buffer); got != "aXYb" || ed.Cursor != 3 {
		t.Errorf("buffer %q cursor %d, want \"aXYb\" 3", got, ed.Cursor)
	}
}

// PI Launcher patch: a paste or copy requested in a pass that is then
// trashed used to be dropped with the rest of that pass's commands.
func TestTrashedPassKeepsClipboard(t *testing.T) {
	pass := 0
	mw := NewMasterWindow(0, "", func(w *Window) {
		pass++
		w.Row(20).Dynamic(1)
		w.Label("x", "LC")
		if pass == 1 {
			w.GetClipboard()
			w.SetClipboard("copied")
			w.ctx.trashFrame = true
		}
	}).(*masterWindow)
	mw.ctx.Windows[0].Bounds = rect.Rect{W: 400, H: 300}
	mw.ctx.Update()
	if pass != 2 {
		t.Fatalf("update ran %d passes, want 2", pass)
	}
	contextAllCommands(mw.ctx)
	var get, set int
	for _, c := range mw.ctx.cmds {
		switch c.Kind {
		case command.GetClipboardCmd:
			get++
		case command.SetClipboardCmd:
			set++
			if c.Text.String != "copied" {
				t.Errorf("SetClipboard text %q", c.Text.String)
			}
		}
	}
	if get != 1 || set != 1 {
		t.Errorf("drawn frame has %d GetClipboard and %d SetClipboard commands, want 1 and 1", get, set)
	}

	// an ordinary frame doesn't repeat them
	pass = 1
	mw.ctx.Update()
	contextAllCommands(mw.ctx)
	for _, c := range mw.ctx.cmds {
		if c.Kind == command.GetClipboardCmd || c.Kind == command.SetClipboardCmd {
			t.Fatalf("clipboard command %d repeated in the next frame", c.Kind)
		}
	}
}
