package app

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"novim/internal/ui"
)

// The dialog button labels. A label's first letter is its hot key.
const (
	btnSave      = "Save"
	btnDontSave  = "Don't save"
	btnCancel    = "Cancel"
	btnOverwrite = "Overwrite"
	btnReload    = "Reload"
)

// dialog is an open confirmation dialog. Each button runs its action, a
// continuation of the flow that asked, so chained flows (quit, then save,
// then Save as) need no state of their own. A button without an action, and
// Cancel unless given one, just closes the dialog.
type dialog struct {
	message string
	buttons []string
	focus   int
	actions map[string]func()
}

// ask opens a dialog showing message with the buttons, normally ending in
// Cancel; Esc presses Cancel, and does nothing in a dialog without one. It
// replaces any open dialog; an open prompt
// stays, hidden, for the actions to keep or close.
func (a *App) ask(message string, buttons []string, actions map[string]func()) {
	a.dialog = &dialog{message: message, buttons: buttons, actions: actions}
}

func (d *dialog) view() *ui.DialogView {
	return &ui.DialogView{Message: d.message, Buttons: d.buttons, Focus: d.focus}
}

// choose closes the dialog and runs the action of the button label.
func (a *App) choose(label string) {
	d := a.dialog
	a.dialog = nil
	if f := d.actions[label]; f != nil {
		f()
	}
}

// dialogKey handles a key while a dialog is open: a button's first letter
// (either case) presses it, Esc presses Cancel if there is one, Enter the
// focused button, and Left, Right, Tab and Shift+Tab move the focus. Every
// other key is ignored.
func (a *App) dialogKey(ev *tcell.EventKey) {
	d := a.dialog
	name := ui.KeyName(ev)
	cmd, _ := a.opts.Keys.Lookup(name)
	n := len(d.buttons)
	switch {
	case name == "Esc" || cmd == "cancel":
		if slices.Contains(d.buttons, btnCancel) {
			a.choose(btnCancel)
		}
	case name == "Enter":
		a.choose(d.buttons[d.focus])
	case name == "Right" || name == "Tab":
		d.focus = (d.focus + 1) % n
	case name == "Left" || name == "Shift+Tab":
		d.focus = (d.focus + n - 1) % n
	case name == "":
		r := unicode.ToLower(ev.Rune())
		for _, b := range d.buttons {
			if first, _ := utf8.DecodeRuneInString(b); unicode.ToLower(first) == r {
				a.choose(b)
				return
			}
		}
	}
}

// dialogMouse presses the button under a primary-button press. Every other
// mouse event is ignored.
func (a *App) dialogMouse(ev *tcell.EventMouse) {
	primary := ev.Buttons()&tcell.ButtonPrimary != 0
	wasDown := a.mouse.down
	a.mouse.down = primary
	a.mouse.drag = dragNone
	if !primary || wasDown {
		return
	}
	x, y := ev.Position()
	l, m := a.layout()
	if t := ui.Hit(l, m, x, y); t.Region == ui.InButton {
		a.choose(a.dialog.buttons[t.Index])
	}
}
