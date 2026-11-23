package app

import (
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/ui"
)

const (
	// clickInterval is the longest gap between presses on one cell that
	// still counts as a double or triple click.
	clickInterval = 400 * time.Millisecond
	// wheelStep is how many rows one wheel event scrolls.
	wheelStep = 3
	// pasteTimeout is how long a bracketed paste may go without input
	// before a key event ends it.
	pasteTimeout = 2 * time.Second
)

// dragMode is what moving the mouse with the primary button held does.
type dragMode int

const (
	dragNone   dragMode = iota // the press was outside the text, gutter and scrollbar
	dragText                   // extend the selection
	dragScroll                 // move the scrollbar thumb
)

// mouseState tracks the primary and middle buttons between mouse events.
type mouseState struct {
	down         bool // the primary button was held at the last event
	middle       bool // the middle button was held at the last event
	drag         dragMode
	clicks       int // 1, 2 or 3 for the latest press in the text area
	lastPress    time.Time
	lastX, lastY int
}

// wheelButtons are the wheel bits of a tcell.ButtonMask.
const wheelButtons = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight

// handleMouse handles wheel scrolling, primary-button presses and drags, and
// middle-button presses on the tab bar, which close the tab. A press is the
// button appearing, a drag is it staying held, and any other event without
// it ends the drag. A wheel-only event leaves the buttons alone: tcell
// reports a wheel turn during a drag without the button. While a dialog is
// open only its buttons respond; the help and an open menu take every event.
func (a *App) handleMouse(ev *tcell.EventMouse) {
	btn := ev.Buttons()
	wheelOnly := btn&wheelButtons != 0 && btn&^wheelButtons == 0
	middlePress := false
	if !wheelOnly {
		held := btn&tcell.ButtonMiddle != 0
		middlePress = held && !a.mouse.middle
		a.mouse.middle = held
	}
	if a.dialog != nil {
		a.dialogMouse(ev)
		return
	}
	if a.help != nil {
		a.helpMouse(ev)
		return
	}
	if a.menu.open >= 0 {
		a.menuMouse(ev)
		return
	}
	x, y := ev.Position()
	l, m := a.layout()
	if middlePress {
		if t := ui.Hit(l, m, x, y); t.Region == ui.InTab {
			a.closePrompt()
			a.closeTab(t.Index)
			return
		}
	}
	if wheelOnly {
		switch ui.Hit(l, m, x, y).Region {
		case ui.InText, ui.InGutter, ui.InScroll:
			switch {
			case btn&tcell.WheelUp != 0:
				m.Ed.ScrollBy(-wheelStep)
				a.follow = false
			case btn&tcell.WheelDown != 0:
				m.Ed.ScrollBy(wheelStep)
				a.follow = false
			}
		}
		return
	}
	primary := btn&tcell.ButtonPrimary != 0
	wasDown := a.mouse.down
	a.mouse.down = primary
	switch {
	case primary && !wasDown:
		a.mousePress(l, m, x, y, ev.Modifiers()&tcell.ModShift != 0)
	case primary:
		a.mouseDrag(l, m, x, y)
	default:
		a.mouse.drag = dragNone
	}
}

// mousePress places the cursor (extending the selection with Shift), selects
// a word on a double click and a line on a triple click or in the gutter,
// scrolls to the pressed point of the scrollbar, activates a tab (closing
// any prompt first), or opens the menu under a menu bar title.
func (a *App) mousePress(l ui.Layout, m ui.Model, x, y int, shift bool) {
	ed := m.Ed
	t := ui.Hit(l, m, x, y)
	a.mouse.drag = dragNone
	switch t.Region {
	case ui.InPrompt, ui.InToggle:
		a.promptClick(t)
	case ui.InTab:
		a.closePrompt()
		a.Activate(t.Index)
	case ui.InMenu:
		if t.Index >= 0 {
			a.openMenu(t.Index)
		}
	case ui.InScroll:
		a.mouse.drag = dragScroll
		a.scrollTo(l, m, y)
	case ui.InGutter:
		a.mouse.drag = dragText
		a.mouse.clicks = 0
		ed.SelectLineAt(t.Pos.Line)
		a.follow = true
	case ui.InText:
		a.mouse.drag = dragText
		switch a.countClick(x, y) {
		case 1:
			ed.SetCursor(t.Pos, shift)
		case 2:
			ed.SelectWordAt(t.Pos)
		case 3:
			ed.SelectLineAt(t.Pos.Line)
		}
		a.follow = true
	}
}

// countClick records a press on cell (x, y) and returns the click count:
// presses on the same cell within clickInterval count 1, 2, 3, then 1 again.
func (a *App) countClick(x, y int) int {
	ms := &a.mouse
	now := a.now()
	if ms.clicks > 0 && x == ms.lastX && y == ms.lastY && now.Sub(ms.lastPress) <= clickInterval {
		ms.clicks = ms.clicks%3 + 1
	} else {
		ms.clicks = 1
	}
	ms.lastPress, ms.lastX, ms.lastY = now, x, y
	return ms.clicks
}

// mouseDrag continues the drag the press started. Dragging text on or above
// the text area's first row scrolls up one visual row per event while there
// is text above; on or below its last row it scrolls down while there is
// text below, counted in visual rows. (tcell clamps coordinates to the
// screen, so with the text area at the top the first row is as far up as the
// pointer can report.)
func (a *App) mouseDrag(l ui.Layout, m ui.Model, x, y int) {
	switch a.mouse.drag {
	case dragScroll:
		a.scrollTo(l, m, y)
	case dragText:
		r := l.Text
		if r.W == 0 || r.H == 0 {
			return
		}
		ed := m.Ed
		switch {
		case y <= r.Y && (ed.TopLine > 0 || ed.TopSub > 0):
			ed.ScrollBy(-1)
		case y >= r.Y+r.H-1 && ui.MoreBelow(l, m):
			ed.ScrollBy(1)
		}
		cx := min(max(x, r.X), r.X+r.W-1)
		cy := min(max(y, r.Y), r.Y+r.H-1)
		m.Ed.SetCursor(ui.Hit(l, m, cx, cy).Pos, true)
		a.follow = true
	}
}

// scrollTo sets the first visible line from scrollbar row y.
func (a *App) scrollTo(l ui.Layout, m ui.Model, y int) {
	m.Ed.TopLine = ui.ScrollTopAt(l, m, y)
	m.Ed.TopSub = 0
	a.follow = false
}

// pasteState collects the text of a bracketed paste.
type pasteState struct {
	active  bool
	text    strings.Builder
	last    time.Time // when the paste started or last received a key
	afterCR bool      // the last key was Enter, so a following LF is part of CR LF
}

// handlePaste starts or ends a bracketed paste. A start during a paste and
// an end without one are ignored.
func (a *App) handlePaste(ev *tcell.EventPaste) {
	switch {
	case ev.Start() && !a.paste.active:
		a.paste = pasteState{active: true, last: a.now()}
	case ev.End() && a.paste.active:
		a.endPaste()
	}
}

// addKey appends a key event's text: runes as they are, Enter (CR) and LF as
// one line break (CR LF counts once), Tab as a tab. Every other key is
// dropped. tcell posts a pasted LF byte as KeyCtrlJ with ModCtrl.
func (p *pasteState) addKey(ev *tcell.EventKey, now time.Time) {
	p.last = now
	cr := false
	switch ev.Key() {
	case tcell.KeyRune:
		p.text.WriteRune(ev.Rune())
	case tcell.KeyEnter:
		p.text.WriteByte('\n')
		cr = true
	case tcell.KeyLF, tcell.KeyCtrlJ:
		if !p.afterCR {
			p.text.WriteByte('\n')
		}
	case tcell.KeyTab:
		p.text.WriteByte('\t')
	}
	p.afterCR = cr
}

// stale reports whether a paste is in progress but has had no input for
// pasteTimeout, so that its end marker was probably lost.
func (p *pasteState) stale(now time.Time) bool {
	return p.active && now.Sub(p.last) > pasteTimeout
}

// endPaste inserts the collected text as one undo step; an empty paste
// changes nothing. While a prompt is open the first line goes to its field;
// while a dialog, the help or a menu is open the paste is dropped, so pasted
// letters never press a button or pick an item.
func (a *App) endPaste() {
	text := a.paste.text.String()
	a.paste = pasteState{}
	if a.dialog != nil || a.help != nil || a.menu.open >= 0 {
		return
	}
	if a.prompt != nil {
		a.promptPaste(text)
		return
	}
	if text != "" {
		a.Active().Ed.Paste(text)
		a.follow = true
	}
}
