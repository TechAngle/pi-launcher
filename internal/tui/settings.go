package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/config"
	"pi/internal/java"
	"pi/internal/launcher"
)

type settingsState struct {
	sel int

	// downloadable Java builds, loaded on the first visit
	runtimes  []java.Runtime
	rtLoaded  bool
	rtLoading bool
	rtErr     error
	rtSel     int
	javas     []java.Install // what is installed, for the ✓
}

const (
	rowLanguage = iota
	rowMemory
	rowDownloads
	rowDiscord
	rowDiscordNames
	rowOverlay
	rowElyBy
	rowAutoJava
	rowJava
	rowCount
)

// loadJava fetches the Java download list and the installed Javas.
func (m *model) loadJava() {
	st := &m.set
	if st.rtLoading {
		return
	}
	st.rtLoading, st.rtErr = true, nil
	send := m.send
	go func() {
		list, err := java.Runtimes(context.Background())
		javas := launcher.Javas(context.Background())
		send(funcMsg(func(m *model) {
			st := &m.set
			st.runtimes, st.rtErr, st.javas = list, err, javas
			st.rtLoading, st.rtLoaded = false, true
			st.rtSel = 0
			for i, r := range list { // start at the newest LTS-ish one the user is likely to want
				if r.Major == 21 {
					st.rtSel = i
				}
			}
		}))
	}()
}

func (st *settingsState) downloaded(major int) bool {
	for _, j := range st.javas {
		if j.Source == "PI Launcher" && j.Major == major {
			return true
		}
	}
	return false
}

func (st *settingsState) key(m *model, s string) tea.Cmd {
	delta := 0
	switch s {
	case "up", "k":
		st.sel = (st.sel + rowCount - 1) % rowCount
	case "down", "j":
		st.sel = (st.sel + 1) % rowCount
	case "left", "h", "-":
		delta = -1
	case "right", "l", "+", " ":
		delta = 1
	case "enter":
		if st.sel == rowJava {
			m.installJava()
			return nil
		}
		delta = 1
	}
	if delta == 0 {
		return nil
	}
	cfg := &m.settings
	switch st.sel {
	case rowLanguage:
		codes := []string{""}
		for _, l := range languages() {
			codes = append(codes, l.code)
		}
		i := 0
		for j, c := range codes {
			if c == cfg.Language {
				i = j
			}
		}
		cfg.Language = codes[(i+delta+len(codes))%len(codes)]
		setLanguage(cfg.Language)
	case rowMemory:
		cfg.MaxMemoryMB = max(512, min(65536, cfg.MaxMemoryMB+delta*512))
		cfg.MinMemoryMB = min(cfg.MinMemoryMB, cfg.MaxMemoryMB)
	case rowDownloads:
		cfg.Downloads = max(1, min(64, cfg.Downloads+delta))
	case rowDiscord:
		cfg.DiscordEnabled = !cfg.DiscordEnabled
	case rowDiscordNames:
		cfg.DiscordHideNames = !cfg.DiscordHideNames
	case rowOverlay:
		cfg.NoOverlay = !cfg.NoOverlay
	case rowElyBy:
		cfg.NoElyBy = !cfg.NoElyBy
	case rowAutoJava:
		cfg.NoAutoJava = !cfg.NoAutoJava
	case rowJava:
		if n := len(st.runtimes); n > 0 {
			st.rtSel = (st.rtSel + delta + n) % n
		} else if st.rtErr != nil {
			m.loadJava()
		}
		return nil
	}
	m.saveSettings()
	return nil
}

func (m *model) installJava() {
	st := &m.set
	if st.rtSel >= len(st.runtimes) {
		if st.rtErr != nil {
			m.loadJava()
		}
		return
	}
	major := st.runtimes[st.rtSel].Major
	m.startTask(T("task.java", Args{"Version": major}), func(ctx context.Context, rep func(*i18n.LocalizeConfig, int, int)) error {
		_, err := launcher.InstallJava(ctx, major, rep)
		return err
	}, func(m *model, err error) {
		if err == nil {
			m.loadJava()
		}
	})
}

func (st *settingsState) view(m *model) string {
	cfg := m.settings
	onOff := func(on bool) string {
		if on {
			return T("tui.on")
		}
		return T("tui.off")
	}
	lang := T("lang.auto", Args{"Language": languageName(append(sysLangs(), "en")...)})
	if cfg.Language != "" {
		lang = languageName(cfg.Language)
	}
	javaVal := T("common.loading")
	switch {
	case st.rtErr != nil:
		javaVal = T("java.runtimesError", Args{"Error": st.rtErr.Error()})
	case st.rtLoaded && len(st.runtimes) == 0:
		javaVal = "—"
	case st.rtSel < len(st.runtimes):
		r := st.runtimes[st.rtSel]
		javaVal = T("java.major", Args{"Version": r.Major}) + "  " + r.Version
		if st.downloaded(r.Major) {
			javaVal += " ✓"
		}
	}
	rows := [rowCount][2]string{
		{T("lang.label"), lang},
		{T("tui.maxMemory"), fmt.Sprintf("%d MB", cfg.MaxMemoryMB)},
		{T("tui.parallelDownloads"), fmt.Sprint(cfg.Downloads)},
		{T("tui.discord"), onOff(cfg.DiscordEnabled)},
		{T("tui.discordNames"), onOff(!cfg.DiscordHideNames)},
		{T("tui.overlay"), onOff(!cfg.NoOverlay)},
		{T("tui.elyBy"), onOff(!cfg.NoElyBy)},
		{T("tui.autoJava"), onOff(!cfg.NoAutoJava)},
		{T("java.download"), javaVal},
	}
	keyW := 0
	for _, r := range rows {
		keyW = max(keyW, len([]rune(r[0])))
	}
	var b strings.Builder
	b.WriteString(stBold.Render(T("tab.settings")) + "\n\n")
	for i, r := range rows {
		val := "‹ " + r[1] + " ›"
		if i == st.sel {
			val = stSel.Render(" " + val + " ")
		} else {
			val = " " + val + " "
		}
		b.WriteString(" " + stDim.Render(pad(r[0], keyW)) + "  " + val + "\n")
	}
	if st.sel == rowJava || st.sel == rowAutoJava {
		b.WriteString("\n" + wrap(m, stDim, T("tui.javaHint", Args{"Folder": launcher.JavaDir()})) + "\n")
	}
	b.WriteString("\n" + wrap(m, stDim, T("tui.moreInGUI", Args{"Folder": config.Root()})) + "\n")
	return b.String()
}
