package gui

import "testing"

func TestMoveSelection(t *testing.T) {
	a := &App{instOrder: []string{"a", "b", "c"}}
	for _, step := range []struct {
		d    int
		from string // "" keeps the current selection
		want string
	}{
		{1, "", "a"},       // nothing selected: down picks the first
		{1, "", "b"},       //
		{5, "", "c"},       // stops at the end
		{-1, "", "b"},      //
		{-9, "", "a"},      // stops at the start
		{-1, "gone", "c"},  // selection not in the list: up picks the last
		{1, "folded", "a"}, // (an instance in a folded group isn't listed)
	} {
		if step.from != "" {
			a.selInst = step.from
		}
		a.moveSelection(step.d)
		if a.selInst != step.want {
			t.Fatalf("move %d: selected %q, want %q", step.d, a.selInst, step.want)
		}
	}

	empty := &App{selInst: "x"}
	empty.moveSelection(1)
	if empty.selInst != "x" {
		t.Errorf("empty list changed the selection to %q", empty.selInst)
	}
}
