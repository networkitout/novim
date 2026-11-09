package ui

import (
	"strconv"

	"novim/internal/editor"
)

// Rect is a screen region; W or H is 0 when the region is absent.
type Rect struct{ X, Y, W, H int }

// Layout is the screen divided into regions; absent regions are zero-size.
type Layout struct {
	Menu, Tabs, Gutter, Text, Scroll, Prompt, Status Rect
}

// Model is everything Draw needs to render one frame.
type Model struct {
	Ed          *editor.Editor
	Name        string // display name; "untitled" when Ed.Path == ""
	LineNumbers bool
	Status      string // transient message; "" shows the normal left field
	Note        string // tab status note such as "read-only", shown in parentheses
	Language    string
	// fields added by later tasks: Tabs, Menu, Prompt, Matches, Spans, ShowWhitespace, Dialog
}

// gutterWidth is the width of " 12 │ ": a leading space, the right-aligned
// line number, a space, the bar and a space.
func gutterWidth(lineCount int) int {
	return len(strconv.Itoa(lineCount)) + 4
}

// Compute divides a w x h screen: the text area fills everything except the
// last row, which is the status bar. With fewer than two rows there is no
// status bar; when the gutter would leave no text column it is dropped.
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
	gw := 0
	if m.LineNumbers && m.Ed != nil {
		gw = gutterWidth(m.Ed.Buf.LineCount())
		if w < gw+1 {
			gw = 0
		}
	}
	if gw > 0 {
		l.Gutter = Rect{0, 0, gw, textH}
	}
	l.Text = Rect{gw, 0, w - gw, textH}
	return l
}
