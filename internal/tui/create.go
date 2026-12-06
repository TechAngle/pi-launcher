package tui

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/loaders"
)

const (
	fName = iota
	fFormat
	fMinecraft
	fLoader
	fLoaderVersion
	fSubmit
	fCount
)

type createForm struct {
	field     int
	name      textinput.Model
	nameEdit  bool // the user typed a name; stop suggesting one
	full      bool
	mc        string
	loader    string
	lvs       []string // versions of loader for mc; nil while loading
	lvErr     error
	lv        string
	lvLoading bool
	gen       int // ignores loader version lists that arrive late
}

func (c *createForm) init() {
	c.name = textinput.New()
	c.name.CharLimit = 64
	c.name.Prompt = ""
	c.name.Focus()
	c.loader = loaders.Vanilla
}

func (c *createForm) typing() bool { return c.field == fName }

func (c *createForm) forward(msg tea.Msg) tea.Cmd {
	if c.field != fName {
		return nil
	}
	var cmd tea.Cmd
	c.name, cmd = c.name.Update(msg)
	return cmd
}

func (c *createForm) suggestName() {
	if c.nameEdit {
		return
	}
	n := c.mc
	if c.loader != loaders.Vanilla {
		n += " " + loaders.DisplayName(c.loader)
	}
	c.name.SetValue(strings.TrimSpace(n))
	c.name.CursorEnd()
}

// loadLoaderVersions fetches the versions of the chosen loader for the
// chosen Minecraft version.
func (m *model) loadLoaderVersions() {
	c := &m.create
	c.gen++
	c.lvs, c.lvErr, c.lv = nil, nil, ""
	c.lvLoading = false
	c.suggestName()
	if c.loader == loaders.Vanilla || c.mc == "" {
		return
	}
	c.lvLoading = true
	gen, loader, mc, send := c.gen, c.loader, c.mc, m.send
	go func() {
		vs, err := loaders.Versions(context.Background(), loader, mc)
		send(funcMsg(func(m *model) {
			c := &m.create
			if c.gen != gen {
				return
			}
			c.lvLoading = false
			c.lvs, c.lvErr = vs, err
			if len(vs) > 0 {
				c.lv = vs[0]
			}
		}))
	}()
}

func (c *createForm) key(m *model, k tea.KeyMsg) tea.Cmd {
	s := k.String()
	switch s {
	case "up":
		return c.focus(c.field - 1)
	case "down":
		return c.focus(c.field + 1)
	}
	if c.field == fName {
		if s == "enter" {
			return c.focus(fName + 1)
		}
		before := c.name.Value()
		var cmd tea.Cmd
		c.name, cmd = c.name.Update(k)
		if c.name.Value() != before {
			c.nameEdit = strings.TrimSpace(c.name.Value()) != ""
		}
		return cmd
	}
	delta := 0
	switch s {
	case "left", "h":
		delta = -1
	case "right", "l", " ":
		delta = 1
	}
	switch c.field {
	case fFormat:
		if delta != 0 || s == "enter" {
			c.full = !c.full
		}
	case fLoader:
		if delta == 0 && s == "enter" {
			delta = 1
		}
		if delta != 0 {
			i := 0
			for j, l := range loaders.All {
				if l == c.loader {
					i = j
				}
			}
			c.loader = loaders.All[(i+delta+len(loaders.All))%len(loaders.All)]
			m.loadLoaderVersions()
		}
	case fMinecraft:
		if s == "enter" || delta != 0 {
			return m.pickMinecraft()
		}
	case fLoaderVersion:
		if (s == "enter" || delta != 0) && len(c.lvs) > 0 {
			var items []pickItem
			for _, v := range c.lvs {
				items = append(items, pickItem{label: v, value: v})
			}
			_, cmd := m.openPicker(T("create.loaderVersion"), items, c.lv, func(m *model, it pickItem) {
				m.create.lv = it.value.(string)
			})
			return cmd
		}
	case fSubmit:
		if s == "enter" {
			m.createInstance()
		}
	}
	return nil
}

func (c *createForm) focus(f int) tea.Cmd {
	c.field = max(0, min(fCount-1, f))
	if c.field == fName {
		return c.name.Focus()
	}
	c.name.Blur()
	return nil
}

func (m *model) pickMinecraft() tea.Cmd {
	if m.manifest == nil {
		m.setNotice(T("create.loadingVersions"), true)
		return nil
	}
	build := func() []pickItem {
		var items []pickItem
		for _, v := range m.manifest.Versions {
			if v.Type != "release" && !m.settings.ShowSnapshots {
				continue
			}
			note := v.ReleaseTime.Format("2006-01-02")
			if v.Type != "release" {
				note = T("create.type."+v.Type) + " · " + note
			}
			items = append(items, pickItem{label: v.ID, note: note, value: v.ID})
		}
		return items
	}
	p, cmd := m.openPicker(T("inst.kv.minecraft"), build(), m.create.mc, func(m *model, it pickItem) {
		m.create.mc = it.value.(string)
		m.loadLoaderVersions()
	})
	p.extraHelp = T("tui.help.snapshots")
	p.extra = func(m *model, p *picker, key string) bool {
		if key != "ctrl+s" {
			return false
		}
		m.settings.ShowSnapshots = !m.settings.ShowSnapshots
		m.saveSettings()
		p.items = build()
		p.sel = 0
		return true
	}
	return cmd
}

func (m *model) createInstance() {
	c := &m.create
	name := strings.TrimSpace(c.name.Value())
	if name == "" {
		name = T("create.defaultName")
	}
	if c.loader != loaders.Vanilla && c.lv == "" {
		m.setNotice(T("create.pickLoader"), true)
		return
	}
	format := instance.FormatInstance
	if c.full {
		format = instance.FormatFull
	}
	in, err := instance.New(name, format, c.mc, c.loader, c.lv)
	if err != nil {
		m.setNotice(err.Error(), true)
		return
	}
	m.reloadInstances()
	m.selectDir(in.Dir())
	m.scr = scrInstances
	c.nameEdit = false
	c.suggestName()
	m.startTask(T("task.installing", Args{"Name": in.Name}), func(ctx context.Context, rep func(*i18n.LocalizeConfig, int, int)) error {
		return launcher.Install(ctx, in, rep, nil)
	}, func(m *model, err error) { m.reloadInstances() })
}

func (m *model) selectDir(dir string) {
	for i, in := range m.instances {
		if in.Dir() == dir {
			m.sel = i
		}
	}
}

func (c *createForm) view(m *model) string {
	val := func(f int, s string, choice bool) string {
		if choice {
			s = "‹ " + s + " ›"
		}
		if c.field == f {
			return stSel.Render(" " + s + " ")
		}
		return " " + s + " "
	}
	format := T("create.formatInstance")
	if c.full {
		format = T("create.formatFull")
	}
	mc := c.mc
	if mc == "" {
		mc = T("create.loadingVersions")
	}
	lv := c.lv
	switch {
	case c.loader == loaders.Vanilla:
		lv = "—"
	case c.lvLoading:
		lv = T("common.loading")
	case c.lvErr != nil:
		lv = stErr.Render(c.lvErr.Error())
	case len(c.lvs) == 0:
		lv = stErr.Render(T("create.loaderUnavailable", Args{"Loader": loaders.DisplayName(c.loader), "Minecraft": c.mc}))
	}
	name := c.name.View()
	if c.field == fName {
		name = stAccent.Render("› ") + name
	} else {
		name = " " + c.name.Value()
	}
	rows := [][2]string{
		{T("create.name"), name},
		{T("inst.kv.format"), val(fFormat, format, true)},
		{T("inst.kv.minecraft"), val(fMinecraft, mc+" ▾", false)},
		{T("inst.kv.loader"), val(fLoader, loaders.DisplayName(c.loader), true)},
		{T("create.loaderVersion"), val(fLoaderVersion, lv+map[bool]string{true: " ▾"}[len(c.lvs) > 0], false)},
	}
	keyW := 0
	for _, r := range rows {
		keyW = max(keyW, len([]rune(r[0])))
	}
	var b strings.Builder
	b.WriteString(stBold.Render(T("create.title")) + "\n\n")
	for _, r := range rows {
		b.WriteString(" " + stDim.Render(pad(r[0], keyW)) + "  " + r[1] + "\n")
	}
	b.WriteString("\n " + pad("", keyW) + "  " + val(fSubmit, "✚ "+T("create.submit"), false) + "\n\n")
	b.WriteString(wrap(m, stDim, T("create.formatHint")) + "\n")
	return b.String()
}
