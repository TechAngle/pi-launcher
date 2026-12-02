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

When upstream fixes this, delete this folder and the `replace` line.
