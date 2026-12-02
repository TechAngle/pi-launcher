package gui

import (
	"context"
	"strings"

	"github.com/aarzilli/nucular"

	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/loaders"
	"pi/internal/mojang"
)

type createState struct {
	name       *nucular.TextEditor
	filter     *nucular.TextEditor
	format     string
	snapshots  bool
	oldAlpha   bool
	manifest   *mojang.Manifest
	mc         string
	loader     string
	loaderVers []string
	loaderSel  int
	loaderKey  string // mc+loader of the fetched list
	loading    bool
	loaderErr  string
	nameEdited bool
}

func (c *createState) init() {
	c.name = newField("")
	c.filter = newField("")
	c.format = instance.FormatInstance
	c.loader = loaders.Vanilla
}

func (c *createState) setManifest(m *mojang.Manifest) {
	c.manifest = m
	if c.mc == "" {
		c.mc = m.Latest.Release
	}
}

func (a *App) createTab(w *nucular.Window) {
	c := &a.create
	a.heading(w, "Create a new instance")

	w.Row(28).Static(130, 0)
	w.LabelColored("Name", "LC", a.pal.Dim)
	before := string(c.name.Buffer)
	c.name.Edit(w)
	if string(c.name.Buffer) != before {
		c.nameEdited = true
	}
	if !c.nameEdited || fieldText(c.name) == "" {
		c.nameEdited = false
		setField(c.name, a.defaultName())
	}

	w.Row(28).Static(130, 280, 280)
	w.LabelColored("Format", "LC", a.pal.Dim)
	if w.OptionText("Instance (game files only)", c.format == instance.FormatInstance) {
		c.format = instance.FormatInstance
	}
	if w.OptionText("Full (standalone version copy)", c.format == instance.FormatFull) {
		c.format = instance.FormatFull
	}
	w.Row(36).Static(130, 0)
	w.Spacing(1)
	w.LabelWrapColored("Instance shares versions/libraries/assets with other instances; Full keeps a complete separate copy inside the instance folder. The format cannot be changed later.", a.pal.Dim)

	w.Row(28).Static(130, 0)
	w.LabelColored("Loader", "LC", a.pal.Dim)
	w.Row(28).Static(130, 100, 100, 100, 100, 110)
	w.Spacing(1)
	for _, l := range loaders.All {
		if w.OptionText(loaders.DisplayName(l), c.loader == l) && c.loader != l {
			c.loader = l
		}
	}

	if c.loader != loaders.Vanilla {
		key := c.mc + "|" + c.loader
		if key != c.loaderKey && !c.loading && c.mc != "" {
			c.loaderKey = key
			c.loading = true
			c.loaderVers, c.loaderSel, c.loaderErr = nil, 0, ""
			mc, ld := c.mc, c.loader
			go func() {
				vs, err := loaders.Versions(context.Background(), ld, mc)
				a.mu.Lock()
				c.loading = false
				if c.loaderKey == mc+"|"+ld {
					c.loaderVers = vs
					if err != nil {
						c.loaderErr = err.Error()
					} else if len(vs) == 0 {
						c.loaderErr = loaders.DisplayName(ld) + " is not available for " + mc
					}
				}
				a.mu.Unlock()
				a.wnd.Changed()
			}()
		}
		w.Row(28).Static(130, 0)
		w.LabelColored("Loader version", "LC", a.pal.Dim)
		switch {
		case c.loading:
			w.Label("Loading…", "LC")
		case c.loaderErr != "":
			w.LabelColored(c.loaderErr, "LC", a.pal.Err)
		default:
			c.loaderSel = comboList(w, a, c.loaderVers, c.loaderSel)
		}
	}

	w.Row(28).Static(130, 220, 120, 160)
	w.LabelColored("Minecraft", "LC", a.pal.Dim)
	c.filter.Edit(w)
	w.CheckboxText("Snapshots", &c.snapshots)
	w.CheckboxText("Old alpha/beta", &c.oldAlpha)

	listH := w.LayoutAvailableHeight() - a.sc(60)
	if listH < a.sc(120) {
		listH = a.sc(120)
	}
	w.RowScaled(listH).Static(130, 0)
	w.Spacing(1)
	if lw := w.GroupBegin("mc-versions", nucular.WindowBorder); lw != nil {
		if c.manifest == nil {
			lw.Row(24).Dynamic(1)
			lw.Label("Loading version list…", "LC")
		} else {
			flt := strings.ToLower(fieldText(c.filter))
			for _, v := range c.manifest.Versions {
				switch v.Type {
				case "snapshot":
					if !c.snapshots {
						continue
					}
				case "old_alpha", "old_beta":
					if !c.oldAlpha {
						continue
					}
				}
				if flt != "" && !strings.Contains(strings.ToLower(v.ID), flt) {
					continue
				}
				lw.Row(22).Static(200, 0)
				sel := c.mc == v.ID
				if lw.SelectableLabel(v.ID, "LC", &sel) {
					c.mc = v.ID
				}
				lw.LabelColored(v.Type+"  "+v.ReleaseTime.Format("2006-01-02"), "LC", a.pal.Dim)
			}
		}
		lw.GroupEnd()
	}

	w.Row(36).Static(130, 260)
	w.Spacing(1)
	if w.ButtonText("Create & install") {
		a.createInstance()
	}
}

func (a *App) defaultName() string {
	c := &a.create
	if c.mc == "" {
		return "New instance"
	}
	if c.loader == loaders.Vanilla {
		return c.mc
	}
	return c.mc + " " + loaders.DisplayName(c.loader)
}

func (a *App) createInstance() {
	c := &a.create
	lv := ""
	if c.loader != loaders.Vanilla {
		if len(c.loaderVers) == 0 {
			a.noticeLocked("Pick a loader version first", true)
			return
		}
		lv = c.loaderVers[c.loaderSel]
	}
	in, err := instance.New(fieldText(c.name), c.format, c.mc, c.loader, lv)
	if err != nil {
		a.noticeLocked(err.Error(), true)
		return
	}
	a.reloadInstances()
	a.selInst = in.Dir()
	a.tab = tabInstances
	c.nameEdited = false
	a.startTask("Installing "+in.Name, func(ctx context.Context, rep func(string, int, int)) error {
		return launcher.Install(ctx, in, rep, nil)
	}, nil)
}
