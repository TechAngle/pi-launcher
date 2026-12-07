package nucular

import "strings"

// pasteText prepares clipboard text for a text field.
//
// PI Launcher patch: upstream inserted the clipboard as it was. Text copied
// with a line break at the end (a whole line from an editor, a terminal or
// a spreadsheet cell) put the cursor on an invisible second line of a
// single-line field, so the paste looked like it did nothing, and the break
// ended up in the search or the path. Line breaks and tabs around the text
// are dropped in a single-line field and those inside become spaces; Windows
// line breaks become "\n" in a multi-line one. Other control characters are
// dropped, and the field's Filter applies as when typing.
func pasteText(s string, singleLine bool, filter FilterFunc) []rune {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if singleLine {
		s = strings.Trim(s, "\r\n\t")
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case singleLine && (r == '\n' || r == '\r' || r == '\t'):
			r = ' '
		case r == '\r':
			r = '\n'
		case r == '\n' || r == '\t':
		case r < 0x20 || r == 0x7f:
			continue
		}
		if filter != nil && !filter(r) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// TextEditing reports whether a text field took the keyboard in the frame
// being built, so far: called after the widgets, it tells an application
// whether plain keys (Enter, arrows, letters) went to a text field and must
// not trigger its shortcuts.
//
// PI Launcher patch.
func (win *Window) TextEditing() bool { return win.ctx.editing }

// EditMenu holds the items of a text field's right-click menu, for
// applications to translate.
//
// PI Launcher patch: upstream had them in English only.
var EditMenu = struct{ Cut, Copy, Paste, Find string }{"Cut", "Copy", "Paste", "Find..."}
