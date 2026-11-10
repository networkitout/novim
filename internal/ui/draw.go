package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"novim/internal/buffer"
)

var (
	styleText    = tcell.StyleDefault
	styleGutter  = tcell.StyleDefault.Foreground(tcell.ColorGray)
	styleControl = tcell.StyleDefault.Foreground(tcell.ColorGray)
	styleStatus  = tcell.StyleDefault.Reverse(true)
	styleScroll  = tcell.StyleDefault.Foreground(tcell.ColorGray)
)

// Scrollbar glyphs.
const (
	glyphTrack = "░"
	glyphThumb = "█"
)

// Draw clears the screen, draws every region of m, positions the cursor and
// shows the result. It returns the layout it used. The help screen, when
// open, replaces everything else; an open menu hides the cursor.
func Draw(s tcell.Screen, m Model) Layout {
	w, h := s.Size()
	l := Compute(w, h, m)
	s.Clear()
	s.HideCursor()
	if m.Help != nil {
		drawHelp(s, w, h, m.Help)
		s.Show()
		return l
	}
	if m.Ed != nil {
		drawMenuBar(s, l.Menu, m.Menu)
		drawTabs(s, l.Tabs, m)
		drawGutter(s, l.Gutter, m)
		drawText(s, l.Text, m)
		drawScrollbar(s, l, m)
		switch {
		case m.Dialog != nil:
			drawDialog(s, l.Prompt, m.Dialog)
		case m.Prompt != nil:
			drawPrompt(s, l.Prompt, m.Prompt)
		case l.Menu.H > 0 && m.Menu.Open >= 0:
			// a menu is open: no cursor
		default:
			placeCursor(s, l.Text, m)
		}
		drawStatus(s, l.Status, m)
		drawDropdown(s, l.Dropdown, m.Menu)
	}
	s.Show()
	return l
}

// glyph returns what to draw for one non-tab cluster and its style.
// Control characters become a one-cell substitute glyph.
func glyph(cluster string) (string, tcell.Style) {
	if r, _ := utf8.DecodeRuneInString(cluster); buffer.IsControl(r) {
		return string(buffer.ControlGlyph(r)), styleControl
	}
	return cluster, styleText
}

// putText draws str from (x, y) within maxW cells, one grapheme cluster at a
// time, drawing control characters as glyphs and a tab as one space. It
// returns the number of cells used.
func putText(s tcell.Screen, x, y, maxW int, str string, style tcell.Style) int {
	used := 0
	for str != "" {
		var cluster string
		cluster, str, _, _ = uniseg.FirstGraphemeClusterInString(str, -1)
		g, _ := glyph(cluster)
		if cluster == "\t" {
			g = " "
		}
		cw := buffer.CellWidth(cluster, used, 1) // tab width 1: a tab is one space
		if cw == 0 {
			continue
		}
		if used+cw > maxW {
			break
		}
		s.Put(x+used, y, g, style)
		used += cw
	}
	return used
}

func drawGutter(s tcell.Screen, r Rect, m Model) {
	if r.W == 0 {
		return
	}
	digits := r.W - 4
	for row := 0; row < r.H; row++ {
		li := m.Ed.TopLine + row
		if li >= m.Ed.Buf.LineCount() {
			break
		}
		putText(s, r.X, r.Y+row, r.W, fmt.Sprintf(" %*d │ ", digits, li+1), styleGutter)
	}
}

func drawText(s tcell.Screen, r Rect, m Model) {
	from, to, hasSel := m.Ed.Selection()
	// the first match on or after the first visible line
	mi := sort.Search(len(m.Matches), func(i int) bool { return m.Matches[i].From.Line >= m.Ed.TopLine })
	var marks []span
	for row := 0; row < r.H; row++ {
		li := m.Ed.TopLine + row
		if li >= m.Ed.Buf.LineCount() {
			break
		}
		line := m.Ed.Buf.Line(li)
		sel := span{}
		if hasSel {
			sel = lineSpan(li, len(line), from, to)
		}
		marks = marks[:0]
		for ; mi < len(m.Matches) && m.Matches[mi].From.Line == li; mi++ {
			if mi != m.CurrentMatch {
				marks = append(marks, span{m.Matches[mi].From.Col, m.Matches[mi].To.Col})
			}
		}
		drawLine(s, r.X, r.Y+row, r.W, line, m.Ed.LeftCol, m.Ed.TabWidth, sel, marks)
	}
}

// span is the selected byte range [from, to) of one line; to == len(line)+1
// means the line break is selected too. An empty span selects nothing.
type span struct{ from, to int }

func (sp span) has(col int) bool { return col >= sp.from && col < sp.to }

// lineSpan is the part of the selection from..to that lies on line li, whose
// length is n.
func lineSpan(li, n int, from, to buffer.Pos) span {
	if li < from.Line || li > to.Line {
		return span{}
	}
	sp := span{0, n + 1}
	if li == from.Line {
		sp.from = from.Col
	}
	if li == to.Line {
		sp.to = to.Col
	}
	return sp
}

// marked reports whether col lies in one of the spans.
func marked(marks []span, col int) bool {
	for _, sp := range marks {
		if sp.has(col) {
			return true
		}
	}
	return false
}

// drawLine draws the part of line visible from display column left in a
// row of width cells starting at screen column x0. Tabs are expanded; a
// cluster cut by either edge is left blank; zero-width clusters take no cell.
// Selected clusters, and a selected line break, are drawn in reverse video;
// clusters inside one of the marks are underlined.
func drawLine(s tcell.Screen, x0, y, width int, line string, left, tabWidth int, sel span, marks []span) {
	col := 0 // display column of the current cluster
	for c := 0; c < len(line); {
		n := buffer.NextCol(line, c)
		cluster := line[c:n]
		selected := sel.has(c)
		underline := marked(marks, c)
		c = n
		cw := buffer.CellWidth(cluster, col, tabWidth)
		g, style := "", styleText
		if cluster != "\t" {
			g, style = glyph(cluster)
		}
		if selected {
			style = style.Reverse(true)
		}
		if underline {
			style = style.Underline(true)
		}
		start := col
		col += cw
		if cw == 0 || col <= left {
			continue
		}
		if start-left >= width {
			return
		}
		if cluster == "\t" {
			// a tab shows its visible part as blanks, reversed when selected
			// and underlined when marked
			if selected || underline {
				for x := max(start, left); x < min(col, left+width); x++ {
					s.Put(x0+x-left, y, " ", style)
				}
			}
			continue
		}
		if start < left || start-left+cw > width {
			continue // cut by the left or right edge: not drawn
		}
		s.Put(x0+start-left, y, g, style)
	}
	if sel.has(len(line)) && col >= left && col-left < width {
		s.Put(x0+col-left, y, " ", styleText.Reverse(true))
	}
}

// drawScrollbar draws the track and the thumb in the scroll column.
func drawScrollbar(s tcell.Screen, l Layout, m Model) {
	r := l.Scroll
	if r.W == 0 || r.H == 0 {
		return
	}
	top, height := scrollThumb(l, m)
	for row := 0; row < r.H; row++ {
		g := glyphTrack
		if row >= top && row < top+height {
			g = glyphThumb
		}
		s.Put(r.X, r.Y+row, g, styleScroll)
	}
}

func placeCursor(s tcell.Screen, r Rect, m Model) {
	ed := m.Ed
	x := buffer.ColToDisplay(ed.Buf.Line(ed.Cursor.Line), ed.Cursor.Col, ed.TabWidth) - ed.LeftCol
	y := ed.Cursor.Line - ed.TopLine
	if x >= 0 && x < r.W && y >= 0 && y < r.H {
		s.ShowCursor(r.X+x, r.Y+y)
	}
}

// statusLeft is the message, or the name with its modified marker and note.
func statusLeft(m Model) string {
	if m.Status != "" {
		return m.Status
	}
	left := m.Name
	if m.Ed.Modified() {
		left += " ●"
	}
	if m.Note != "" {
		left += " (" + m.Note + ")"
	}
	return left
}

// statusRight joins the fields that fit in avail cells, dropping fields
// from the end until the rest fits.
func statusRight(m Model, avail int) string {
	ed := m.Ed
	col := buffer.ColToDisplay(ed.Buf.Line(ed.Cursor.Line), ed.Cursor.Col, ed.TabWidth) + 1
	fields := []string{fmt.Sprintf("Ln %d, Col %d", ed.Cursor.Line+1, col), "UTF-8", "LF"}
	if ed.CRLF {
		fields[2] = "CRLF"
	}
	if ed.UseSpaces {
		fields = append(fields, fmt.Sprintf("Spaces:%d", ed.TabWidth))
	} else {
		fields = append(fields, "Tabs")
	}
	if m.Language != "" {
		fields = append(fields, m.Language)
	}
	for n := len(fields); n > 0; n-- {
		right := fields[0]
		if n > 1 {
			right += "   " + strings.Join(fields[1:n], "  ")
		}
		if uniseg.StringWidth(right) <= avail {
			return right
		}
	}
	return ""
}

func drawStatus(s tcell.Screen, r Rect, m Model) {
	if r.H == 0 {
		return
	}
	for x := 0; x < r.W; x++ {
		s.Put(r.X+x, r.Y, " ", styleStatus)
	}
	used := putText(s, r.X, r.Y, r.W, statusLeft(m), styleStatus)
	right := statusRight(m, r.W-used-2)
	if right != "" {
		putText(s, r.X+r.W-uniseg.StringWidth(right), r.Y, r.W, right, styleStatus)
	}
}
