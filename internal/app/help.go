package app

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

// helpTitleWidth is the width the titles of the help lines are padded to.
const helpTitleWidth = 24

// helpMovement lists the commands outside the menus. Each entry's keys are
// those of its groups joined by " / "; a group's keys are those of its
// commands joined by ", ".
var helpMovement = []struct {
	title  string
	groups [][]keymap.Command
}{
	{"Move by word", [][]keymap.Command{{"move.wordleft"}, {"move.wordright"}}},
	{"Start / end of line", [][]keymap.Command{{"move.linestart"}, {"move.lineend"}}},
	{"Start / end of file", [][]keymap.Command{{"move.filestart"}, {"move.fileend"}}},
	{"Extend selection — Shift + movement", nil},
	{"Delete word backward", [][]keymap.Command{{"edit.deletewordback"}}},
	{"Indent / outdent", [][]keymap.Command{{"edit.indent"}, {"edit.outdent"}}},
	{"Switch tab", [][]keymap.Command{{"tab.1", "tab.2", "tab.3", "tab.4", "tab.5", "tab.6", "tab.7", "tab.8", "tab.9"}}},
	{"Next / previous tab", [][]keymap.Command{{"tab.next"}, {"tab.prev"}}},
}

// helpNotes end the help screen.
var helpNotes = []string{
	"Copy reaches the system clipboard through your terminal (OSC 52). Inside tmux this needs: set -g set-clipboard on",
	"To paste from other applications, use your terminal's paste: Ctrl+Shift+V (Cmd+V on a Mac).",
	"To select text with the terminal itself, hold Shift while dragging (Option in Mac terminals).",
	"If your terminal keeps F1 or F10 for itself, use Alt+H for this help and Alt+M for the menu, or click the menu bar.",
}

// helpLine is "  <title padded to 24><keys>", or the title alone when there
// are no keys.
func helpLine(title, keys string) string {
	if keys == "" {
		return "  " + title
	}
	pad := max(helpTitleWidth-uniseg.StringWidth(title), 1)
	return "  " + title + strings.Repeat(" ", pad) + keys
}

// helpLines builds the help text from the keymap: each menu's commands
// under its name, then the movement and editing commands, then the notes,
// with a blank line between sections.
func helpLines(keys *keymap.Map) []string {
	var lines []string
	entries := keys.Entries()
	for _, name := range menuNames {
		lines = append(lines, name)
		for _, e := range entries {
			if e.Menu == name {
				lines = append(lines, helpLine(e.Title, strings.Join(e.Keys, ", ")))
			}
		}
		lines = append(lines, "")
	}
	lines = append(lines, "Movement and editing")
	for _, mv := range helpMovement {
		var groups []string
		bound := false
		for _, g := range mv.groups {
			var ks []string
			for _, c := range g {
				ks = append(ks, keys.Keys(c)...)
			}
			bound = bound || len(ks) > 0
			groups = append(groups, strings.Join(ks, ", "))
		}
		k := ""
		if bound {
			k = strings.Join(groups, " / ")
		}
		lines = append(lines, helpLine(mv.title, k))
	}
	for _, n := range helpNotes {
		lines = append(lines, "", n)
	}
	return lines
}

// openHelp shows the keyboard shortcut help.
func (a *App) openHelp() {
	a.help = &ui.HelpView{Lines: helpLines(a.opts.Keys)}
}

// helpKey handles a key while the help is shown: Up, Down, PageUp and
// PageDown scroll; Esc, q and the keys of help.keys close it. Every other
// key is ignored.
func (a *App) helpKey(ev *tcell.EventKey) {
	name := ui.KeyName(ev)
	cmd, _ := a.opts.Keys.Lookup(name)
	_, h := a.screen.Size()
	switch {
	case name == "Esc" || cmd == "cancel" || cmd == "help.keys" || (name == "" && ev.Rune() == 'q'):
		a.help = nil
	case name == "Up":
		a.scrollHelp(-1)
	case name == "Down":
		a.scrollHelp(1)
	case name == "PageUp":
		a.scrollHelp(-h)
	case name == "PageDown":
		a.scrollHelp(h)
	}
}

// helpMouse scrolls the help with the wheel; every other mouse event is
// ignored.
func (a *App) helpMouse(ev *tcell.EventMouse) {
	btn := ev.Buttons()
	if btn&wheelButtons == 0 || btn&^wheelButtons != 0 {
		a.mouse.down = btn&tcell.ButtonPrimary != 0
		a.mouse.drag = dragNone
		return
	}
	switch {
	case btn&tcell.WheelUp != 0:
		a.scrollHelp(-wheelStep)
	case btn&tcell.WheelDown != 0:
		a.scrollHelp(wheelStep)
	}
}

// scrollHelp scrolls the help by n rows, within its range.
func (a *App) scrollHelp(n int) {
	w, h := a.screen.Size()
	a.help.Scroll = min(max(a.help.Scroll+n, 0), ui.HelpMaxScroll(w, h, a.help))
}
