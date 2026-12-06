package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type pickItem struct {
	label, note string
	value       any
}

// picker is a filterable list shown over the screen.
type picker struct {
	title  string
	items  []pickItem
	filter textinput.Model
	sel    int
	pick   func(m *model, it pickItem)
	// extra handles keys the list doesn't use; it reports whether it did.
	extra     func(m *model, p *picker, key string) bool
	extraHelp string
}

func (m *model) openPicker(title string, items []pickItem, current any, pick func(m *model, it pickItem)) (*picker, tea.Cmd) {
	p := &picker{title: title, items: items, pick: pick}
	p.filter = textinput.New()
	p.filter.Prompt = "/ "
	p.filter.Placeholder = T("tui.typeToFilter")
	for i, it := range items {
		if it.value == current {
			p.sel = i
		}
	}
	m.picker = p
	return p, p.filter.Focus()
}

func (p *picker) shown() []pickItem {
	f := strings.ToLower(strings.TrimSpace(p.filter.Value()))
	if f == "" {
		return p.items
	}
	var out []pickItem
	for _, it := range p.items {
		if strings.Contains(strings.ToLower(it.label+" "+it.note), f) {
			out = append(out, it)
		}
	}
	return out
}

func (p *picker) key(m *model, k tea.KeyMsg) tea.Cmd {
	s := k.String()
	list := p.shown()
	switch s {
	case "esc":
		m.picker = nil
		return nil
	case "enter":
		if p.sel < len(list) {
			m.picker = nil
			p.pick(m, list[p.sel])
		}
		return nil
	case "up":
		p.sel--
	case "down":
		p.sel++
	case "pgup":
		p.sel -= 10
	case "pgdown":
		p.sel += 10
	case "home":
		p.sel = 0
	case "end":
		p.sel = len(list) - 1
	default:
		if p.extra != nil && p.extra(m, p, s) {
			return nil
		}
		before := p.filter.Value()
		var cmd tea.Cmd
		p.filter, cmd = p.filter.Update(k)
		if p.filter.Value() != before {
			p.sel = 0
		}
		return cmd
	}
	p.sel = max(0, min(p.sel, len(p.shown())-1))
	return nil
}

func (p *picker) view(m *model, h int) string {
	list := p.shown()
	var b strings.Builder
	b.WriteString(stBold.Render(p.title) + stDim.Render("  ("+strconv.Itoa(len(list))+")") + "\n")
	b.WriteString(p.filter.View() + "\n\n")
	rows := h - 3
	top := listWindow(p.sel, len(list), rows)
	labelW := 0
	for _, it := range list {
		labelW = max(labelW, len([]rune(it.label)))
	}
	labelW = min(labelW, m.w/2)
	for i := top; i < len(list) && i < top+rows; i++ {
		it := list[i]
		row := " " + pad(truncate(it.label, labelW), labelW) + " "
		if i == p.sel {
			row = stSel.Render(row)
		}
		if it.note != "" {
			row += "  " + stDim.Render(it.note)
		}
		b.WriteString(row + "\n")
	}
	if len(list) == 0 {
		b.WriteString(stDim.Render(" " + T("browse.nothing")))
	}
	return b.String()
}

func (p *picker) help() string {
	h := T("tui.help.picker")
	if p.extraHelp != "" {
		h = p.extraHelp + "  ·  " + h
	}
	return h
}
