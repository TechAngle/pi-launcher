package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/platform"
)

// browseState is the Modrinth modpack search.
type browseState struct {
	search  textinput.Model
	query   string // of the results shown
	results []platform.Project
	sel     int
	loading bool
	more    bool // the last page was full, so there may be more
	err     error
	gen     int
	started bool
	full    bool // install format
}

const pageSize = 30

func (b *browseState) init() {
	b.search = textinput.New()
	b.search.Prompt = ""
	b.search.Placeholder = T("tui.searchHint")
	b.search.CharLimit = 100
}

func (b *browseState) typing() bool { return b.search.Focused() }

func (b *browseState) forward(msg tea.Msg) tea.Cmd {
	if !b.search.Focused() {
		return nil
	}
	var cmd tea.Cmd
	b.search, cmd = b.search.Update(msg)
	return cmd
}

func (m *model) runSearch(q string, more bool) {
	b := &m.browse
	b.gen++
	gen, send := b.gen, m.send
	offset := 0
	if more {
		offset = len(b.results)
	} else {
		b.results, b.sel, b.query = nil, 0, q
	}
	b.loading, b.err = true, nil
	go func() {
		res, err := platform.Modrinth{}.Search(context.Background(), platform.KindModpack, q, "", "", offset)
		send(funcMsg(func(m *model) {
			b := &m.browse
			if b.gen != gen {
				return
			}
			b.loading, b.err = false, err
			b.results = append(b.results, res...)
			b.more = err == nil && len(res) >= pageSize
		}))
	}()
}

func (b *browseState) key(m *model, k tea.KeyMsg) tea.Cmd {
	s := k.String()
	if b.search.Focused() {
		switch s {
		case "enter":
			b.search.Blur()
			m.runSearch(strings.TrimSpace(b.search.Value()), false)
		case "esc":
			b.search.Blur()
		case "down":
			b.search.Blur()
		default:
			var cmd tea.Cmd
			b.search, cmd = b.search.Update(k)
			return cmd
		}
		return nil
	}
	switch s {
	case "/", "s":
		return b.search.Focus()
	case "up", "k":
		if b.sel > 0 {
			b.sel--
		} else {
			return b.search.Focus()
		}
	case "down", "j":
		if b.sel < len(b.results)-1 {
			b.sel++
		}
		if b.sel >= len(b.results)-3 && b.more && !b.loading {
			m.runSearch(b.query, true)
		}
	case "f":
		b.full = !b.full
	case "r":
		m.runSearch(b.query, false)
	case "enter", "i":
		if b.sel < len(b.results) {
			m.pickPackVersion(b.results[b.sel])
		}
	}
	return nil
}

func (m *model) pickPackVersion(p platform.Project) {
	m.setNotice(T("browse.loadingVersions"), false)
	send := m.send
	go func() {
		files, err := platform.Modrinth{}.Files(context.Background(), p.ID, "", "")
		send(funcMsg(func(m *model) {
			if err != nil {
				m.setNotice(err.Error(), true)
				return
			}
			if len(files) == 0 {
				m.setNotice(T("browse.nothing"), true)
				return
			}
			m.notice = ""
			var items []pickItem
			for _, f := range files {
				note := ""
				if !f.Published.IsZero() {
					note = f.Published.Format("2006-01-02")
				}
				items = append(items, pickItem{label: f.Label(), note: note, value: f})
			}
			m.openPicker(T("tui.packVersion", Args{"Pack": p.Title}), items, nil, func(m *model, it pickItem) {
				m.installPack(p, it.value.(platform.File))
			})
		}))
	}()
}

func (m *model) installPack(p platform.Project, f platform.File) {
	if m.task != nil {
		m.setNotice(T("tui.busy", Args{"Task": m.task.title}), true)
		return
	}
	format := instance.FormatInstance
	if m.browse.full {
		format = instance.FormatFull
	}
	mc := "unknown"
	if len(f.GameVersions) > 0 {
		mc = f.GameVersions[0]
	}
	in, err := instance.New(p.Title, format, mc, "vanilla", "")
	if err != nil {
		m.setNotice(err.Error(), true)
		return
	}
	in.Source = instance.SourceModrinth
	in.PackProjectID = p.ID
	in.CheckUpdates = true
	in.Save()
	m.reloadInstances()
	m.selectDir(in.Dir())
	m.scr = scrInstances
	workers := m.settings.Downloads
	m.startTask(T("task.installing", Args{"Name": in.Name}), func(ctx context.Context, rep func(*i18n.LocalizeConfig, int, int)) error {
		if err := (platform.Modrinth{}).InstallPack(ctx, in, f, workers, rep); err != nil {
			return err
		}
		return launcher.Install(ctx, in, rep, nil)
	}, func(m *model, err error) { m.reloadInstances() })
}

func (b *browseState) view(m *model, h int) string {
	var out strings.Builder
	search := b.search.View()
	if b.search.Focused() {
		search = stAccent.Render("› ") + search
	} else if b.search.Value() == "" {
		search = "  " + stDim.Render(T("tui.searchHint"))
	} else {
		search = "  " + b.search.Value()
	}
	format := T("browse.formatInstance")
	if b.full {
		format = T("browse.formatFull")
	}
	out.WriteString(stBold.Render(T("browse.title", Args{"Source": "Modrinth"})) + "   " +
		stDim.Render(T("inst.kv.format")+": ") + format + "\n")
	out.WriteString(T("browse.search") + " " + search + "\n\n")

	rowsH := h - 3
	switch {
	case b.err != nil && len(b.results) == 0:
		out.WriteString(stErr.Render(b.err.Error()))
		return out.String()
	case b.loading && len(b.results) == 0:
		out.WriteString(stDim.Render(T("common.searching")))
		return out.String()
	case len(b.results) == 0:
		out.WriteString(stDim.Render(T("browse.nothing")))
		return out.String()
	}
	listW := min(40, m.w*2/5)
	top := listWindow(b.sel, len(b.results), rowsH)
	var rows []string
	for i := top; i < len(b.results) && i < top+rowsH; i++ {
		t := " " + truncate(b.results[i].Title, listW-2) + " "
		if i == b.sel && !b.search.Focused() {
			t = stSel.Render(pad(t, listW))
		}
		rows = append(rows, t)
	}
	if b.loading {
		rows = append(rows, stDim.Render(" "+T("browse.loadingMore")))
	}
	list := lipgloss.NewStyle().Width(listW).Render(strings.Join(rows, "\n"))
	p := b.results[min(b.sel, len(b.results)-1)]
	dw := max(10, m.w-listW-3)
	desc := stBold.Render(p.Title) + "\n" +
		stDim.Render(T("browse.byLine", Args{"Author": p.Author, "Downloads": humanCount(p.Downloads)})) + "\n\n" +
		lipgloss.NewStyle().Width(dw).Render(p.Description)
	if len(p.Categories) > 0 {
		desc += "\n\n" + stDim.Render(strings.Join(p.Categories, " · "))
	}
	desc += "\n\n" + stDim.Render(T("browse.count", Args{"Count": len(b.results)}))
	return out.String() + lipgloss.JoinHorizontal(lipgloss.Top, list, stDim.Render(" │ "), lipgloss.NewStyle().Width(dw).Render(desc))
}

func (b *browseState) help() string {
	if b.search.Focused() {
		return T("tui.help.input")
	}
	return T("tui.help.modrinth")
}

func humanCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
