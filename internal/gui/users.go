package gui

import (
	"fmt"
	"strings"

	"github.com/aarzilli/nucular"
	"github.com/aarzilli/nucular/rect"

	"pi/internal/config"
)

// usersEditor lists the offline usernames with Use/Remove buttons and a field
// to add new ones. It edits a.settings and reports whether anything changed
// (the caller saves). Must be called with mu held.
func (a *App) usersEditor(w *nucular.Window) bool {
	s := &a.setTab
	cfg := &a.settings
	changed := false
	for i, acc := range cfg.Accounts {
		w.Row(30).Static(0, 110, 110)
		if i == cfg.Active {
			w.LabelColored("★ "+acc, "LC", a.pal.Accent)
			w.LabelColored("active", "CC", a.pal.OK)
		} else {
			w.Label("   "+acc, "LC")
			if w.ButtonText("Use") {
				cfg.Active = i
				changed = true
			}
		}
		if len(cfg.Accounts) > 1 {
			if w.ButtonText("Remove") {
				cfg.Accounts = append(cfg.Accounts[:i:i], cfg.Accounts[i+1:]...)
				if cfg.Active > i || cfg.Active >= len(cfg.Accounts) {
					cfg.Active--
				}
				if cfg.Active < 0 {
					cfg.Active = 0
				}
				return true
			}
		} else {
			w.Spacing(1)
		}
	}
	w.Row(32).Static(0, 110, 110)
	ev := s.newAccount.Edit(w)
	if w.ButtonText("Random") {
		setField(s.newAccount, config.NewDefaultUsername())
	}
	if w.ButtonText("Add") || ev&nucular.EditCommitted != 0 {
		name := fieldText(s.newAccount)
		if err := validName(name); err != nil {
			a.noticeLocked(err.Error(), true)
		} else if hasUser(cfg.Accounts, name) {
			a.noticeLocked(name+" already exists", true)
		} else {
			cfg.Accounts = append(cfg.Accounts, name)
			cfg.Active = len(cfg.Accounts) - 1
			setField(s.newAccount, "")
			changed = true
		}
	}
	w.Row(22).Dynamic(1)
	w.LabelColored("3–16 characters: letters, digits and _ . New names become active.", "LC", a.pal.Dim)
	return changed
}

func hasUser(list []string, name string) bool {
	for _, n := range list {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// openUserManager shows the "Manage users" dialog. Must be called with mu held.
func (a *App) openUserManager() {
	a.wnd.PopupOpen("Manage users",
		nucular.WindowTitle|nucular.WindowBorder|nucular.WindowMovable|nucular.WindowScalable|nucular.WindowClosable,
		rect.Rect{X: 340, Y: 90, W: 520, H: 420}, true, a.userManagerPopup)
}

func (a *App) userManagerPopup(w *nucular.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w.Row(26).Dynamic(1)
	w.LabelColored(fmt.Sprintf("Offline usernames (%d)", len(a.settings.Accounts)), "LC", a.pal.Accent)
	if a.usersEditor(w) {
		if err := config.Save(a.settings); err != nil {
			a.noticeLocked("Could not save settings: "+err.Error(), true)
		}
	}
	w.Row(10).Dynamic(1)
	w.Spacing(1)
	w.Row(32).Static(0, 110)
	w.Spacing(1)
	if w.ButtonText("Done") {
		w.Close()
	}
}
