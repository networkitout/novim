package ui

import (
	"strconv"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/editor"
	"github.com/networkitout/novim/internal/highlight"
	"github.com/networkitout/novim/internal/search"
)

// minScrollbarText is the narrowest text area that gets a scrollbar.
const minScrollbarText = 10

// Rect is a screen region; W or H is 0 when the region is absent.
type Rect struct{ X, Y, W, H int }

// Layout is the screen divided into regions; absent regions are zero-size.
type Layout struct {
	Menu, Tabs, Gutter, Text, Scroll, Prompt, Status Rect
	Dropdown                                         Rect // the open menu's items, drawn over the rest
}

// Model is everything Draw needs to render one frame.
type Model struct {
	Ed           *editor.Editor
	Name         string // display name; "untitled" when Ed.Path == ""
	LineNumbers  bool
	Status       string // transient message; "" shows the normal left field
	Note         string // tab status note such as "read-only", shown in parentheses
	Language     string
	Prompt       *PromptView    // the open prompt, nil when none
	Matches      []search.Match // underlined in the text, in document order
	CurrentMatch int            // index in Matches of the current match (drawn as the selection), -1 when none
	Dialog       *DialogView    // the open confirmation dialog, nil when none; it hides Prompt
	Tabs         []TabView      // the open tabs; the tab bar is shown for two or more
	ActiveTab    int            // index in Tabs of the active tab
	Menu         MenuView       // the menu bar; it is shown when it has titles
	Help         *HelpView      // the help screen, nil when closed; it hides everything else
	// Spans returns the syntax spans of a line clamped to lineLen; nil
	// draws everything plain.
	Spans          func(line, lineLen int) []highlight.Span
	ShowWhitespace bool // draw spaces as · and tabs as →
	SoftWrap       bool // wrap lines at the text area's width
}

// gutterWidth is the width of " 12 │ ": a leading space, the right-aligned
// line number, a space, the bar and a space.
func gutterWidth(lineCount int) int {
	return len(strconv.Itoa(lineCount)) + 4
}

// Compute divides a w x h screen: the text area fills everything except the
// last row, which is the status bar, the top row, which is the menu bar when
// the model has menu titles and the screen at least four rows, the row
// below it, which is the tab bar while there are two or more tabs, and the
// prompt rows above the status bar: one per field while a prompt is open,
// one while a dialog is (which hides the prompt). With fewer than two rows
// there is no status bar, and the tab bar is dropped when it would leave no
// text row; the prompt keeps at least one row even when that leaves no text
// row. The open menu's dropdown lies over the rows below the menu bar.
// When the gutter would leave no text column it is dropped. The rightmost
// column becomes the scrollbar when the lines do not all fit and the text
// area is at least ten columns wide.
func Compute(w, h int, m Model) Layout {
	var l Layout
	if w <= 0 || h <= 0 {
		return l
	}
	textH := h
	if h >= 2 {
		textH = h - 1
		l.Status = Rect{0, h - 1, w, 1}
	}
	top := 0
	if len(m.Menu.Titles) > 0 && h >= minMenuRows {
		l.Menu = Rect{0, 0, w, 1}
		top = 1
		textH--
	}
	if len(m.Tabs) >= 2 && textH >= 2 {
		l.Tabs = Rect{0, top, w, 1}
		top++
		textH--
	}
	if m.Prompt != nil || m.Dialog != nil {
		rows := 1
		if m.Dialog == nil {
			rows = max(len(m.Prompt.Fields), 1)
		}
		rows = min(rows, textH)
		textH -= rows
		l.Prompt = Rect{0, top + textH, w, rows}
	}
	gw := 0
	if m.LineNumbers && m.Ed != nil {
		gw = gutterWidth(m.Ed.Buf.LineCount())
		if w < gw+1 {
			gw = 0
		}
	}
	if gw > 0 {
		l.Gutter = Rect{0, top, gw, textH}
	}
	l.Text = Rect{gw, top, w - gw, textH}
	if m.Ed != nil && l.Text.W >= minScrollbarText && m.Ed.Buf.LineCount() > textH {
		l.Text.W--
		l.Scroll = Rect{w - 1, top, 1, textH}
	}
	l.Dropdown = dropdownRect(l, h, m.Menu)
	return l
}

// Region is a part of the screen, as reported by Hit.
type Region int

// The regions Hit distinguishes.
const (
	None Region = iota
	InText
	InGutter
	InScroll
	InTab
	InMenu   // Index is the title's index in MenuView.Titles, -1 between titles
	InPrompt // Index is the prompt row, which is also the field index
	InToggle // Index is the toggle's index in PromptView.Toggles
	InStatus
	InButton   // Index is the button's index in DialogView.Buttons
	InMenuItem // Index is the item's index in MenuView.Items
)

// Target is what lies under a screen cell. Pos is set for InText and
// InGutter; Index is for tabs, menus, prompt rows, toggles and buttons.
type Target struct {
	Region Region
	Pos    buffer.Pos
	Index  int
}

func (r Rect) contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Hit reports what is at screen cell (x, y). In the text area the position
// is the grapheme boundary at or before the cell, the end of the line right
// of its last character (with soft wrap, right of a row that the line
// continues after, the last position before the break), and the end of the
// buffer below the last line. In the gutter it is the start of the row's
// line. Rows are visual rows when soft wrap is on. On the tab bar it is the
// tab's index; a separator or a scroll indicator is None. The open menu's
// dropdown lies over everything else.
func Hit(l Layout, m Model, x, y int) Target {
	switch {
	case l.Dropdown.contains(x, y):
		return dropdownHit(l.Dropdown, m.Menu, y)
	case m.Ed != nil && l.Text.contains(x, y):
		return Target{Region: InText, Pos: textPos(l, m, x, y)}
	case m.Ed != nil && l.Gutter.contains(x, y):
		return Target{Region: InGutter, Pos: gutterPos(l, m, y)}
	case l.Scroll.contains(x, y):
		return Target{Region: InScroll}
	case l.Tabs.contains(x, y):
		return tabHit(l.Tabs, m, x)
	case l.Menu.contains(x, y):
		return menuHit(l.Menu, m.Menu, x)
	case l.Prompt.contains(x, y) && m.Dialog != nil:
		return dialogHit(l.Prompt, m.Dialog, x)
	case l.Prompt.contains(x, y):
		return promptHit(l.Prompt, m.Prompt, x, y)
	case l.Status.contains(x, y):
		return Target{Region: InStatus}
	}
	return Target{Region: None}
}

// scrollRange returns the number of rows the scrollbar represents and the
// largest TopLine that still fills the text area.
func scrollRange(l Layout, m Model) (total, maxTop int) {
	total = m.Ed.Buf.LineCount()
	return total, max(0, total-l.Scroll.H)
}

// scrollThumb returns the first scrollbar row of the thumb and its height.
func scrollThumb(l Layout, m Model) (top, height int) {
	rows := l.Scroll.H
	total, maxTop := scrollRange(l, m)
	height = max(1, rows*rows/total)
	if maxTop == 0 {
		return 0, height
	}
	top = min(m.Ed.TopLine, maxTop) * (rows - height) / maxTop
	return top, height
}

// ScrollTopAt is the TopLine that a press on scrollbar row y (a screen row,
// clamped to the scrollbar) asks for: the top row shows the start of the
// buffer, the bottom row its last page. It is 0 without a scrollbar.
func ScrollTopAt(l Layout, m Model, y int) int {
	rows := l.Scroll.H
	if rows <= 1 {
		return 0
	}
	_, maxTop := scrollRange(l, m)
	row := min(max(y-l.Scroll.Y, 0), rows-1)
	return (row*maxTop + (rows-1)/2) / (rows - 1)
}
