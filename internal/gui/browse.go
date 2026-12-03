package gui

import (
	"context"
	"image"
	"strings"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/rect"

	"pi/internal/config"
	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/platform"
	"pi/internal/richdoc"
)

// searchPage is how many results one request returns (both APIs allow 30+).
const searchPage = 30

// cfMaxIndex: CurseForge refuses index+pageSize above 10 000.
const cfMaxIndex = 10000

type browseState struct {
	source   string
	query    *nucular.TextEditor
	mcFilter *nucular.TextEditor
	instName *nucular.TextEditor
	format   string

	results     []platform.Project
	selected    int
	loading     bool // first page
	loadingMore bool // next pages (infinite scroll)
	hasMore     bool
	offset      int // results requested so far
	gen         int // bumps on every new search; stale pages are dropped
	err         string
	moreErr     string
	searched    bool
	resetList   bool

	files     []platform.File
	fileSel   int
	filesFor  string
	filesErr  string
	filesBusy bool
	checkUpd  bool
	keyEd     *nucular.TextEditor

	detFor    string
	details   *platform.Details
	detBusy   bool
	detErr    string
	desc      descView
	resetDesc bool
}

func newBrowseState(source string) *browseState {
	return &browseState{
		source: source, query: newField(""), mcFilter: newField(""), instName: newField(""),
		format: instance.FormatInstance, selected: -1, checkUpd: true, keyEd: newField(""),
	}
}

func (b *browseState) provider(key string) platform.Provider { return platform.Get(b.source, key) }

func (a *App) browseTab(w *nucular.Window, b *browseState) {
	name := "Modrinth"
	if b.source == instance.SourceCurseForge {
		name = "CurseForge"
	}
	a.heading(w, T("browse.title", Args{"Source": name}))

	if b.source == instance.SourceCurseForge && a.settings.CurseForgeKey == "" {
		a.hint(w, 0, T("browse.cfKey"), a.pal.Text)
		w.Row(30).Static(400, 120)
		b.keyEd.Edit(w)
		if w.ButtonText(T("browse.saveKey")) && fieldText(b.keyEd) != "" {
			a.settings.CurseForgeKey = fieldText(b.keyEd)
			config.Save(a.settings)
			setField(a.setTab.cfKey, a.settings.CurseForgeKey)
		}
		return
	}

	w.Row(30).Static(70, 0, 110, 110, 100)
	w.Label(T("browse.search"), "LC")
	ev := b.query.Edit(w)
	w.Label(T("browse.mcVersion"), "RC")
	ev2 := b.mcFilter.Edit(w)
	if (w.ButtonText(T("common.search")) || ev&nucular.EditCommitted != 0 || ev2&nucular.EditCommitted != 0 || !b.searched) && !b.loading {
		a.search(b)
	}

	h := w.LayoutAvailableHeight() - a.sc(6)
	w.RowScaled(h).Static(380, 0)
	if lw := w.GroupBegin("results-"+b.source, nucular.WindowBorder); lw != nil {
		if b.resetList {
			lw.Scrollbar.Y, b.resetList = 0, false
		}
		a.resultList(lw, b)
		lw.GroupEnd()
	}
	if dw := w.GroupBegin("detail-"+b.source, nucular.WindowNoScrollbar); dw != nil {
		if b.selected >= 0 && b.selected < len(b.results) {
			a.packDetails(dw, b, b.results[b.selected])
		} else {
			dw.Row(24).Dynamic(1)
			dw.LabelColored(T("browse.selectHint"), "LC", a.pal.Dim)
		}
		dw.GroupEnd()
	}
}

func (a *App) resultList(lw *nucular.Window, b *browseState) {
	switch {
	case b.loading:
		lw.Row(24).Dynamic(1)
		lw.Label(T("common.searching"), "LC")
		return
	case b.err != "":
		lw.Row(80).Dynamic(1)
		lw.LabelWrapColored(b.err, a.pal.Err)
		return
	case len(b.results) == 0:
		lw.Row(24).Dynamic(1)
		lw.Label(T("browse.nothing"), "LC")
		return
	}
	for i, p := range b.results {
		lw.Row(24).Dynamic(1)
		sel := i == b.selected
		if lw.SelectableLabel(p.Title, "LC", &sel) && b.selected != i {
			a.selectProject(b, i)
		}
		lw.Row(18).Dynamic(1)
		lw.LabelColored("   "+T("browse.byLine", Args{"Author": p.Author, "Downloads": humanCount(p.Downloads)}), "LC", a.pal.Dim)
	}
	// infinite scroll: when the last row comes into view, fetch the next page
	switch {
	case b.moreErr != "":
		lw.Row(40).Dynamic(1)
		lw.LabelWrapColored(b.moreErr, a.pal.Err)
		lw.Row(28).Dynamic(1)
		if lw.ButtonText(T("common.retry")) {
			b.moreErr = ""
			a.loadMore(b)
		}
	case b.hasMore:
		lw.Row(24).Dynamic(1)
		lw.LabelColored(T("browse.loadingMore"), "CC", a.pal.Dim)
		if _, below := lw.Invisible(0); !below && !b.loadingMore {
			a.loadMore(b)
		}
	default:
		lw.Row(24).Dynamic(1)
		lw.LabelColored(T("browse.count", Args{"Count": len(b.results)}), "CC", a.pal.Dim)
	}
}

func (a *App) search(b *browseState) {
	b.searched = true
	b.gen++
	b.loading, b.loadingMore, b.err, b.moreErr = true, false, "", ""
	b.results, b.selected, b.offset, b.hasMore, b.resetList = nil, -1, 0, false, true
	b.files, b.details, b.detFor = nil, nil, ""
	b.desc.set(nil)
	a.fetchPage(b, b.gen)
}

func (a *App) loadMore(b *browseState) {
	if b.loading || b.loadingMore || !b.hasMore {
		return
	}
	b.loadingMore = true
	a.fetchPage(b, b.gen)
}

// fetchPage loads results [b.offset, b.offset+searchPage) in the background
// and appends them (skipping duplicates, which happen when the ranking
// shifts between requests).
func (a *App) fetchPage(b *browseState, gen int) {
	q, mc, key, offset := fieldText(b.query), fieldText(b.mcFilter), a.settings.CurseForgeKey, b.offset
	go func() {
		res, err := b.provider(key).Search(context.Background(), platform.KindModpack, q, mc, "", offset)
		a.mu.Lock()
		defer func() { a.mu.Unlock(); a.wnd.Changed() }()
		if gen != b.gen {
			return // a newer search replaced this one
		}
		first := offset == 0
		b.loading, b.loadingMore = false, false
		if err != nil {
			if first {
				b.err = err.Error()
			} else {
				b.moreErr = T("browse.moreError", Args{"Error": err.Error()})
			}
			return
		}
		seen := make(map[string]bool, len(b.results))
		for _, p := range b.results {
			seen[p.ID] = true
		}
		for _, p := range res {
			if !seen[p.ID] {
				b.results = append(b.results, p)
				seen[p.ID] = true
			}
		}
		b.offset = offset + len(res)
		b.hasMore = len(res) >= searchPage
		if b.source == instance.SourceCurseForge && b.offset+searchPage > cfMaxIndex {
			b.hasMore = false
		}
	}()
}

func (a *App) selectProject(b *browseState, i int) {
	b.selected = i
	a.loadFiles(b)
	a.loadDetails(b)
}

func (a *App) loadFiles(b *browseState) {
	p := b.results[b.selected]
	b.files, b.fileSel, b.filesErr, b.filesBusy, b.filesFor = nil, 0, "", true, p.ID
	setField(b.instName, p.Title)
	key, mc := a.settings.CurseForgeKey, fieldText(b.mcFilter)
	go func() {
		files, err := b.provider(key).Files(context.Background(), p.ID, mc, "")
		a.mu.Lock()
		if b.filesFor == p.ID {
			b.files, b.filesBusy = files, false
			if err != nil {
				b.filesErr = err.Error()
			}
		}
		a.mu.Unlock()
		a.wnd.Changed()
	}()
}

func (a *App) loadDetails(b *browseState) {
	p := b.results[b.selected]
	b.detFor, b.details, b.detBusy, b.detErr, b.resetDesc = p.ID, nil, true, "", true
	b.desc.set(nil)
	// only the pictures of the selected pack stay in memory
	a.images.keep(map[string]bool{p.IconURL: true})
	key := a.settings.CurseForgeKey
	go func() {
		d, err := b.provider(key).Details(context.Background(), p.ID)
		var blocks []richdoc.Block
		if err == nil {
			if d.HTML {
				blocks = richdoc.FromHTML(d.Body)
			} else {
				blocks = richdoc.FromMarkdown(d.Body)
			}
		}
		a.mu.Lock()
		if b.detFor == p.ID {
			b.detBusy = false
			if err != nil {
				b.detErr = err.Error()
			} else {
				b.details = d
				b.desc.set(blocks)
				keep := map[string]bool{p.IconURL: true, d.IconURL: true}
				for _, u := range b.desc.urls() {
					keep[u] = true
				}
				for _, u := range galleryShown(d) {
					keep[u] = true
				}
				a.images.keep(keep)
			}
		}
		a.mu.Unlock()
		a.wnd.Changed()
	}()
}

// galleryShown returns the gallery pictures shown under the description.
func galleryShown(d *platform.Details) []string {
	if d == nil {
		return nil
	}
	return limitStrings(d.Gallery, 6)
}

func limitStrings(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func (a *App) packDetails(w *nucular.Window, b *browseState, p platform.Project) {
	pal, fs := a.pal, a.fonts

	// measure the content width once (1px row, widget skipped)
	w.RowScaled(1).Dynamic(1)
	width := w.WidgetBounds().W
	w.Spacing(1)

	// header: icon, title, author line
	iconURL := p.IconURL
	if b.details != nil && b.details.IconURL != "" {
		iconURL = b.details.IconURL
	}
	iconSide := a.sc(64)
	meta := T("browse.byLine", Args{"Author": p.Author, "Downloads": humanCount(p.Downloads)})
	if len(p.Categories) > 0 {
		meta += " · " + strings.Join(p.Categories, ", ")
	}
	textW := width - iconSide - a.sc(12)
	titleLines := wrapText(fs.H1, p.Title, textW)
	if len(titleLines) > 2 {
		titleLines = titleLines[:2]
	}
	metaLines := wrapText(fs.UI, meta, textW)
	if len(metaLines) > 2 {
		metaLines = metaLines[:2]
	}
	titleH := nucular.FontHeight(fs.H1) + a.sc(2)
	metaH := nucular.FontHeight(fs.UI) + a.sc(3)
	headH := max(iconSide, len(titleLines)*titleH+a.sc(4)+len(metaLines)*metaH)
	w.RowScaled(headH).Dynamic(1)
	if bounds, out := w.Custom(0); out != nil {
		if iconURL != "" {
			if img, ok, err := a.images.get(iconURL, iconSide, iconSide, pal.Bg); ok && err == nil {
				ib := img.Bounds()
				out.DrawImage(rect.Rect{X: bounds.X + (iconSide-ib.Dx())/2, Y: bounds.Y + (iconSide-ib.Dy())/2, W: ib.Dx(), H: ib.Dy()}, img)
			} else {
				out.FillRect(rect.Rect{X: bounds.X, Y: bounds.Y, W: iconSide, H: iconSide}, uint16(a.sc(6)), mix(pal.Bg, pal.Accent, 0.12))
			}
		} else {
			out.FillRect(rect.Rect{X: bounds.X, Y: bounds.Y, W: iconSide, H: iconSide}, uint16(a.sc(6)), mix(pal.Bg, pal.Accent, 0.12))
		}
		x := bounds.X + iconSide + a.sc(12)
		y := bounds.Y
		for _, l := range titleLines {
			out.DrawText(rect.Rect{X: x, Y: y, W: textW, H: titleH}, l, fs.H1, pal.Accent)
			y += titleH
		}
		y += a.sc(4)
		for _, l := range metaLines {
			out.DrawText(rect.Rect{X: x, Y: y, W: textW, H: metaH}, l, fs.UI, pal.Dim)
			y += metaH
		}
	}

	// short summary, fully wrapped
	if sum := strings.TrimSpace(p.Description); sum != "" {
		lines := wrapText(fs.UI, sum, width)
		lh := nucular.FontHeight(fs.UI) + a.sc(3)
		w.RowScaled(len(lines) * lh).Dynamic(1)
		if bounds, out := w.Custom(0); out != nil {
			for i, l := range lines {
				out.DrawText(rect.Rect{X: bounds.X, Y: bounds.Y + i*lh, W: bounds.W, H: lh}, l, fs.UI, pal.Text)
			}
		}
	}

	// install controls
	w.Row(28).Static(90, 0)
	w.LabelColored(T("upd.version"), "LC", pal.Dim)
	switch {
	case b.filesBusy:
		w.Label(T("browse.loadingVersions"), "LC")
	case b.filesErr != "":
		w.LabelColored(b.filesErr, "LC", pal.Err)
	default:
		var items []string
		for _, f := range b.files {
			lbl := f.Label()
			if f.ReleaseType != "" && f.ReleaseType != "release" {
				lbl += " (" + f.ReleaseType + ")"
			}
			items = append(items, lbl)
		}
		b.fileSel = comboList(w, a, items, b.fileSel)
	}
	w.Row(28).Static(90, 115, 150, 0)
	w.LabelColored(T("inst.kv.format"), "LC", pal.Dim)
	if w.OptionText(T("browse.formatInstance"), b.format == instance.FormatInstance) {
		b.format = instance.FormatInstance
	}
	if w.OptionText(T("browse.formatFull"), b.format == instance.FormatFull) {
		b.format = instance.FormatFull
	}
	w.CheckboxText(T("browse.checkUpdates"), &b.checkUpd)
	w.Row(30).Static(90, 0, 150)
	w.LabelColored(T("create.name"), "LC", pal.Dim)
	b.instName.Edit(w)
	if w.ButtonText(T("browse.install")) && len(b.files) > 0 {
		a.installPack(b, p, b.files[b.fileSel])
	}

	// full description
	h := w.LayoutAvailableHeight() - a.sc(4)
	if h < a.sc(80) {
		h = a.sc(80)
	}
	w.RowScaled(h).Dynamic(1)
	if g := w.GroupBegin("desc-"+b.source, nucular.WindowBorder); g != nil {
		if b.resetDesc {
			g.Scrollbar.Y, b.resetDesc = 0, false
		}
		switch {
		case b.detBusy:
			g.Row(24).Dynamic(1)
			g.LabelColored(T("browse.loadingDesc"), "LC", pal.Dim)
		case b.detErr != "":
			g.Row(60).Dynamic(1)
			g.LabelWrapColored(T("browse.descError", Args{"Error": b.detErr}), pal.Err)
		case len(b.desc.blocks) == 0 && len(galleryShown(b.details)) == 0:
			g.Row(24).Dynamic(1)
			g.LabelColored(T("browse.noDesc"), "LC", pal.Dim)
		default:
			a.drawDesc(g, &b.desc)
			if gal := galleryShown(b.details); len(gal) > 0 {
				g.Row(30).Dynamic(1)
				g.LabelColored(T("browse.gallery"), "LB", pal.Accent)
				gw := b.desc.layoutW
				for _, u := range gal {
					img, ok, err := a.images.get(u, gw, a.sc(400), pal.Bg)
					if !ok {
						g.Row(20).Dynamic(1)
						g.LabelColored(T("common.loadingImage"), "LC", pal.Dim)
						continue
					}
					if err != nil {
						continue
					}
					a.centeredImage(g, img)
				}
			}
		}
		g.GroupEnd()
	}
}

func (a *App) centeredImage(w *nucular.Window, img *image.RGBA) {
	ib := img.Bounds()
	w.RowScaled(ib.Dy()).Dynamic(1)
	if bounds, out := w.Custom(0); out != nil {
		x := bounds.X + max(0, (bounds.W-ib.Dx())/2)
		out.DrawImage(rect.Rect{X: x, Y: bounds.Y, W: ib.Dx(), H: ib.Dy()}, img)
	}
}

func (a *App) installPack(b *browseState, p platform.Project, f platform.File) {
	name := fieldText(b.instName)
	if name == "" {
		name = p.Title
	}
	in, err := instance.New(name, b.format, firstOr(f.GameVersions, "unknown"), "vanilla", "")
	if err != nil {
		a.noticeLocked(err.Error(), true)
		return
	}
	in.Source = b.source
	in.PackProjectID = p.ID
	in.CheckUpdates = b.checkUpd
	in.Save()
	a.reloadInstances()
	a.selInst = in.Dir()
	key, workers := a.settings.CurseForgeKey, a.settings.Downloads
	prov := b.provider(key)
	a.startTask(T("task.installing", Args{"Name": name}), func(ctx context.Context, rep func(string, int, int)) error {
		if err := prov.InstallPack(ctx, in, f, workers, platform.Reporter(rep)); err != nil {
			return err
		}
		return launcher.Install(ctx, in, rep, nil)
	}, func(err error) {
		a.reloadInstances()
	})
	a.tab = tabInstances
}

func firstOr(s []string, def string) string {
	if len(s) > 0 {
		return s[0]
	}
	return def
}
