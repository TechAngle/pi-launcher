package gui

import (
	"fmt"
	"image/color"
	"log/slog"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/rect"
	nstyle "github.com/aarzilli/nucular/style"
	"golang.org/x/mobile/event/mouse"

	"pi/internal/config"
	"pi/internal/instance"
)

// Instance groups: named, coloured sections on the Instances tab.

type groupsState struct {
	list       []config.Group
	editing    bool // the details pane shows the group editor
	restFolded bool // "Ungrouped" section folded (not saved)

	newName *nucular.TextEditor
	newCol  string
	names   map[string]*nucular.TextEditor // per group ID
	hexes   map[string]*nucular.TextEditor
}

func (g *groupsState) load() {
	g.list = config.LoadGroups()
	if g.newName == nil {
		g.newName = newField("")
		g.newCol = config.GroupColors[0]
	}
	g.names, g.hexes = map[string]*nucular.TextEditor{}, map[string]*nucular.TextEditor{}
	for _, gr := range g.list {
		g.names[gr.ID] = newField(gr.Name)
		g.hexes[gr.ID] = newField(gr.Color)
	}
}

func (g *groupsState) find(id string) *config.Group {
	for i := range g.list {
		if g.list[i].ID == id {
			return &g.list[i]
		}
	}
	return nil
}

func (a *App) saveGroups() {
	if err := config.SaveGroups(a.groups.list); err != nil {
		a.noticeLocked(T("groups.saveError", Args{"Error": err.Error()}), true)
		return
	}
	slog.Debug("groups saved", "count", len(a.groups.list))
}

func groupColor(gr *config.Group) color.RGBA {
	c, _ := config.ParseColor(gr.Color)
	return c
}

// instanceList draws the instances grouped under coloured headers, in the
// order of the groups; instances without a (known) group come last.
func (a *App) instanceList(lw *nucular.Window) {
	a.instOrder = a.instOrder[:0]
	byGroup := map[string][]*instance.Instance{}
	for _, in := range a.instances {
		id := in.Group
		if a.groups.find(id) == nil {
			id = ""
		}
		byGroup[id] = append(byGroup[id], in)
	}
	for i := range a.groups.list {
		gr := &a.groups.list[i]
		if a.groupHeader(lw, gr.Name, groupColor(gr), len(byGroup[gr.ID]), gr.Collapsed) {
			gr.Collapsed = !gr.Collapsed
			a.saveGroups()
		}
		if !gr.Collapsed {
			for _, in := range byGroup[gr.ID] {
				a.instanceRow(lw, in)
			}
		}
	}
	if rest := byGroup[""]; len(rest) > 0 {
		if len(a.groups.list) > 0 {
			if a.groupHeader(lw, T("groups.ungrouped"), a.pal.Dim, len(rest), a.groups.restFolded) {
				a.groups.restFolded = !a.groups.restFolded
			}
		}
		if !a.groups.restFolded || len(a.groups.list) == 0 {
			for _, in := range rest {
				a.instanceRow(lw, in)
			}
		}
	}
}

func (a *App) instanceRow(lw *nucular.Window, in *instance.Instance) {
	a.instOrder = append(a.instOrder, in.Dir())
	lw.Row(26).Dynamic(1)
	sel := in.Dir() == a.selInst
	mark := "  "
	if s := a.sessions[in.Dir()]; s != nil && s.Running() {
		mark = "● "
	} else if a.packUpdates[in.Dir()] != nil {
		mark = "↑ "
	}
	if lw.SelectableLabel(mark+in.Name, "LC", &sel) {
		a.selInst = in.Dir()
		a.groups.editing = false
	}
	lw.Row(18).Dynamic(1)
	lw.LabelColored(fmt.Sprintf("     %s · %s · %s", in.MCVersion, in.LoaderLabel(), in.Format), "LC", a.pal.Dim)
}

// groupHeader draws a coloured bar with the group name and instance count;
// it returns true when clicked (collapse / expand).
func (a *App) groupHeader(w *nucular.Window, name string, col color.RGBA, n int, collapsed bool) bool {
	w.Row(28).Dynamic(1)
	bounds, out := w.Custom(nstyle.WidgetStateInactive)
	if out == nil {
		return false
	}
	bg := col
	bg.A = 255
	tint := mix(a.pal.Bg, bg, 0.18)
	out.FillRect(bounds, uint16(a.sc(4)), tint)
	out.FillRect(rect.Rect{X: bounds.X, Y: bounds.Y, W: a.sc(5), H: bounds.H}, 0, bg)
	arrow := "▼ "
	if collapsed {
		arrow = "▶ "
	}
	face := a.wnd.Style().Font
	tb := bounds
	tb.X += a.sc(12)
	tb.W -= a.sc(12)
	tb.Y += (tb.H - nucular.FontHeight(face)) / 2
	label := fmt.Sprintf("%s%s  (%d)", arrow, name, n)
	out.DrawText(tb, label, face, readableOn(tint, bg, a.pal.Text))
	return w.Input().Mouse.IsClickInRect(mouse.ButtonLeft, bounds)
}

// readableOn returns the group colour for the header text when it contrasts
// enough with the tinted background, otherwise the normal text colour.
func readableOn(bg, col, text color.RGBA) color.RGBA {
	d := luminance(bg) - luminance(col)
	if d < 0 {
		d = -d
	}
	if d >= 0.35 {
		return col
	}
	return text
}

// swatch draws a clickable colour square; selected ones get a frame.
func (a *App) swatch(w *nucular.Window, c color.RGBA, selected bool) bool {
	bounds, out := w.Custom(nstyle.WidgetStateInactive)
	if out == nil {
		return false
	}
	if selected {
		out.FillRect(bounds, uint16(a.sc(3)), a.pal.Text)
		bounds = rect.Rect{X: bounds.X + a.sc(2), Y: bounds.Y + a.sc(2), W: bounds.W - a.sc(4), H: bounds.H - a.sc(4)}
	}
	out.FillRect(bounds, uint16(a.sc(3)), c)
	return w.Input().Mouse.IsClickInRect(mouse.ButtonLeft, bounds)
}

// colorRow draws the preset swatches; returns the picked colour or "".
func (a *App) colorRow(w *nucular.Window, cur string) string {
	widths := []int{130}
	for range config.GroupColors {
		widths = append(widths, 24)
	}
	w.Row(24).Static(widths...)
	w.LabelColored(T("groups.colour"), "LC", a.pal.Dim)
	picked := ""
	for _, hex := range config.GroupColors {
		c, _ := config.ParseColor(hex)
		if a.swatch(w, c, hex == cur) {
			picked = hex
		}
	}
	return picked
}

// groupEditor is shown in the details pane of the Instances tab.
func (a *App) groupEditor(w *nucular.Window) {
	g := &a.groups
	a.heading(w, T("groups.title"))
	a.hint(w, 0, T("groups.hint"), a.pal.Dim)

	// new group
	w.Row(10).Dynamic(1)
	w.Spacing(1)
	a.heading(w, T("groups.new"))
	w.Row(28).Static(130, 0, 120)
	w.LabelColored(T("create.name"), "LC", a.pal.Dim)
	ev := g.newName.Edit(w)
	if (w.ButtonText(T("groups.create")) || ev&nucular.EditCommitted != 0) && fieldText(g.newName) != "" {
		gr := config.Group{ID: config.NewGroupID(), Name: fieldText(g.newName), Color: g.newCol}
		slog.Info("group created", "group", gr.Name, "color", gr.Color)
		g.list = append(g.list, gr)
		g.names[gr.ID], g.hexes[gr.ID] = newField(gr.Name), newField(gr.Color)
		setField(g.newName, "")
		g.newCol = config.GroupColors[len(g.list)%len(config.GroupColors)]
		a.saveGroups()
		// put the selected instance into it right away if it has no group
		if in := a.selected(); in != nil && g.find(in.Group) == nil {
			in.Group = gr.ID
			in.Save()
		}
	}
	if c := a.colorRow(w, g.newCol); c != "" {
		g.newCol = c
	}

	// existing groups
	if len(g.list) > 0 {
		w.Row(10).Dynamic(1)
		w.Spacing(1)
		a.heading(w, T("groups.list"))
	}
	del, move, dir := -1, -1, 0
	for i := range g.list {
		gr := &g.list[i]
		count := 0
		for _, in := range a.instances {
			if in.Group == gr.ID {
				count++
			}
		}
		w.Row(8).Dynamic(1)
		w.Spacing(1)
		a.groupHeader(w, gr.Name, groupColor(gr), count, false)

		w.Row(28).Static(130, 0, 90)
		w.LabelColored(T("create.name"), "LC", a.pal.Dim)
		ev := g.names[gr.ID].Edit(w)
		if (w.ButtonText(T("groups.rename")) || ev&nucular.EditCommitted != 0) && fieldText(g.names[gr.ID]) != "" {
			gr.Name = fieldText(g.names[gr.ID])
			a.saveGroups()
		}
		if c := a.colorRow(w, gr.Color); c != "" {
			gr.Color = c
			setField(g.hexes[gr.ID], c)
			a.saveGroups()
		}
		w.Row(28).Static(130, 110, 70, 44, 44, 0, 90)
		w.LabelColored(T("groups.customColour"), "LC", a.pal.Dim)
		ev = g.hexes[gr.ID].Edit(w)
		if w.ButtonText(T("groups.set")) || ev&nucular.EditCommitted != 0 {
			if c, ok := config.ParseColor(fieldText(g.hexes[gr.ID])); ok {
				gr.Color = config.FormatColor(c)
				setField(g.hexes[gr.ID], gr.Color)
				a.saveGroups()
			} else {
				a.noticeLocked(T("groups.badColour"), true)
			}
		}
		if w.ButtonText("▲") && i > 0 {
			move, dir = i, -1
		}
		if w.ButtonText("▼") && i < len(g.list)-1 {
			move, dir = i, 1
		}
		w.Spacing(1)
		if w.ButtonText(T("common.delete")) {
			del = i
		}
	}
	if move >= 0 {
		g.list[move], g.list[move+dir] = g.list[move+dir], g.list[move]
		a.saveGroups()
	}
	if del >= 0 {
		gr := g.list[del]
		a.askConfirm(T("groups.deleteTitle"), T("groups.deleteConfirm", Args{"Group": gr.Name}), func() {
			slog.Info("group deleted", "group", gr.Name)
			kept := g.list[:0]
			for _, x := range g.list {
				if x.ID != gr.ID {
					kept = append(kept, x)
				}
			}
			g.list = kept
			for _, in := range a.instances {
				if in.Group == gr.ID {
					in.Group = ""
					in.Save()
				}
			}
			a.saveGroups()
		})
	}

	w.Row(14).Dynamic(1)
	w.Spacing(1)
	w.Row(30).Static(160)
	if w.ButtonText(T("common.done")) {
		g.editing = false
	}
}

// groupPicker is the "Group" row in the instance settings.
func (a *App) groupPicker(w *nucular.Window, in *instance.Instance) {
	w.Row(28).Static(130, 300, 120)
	w.LabelColored(T("groups.group"), "LC", a.pal.Dim)
	items := []string{T("groups.none")}
	sel := 0
	for i, gr := range a.groups.list {
		items = append(items, gr.Name)
		if gr.ID == in.Group {
			sel = i + 1
		}
	}
	if n := comboList(w, a, items, sel); n != sel {
		if n == 0 {
			in.Group = ""
		} else {
			in.Group = a.groups.list[n-1].ID
		}
		in.Save()
	}
	if w.ButtonText(T("groups.edit")) {
		a.groups.editing = true
	}
}
