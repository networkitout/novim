package app

import (
	"errors"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/config"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

// menuNames are the menus in bar order; keymap entries name their menu.
var menuNames = []string{"File", "Edit", "Search", "View", "Help"}

// menuItem is one item of a menu. An item without a command is the
// separator between two menus in the collapsed menu.
type menuItem struct {
	cmd         keymap.Command
	title, keys string // keys is the first key bound to cmd, "" for none
}

// menuState is the open menu: open is its index among the bar's titles, -1
// when no menu is open; focus is the index of the focused item.
type menuState struct{ open, focus int }

// collapsed reports whether the screen is too narrow for every menu title,
// so the bar shows one menu holding every item.
func (a *App) collapsed() bool {
	w, _ := a.screen.Size()
	return w < ui.MenuCollapseWidth
}

func (a *App) menuTitles() []string {
	if a.collapsed() {
		return []string{ui.MenuCollapsed}
	}
	return menuNames
}

// itemsOf lists the keymap entries of the named menus in keymap order, with
// a separator between menus. Titles and keys come from the keymap, so
// overrides show.
func (a *App) itemsOf(menus []string) []menuItem {
	entries := a.opts.Keys.Entries()
	var items []menuItem
	for i, name := range menus {
		if i > 0 {
			items = append(items, menuItem{})
		}
		for _, e := range entries {
			if e.Menu != name {
				continue
			}
			it := menuItem{cmd: e.Cmd, title: e.Title}
			if len(e.Keys) > 0 {
				it.keys = e.Keys[0]
			}
			items = append(items, it)
		}
	}
	return items
}

// menuItems returns the items of the open menu, nil when none is open.
func (a *App) menuItems() []menuItem {
	switch {
	case a.menu.open < 0:
		return nil
	case a.collapsed():
		return a.itemsOf(menuNames)
	}
	return a.itemsOf(menuNames[a.menu.open : a.menu.open+1])
}

// menuView is the menu bar and open menu as the ui draws them.
func (a *App) menuView() ui.MenuView {
	mv := ui.MenuView{Titles: a.menuTitles(), Open: a.menu.open, Focus: a.menu.focus}
	for _, it := range a.menuItems() {
		iv := ui.MenuItemView{Title: it.title, Keys: it.keys}
		if p := a.viewSetting(it.cmd); p != nil {
			iv.Checkable, iv.Checked = true, *p
		}
		mv.Items = append(mv.Items, iv)
	}
	return mv
}

// openMenu opens menu i with its first item focused, closing any prompt.
// Nothing opens while a dialog is open or when there is no menu bar.
func (a *App) openMenu(i int) {
	if a.dialog != nil {
		return
	}
	if l, _ := a.layout(); l.Menu.H == 0 {
		return
	}
	a.closePrompt()
	a.menu = menuState{open: i}
}

func (a *App) closeMenu() { a.menu = menuState{open: -1} }

// stepFocus moves the focus dir items, wrapping and skipping separators.
func (a *App) stepFocus(dir int) {
	items := a.menuItems()
	n := len(items)
	f := a.menu.focus
	for range n {
		f = (f + dir + n) % n
		if items[f].cmd != "" {
			a.menu.focus = f
			return
		}
	}
}

// jumpTo focuses the next item after the focused one whose title starts
// with r (either case), wrapping.
func (a *App) jumpTo(r rune) {
	items := a.menuItems()
	n := len(items)
	r = unicode.ToLower(r)
	for k := 1; k <= n; k++ {
		j := (a.menu.focus + k) % n
		if first, _ := utf8.DecodeRuneInString(items[j].title); items[j].cmd != "" && unicode.ToLower(first) == r {
			a.menu.focus = j
			return
		}
	}
}

// runItem closes the menu and runs item i through Exec, the same path as
// its shortcut. A separator does nothing.
func (a *App) runItem(i int) {
	items := a.menuItems()
	if i < 0 || i >= len(items) || items[i].cmd == "" {
		return
	}
	a.closeMenu()
	a.Exec(items[i].cmd)
}

// menuKey handles a key while a menu is open: Up and Down move the focus,
// Left and Right switch menus (all wrapping), Enter runs the focused item,
// Esc and the keys of menu.open close the menu, and a letter focuses the
// next item starting with it. Every other key is ignored.
func (a *App) menuKey(ev *tcell.EventKey) {
	name := ui.KeyName(ev)
	cmd, _ := a.opts.Keys.Lookup(name)
	n := len(a.menuTitles())
	switch {
	case name == "Esc":
		a.closeMenu()
	case name == "Up":
		a.stepFocus(-1)
	case name == "Down":
		a.stepFocus(1)
	case name == "Left":
		a.menu = menuState{open: (a.menu.open + n - 1) % n}
	case name == "Right":
		a.menu = menuState{open: (a.menu.open + 1) % n}
	case name == "Enter":
		a.runItem(a.menu.focus)
	case cmd == "cancel" || cmd == "menu.open":
		a.closeMenu()
	case name == "":
		a.jumpTo(ev.Rune())
	}
}

// menuMouse handles a mouse event while a menu is open: a press on an item
// runs it, on another title switches to that menu, and anywhere else closes
// the menu and does nothing more. Wheel events are ignored.
func (a *App) menuMouse(ev *tcell.EventMouse) {
	btn := ev.Buttons()
	if btn&wheelButtons != 0 && btn&^wheelButtons == 0 {
		return
	}
	primary := btn&tcell.ButtonPrimary != 0
	wasDown := a.mouse.down
	a.mouse.down = primary
	a.mouse.drag = dragNone
	if !primary {
		if btn != tcell.ButtonNone { // another button pressed
			a.closeMenu()
		}
		return
	}
	if wasDown {
		return
	}
	x, y := ev.Position()
	l, m := a.layout()
	switch t := ui.Hit(l, m, x, y); {
	case t.Region == ui.InMenuItem:
		a.runItem(t.Index)
	case t.Region == ui.InMenu && t.Index >= 0 && t.Index != a.menu.open:
		a.menu = menuState{open: t.Index}
	default:
		a.closeMenu()
	}
}

// viewSetting returns the setting a View toggle flips, nil for any other
// command.
func (a *App) viewSetting(cmd keymap.Command) *bool { return viewField(&a.opts.Config, cmd) }

// viewField returns the field of c that the View toggle cmd flips, nil for
// any other command.
func viewField(c *config.Config, cmd keymap.Command) *bool {
	switch cmd {
	case "view.linenumbers":
		return &c.LineNumbers
	case "view.softwrap":
		return &c.SoftWrap
	case "view.whitespace":
		return &c.ShowWhitespace
	}
	return nil
}

// toggleView flips a View setting for this session and writes that one
// setting into the config file as it is on disk now, so edits made to it
// since startup are kept. With no config path nothing is saved; a config
// file that failed to load, at startup or now, is never written, so its
// contents are not lost.
func (a *App) toggleView(cmd keymap.Command) {
	p := a.viewSetting(cmd)
	*p = !*p
	if a.opts.ConfigPath == "" {
		return
	}
	if a.opts.ConfigReadOnly {
		a.SetStatus("Settings not saved: config file has errors")
		return
	}
	v := *p
	err := config.Update(a.opts.ConfigPath, func(c *config.Config) { *viewField(c, cmd) = v })
	switch {
	case errors.Is(err, config.ErrLoad):
		a.SetStatus("Settings not saved: " + err.Error())
	case err != nil:
		a.SetStatus("Could not save settings: " + err.Error())
	}
}
