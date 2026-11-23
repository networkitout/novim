package app

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/ui"
)

// The dialog button labels. A label's first letter is its hot key, unless
// the dialog gives it another (see askKeys).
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
	// keys holds the buttons whose hot key is not their first letter:
	// "Alt+<letter>", or "" for none.
	keys map[string]string
}

// ask opens a dialog showing message with the buttons, normally ending in
// Cancel; Esc presses Cancel, and does nothing in a dialog without one. It
// replaces any open dialog; an open prompt
// stays, hidden, for the actions to keep or close.
func (a *App) ask(message string, buttons []string, actions map[string]func()) {
	a.askKeys(message, buttons, nil, actions)
}

// askKeys is ask with some buttons' hot keys replaced: keys maps a button
// to "" for none, or to "Alt+<letter>", which with a click is then the only
// way to press it. Such a button is shown with its key and never takes the
// focus, so Enter cannot press it either; it is meant for a choice that
// throws work away, which a stray key must not make.
func (a *App) askKeys(message string, buttons []string, keys map[string]string, actions map[string]func()) {
	d := &dialog{message: message, buttons: buttons, actions: actions, keys: keys}
	d.focus = d.nextFocus(len(buttons)-1, 1)
	a.dialog = d
}

// altOnly reports whether button b answers only to an Alt key and a click.
func (d *dialog) altOnly(b string) bool { return strings.HasPrefix(d.keys[b], "Alt+") }

// nextFocus returns the first button after from, stepping by step (1 or
// -1) and wrapping around, that can take the focus; from when none can.
func (d *dialog) nextFocus(from, step int) int {
	n := len(d.buttons)
	for i, j := 1, from; i <= n; i++ {
		j = (j + step + n) % n
		if !d.altOnly(d.buttons[j]) {
			return j
		}
	}
	return from
}

func (d *dialog) view() *ui.DialogView {
	labels := make([]string, len(d.buttons))
	for i, b := range d.buttons {
		labels[i] = b
		if d.altOnly(b) {
			labels[i] = b + " (" + d.keys[b] + ")"
		}
	}
	return &ui.DialogView{Message: d.message, Buttons: labels, Focus: d.focus}
}

// choose closes the dialog and runs the action of the button label.
func (a *App) choose(label string) {
	d := a.dialog
	a.dialog = nil
	if f := d.actions[label]; f != nil {
		f()
	}
}

// dialogKey handles a key while a dialog is open: a button's hot key (its
// first letter in either case, unless the dialog gave it another) presses
// it, Esc presses Cancel if there is one, Enter the focused button, and
// Left, Right, Tab and Shift+Tab move the focus. Every other key is ignored.
func (a *App) dialogKey(ev *tcell.EventKey) {
	d := a.dialog
	name := ui.KeyName(ev)
	cmd, _ := a.opts.Keys.Lookup(name)
	switch {
	case name == "Esc" || cmd == "cancel":
		if slices.Contains(d.buttons, btnCancel) {
			a.choose(btnCancel)
		}
	case name == "Enter":
		a.choose(d.buttons[d.focus])
	case name == "Right" || name == "Tab":
		d.focus = d.nextFocus(d.focus, 1)
	case name == "Left" || name == "Shift+Tab":
		d.focus = d.nextFocus(d.focus, -1)
	case name == "":
		r := unicode.ToLower(ev.Rune())
		for _, b := range d.buttons {
			if _, other := d.keys[b]; other {
				continue
			}
			if first, _ := utf8.DecodeRuneInString(b); unicode.ToLower(first) == r {
				a.choose(b)
				return
			}
		}
	case strings.HasPrefix(name, "Alt+"):
		for _, b := range d.buttons {
			if d.keys[b] == name {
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
