package nucular

import (
	"testing"

	"github.com/aarzilli/nucular/command"
)

// PI Launcher patch: identical frames holding clipboard/IME commands used to
// panic with "unknown command" in drawChanged.
func TestDrawChangedActionCommands(t *testing.T) {
	for _, k := range []command.CommandKind{command.SetClipboardCmd, command.GetClipboardCmd, command.GetPrimarySelectionCmd, command.IMESnippet, command.IMESelection} {
		w := &masterWindowCommon{ctx: &context{}}
		frame := []command.Command{{Kind: command.ScissorCmd}, {Kind: k}}
		w.ctx.finalCmds.Commands = frame
		w.prevCmds = append([]command.Command(nil), frame...)
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("kind %d: panic %v", k, r)
				}
			}()
			if !w.drawChanged() {
				t.Errorf("kind %d: frame with an action must count as changed", k)
			}
		}()
	}
	// plain identical frames are still recognised as unchanged
	w := &masterWindowCommon{ctx: &context{}}
	frame := []command.Command{{Kind: command.ScissorCmd}, {Kind: command.TextCmd}}
	w.ctx.finalCmds.Commands = frame
	w.prevCmds = append([]command.Command(nil), frame...)
	if w.drawChanged() {
		t.Error("identical drawing frames reported as changed")
	}
}
