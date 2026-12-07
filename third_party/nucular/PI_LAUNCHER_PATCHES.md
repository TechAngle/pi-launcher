# Local copy of nucular

Copied from `github.com/aarzilli/nucular@v0.0.0-20261124151617-37de78906f86`
(MIT, see LICENSE) without `_examples/`, and used through a `replace` in
the project's `go.mod`.

## Patches

- `masterwindow.go`, `drawChanged`: upstream panics with "unknown command"
  when a frame contains clipboard or IME commands (`SetClipboardCmd`,
  `GetClipboardCmd`, `GetPrimarySelectionCmd`, `IMESnippet`,
  `IMESelection`) and otherwise matches the previous frame. Text fields emit
  `IMESelection` when they get focus, so clicking around the launcher could
  crash it. Such frames now count as changed, so they are drawn and the
  action runs.

- `context.go`, `Update`/`clipboardActions`: when a pass of a frame is
  trashed (a scrollbar moved, a popup opened...), upstream throws its
  commands away and lays the frame out again, but the input that caused them
  is used up by then. A paste (Ctrl+V or the "Paste" menu item) or a copy in
  such a frame was lost. The clipboard commands of the trashed pass are now
  carried over to the frame that is drawn.
- `text.go`, `Paste`, and `pi_patches.go` (`pasteText`): upstream inserted the clipboard as
  it was. Text copied with a line break at the end left the cursor on an
  invisible second line of a single-line field (the paste looked like it did
  nothing) and put the break into searches and paths. Single-line fields now
  drop line breaks and tabs around the text and turn those inside into
  spaces; multi-line ones turn Windows line breaks into plain ones; other control
  characters are dropped and the field's `Filter` applies, as when typing.
- `gio.go`, `gio2mobileKey` and `runeToCode`: digits and Space had no key
  codes, and every named key passed its first letter as the rune (Ctrl came
  through as "C"). Digits and Space have codes now and only one-character
  key names are runes, so shortcuts like Ctrl+1 can be recognised.

- `text.go`, `Edit`: the right-click menu's Cut / Copy / Paste did nothing
  on a field that hadn't been clicked into first. Choosing one now makes the
  field the active one. The menu items come from `EditMenu`
  (`pi_patches.go`), so applications can translate them.
- `text.go`, `doEdit`, and `Window.TextEditing` (`pi_patches.go`): an
  application can ask, after its widgets, whether a text field had the
  keyboard in the frame, so that plain keys like Enter or the arrows don't
  also trigger its shortcuts.

Tests: `drawchanged_pi_test.go`, `paste_pi_test.go`.

When upstream fixes these, delete this folder and the `replace` line.
