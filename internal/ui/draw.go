package ui

import (
	"fmt"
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
)

// Draw clears the screen, draws every region of m, positions the cursor and
// shows the result. It returns the layout it used.
func Draw(s tcell.Screen, m Model) Layout {
	w, h := s.Size()
	l := Compute(w, h, m)
	s.Clear()
	s.HideCursor()
	if m.Ed != nil {
		drawGutter(s, l.Gutter, m)
		drawText(s, l.Text, m)
		placeCursor(s, l.Text, m)
		drawStatus(s, l.Status, m)
	}
	s.Show()
	return l
}

// glyph returns what to draw for one non-tab cluster, its width in cells and
// its style. Control characters become a one-cell substitute glyph.
func glyph(cluster string) (string, int, tcell.Style) {
	if r, _ := utf8.DecodeRuneInString(cluster); buffer.IsControl(r) {
		return string(buffer.ControlGlyph(r)), 1, styleControl
	}
	return cluster, uniseg.StringWidth(cluster), styleText
}

// putText draws str from (x, y) within maxW cells, one grapheme cluster at a
// time, drawing control characters as glyphs and a tab as one space. It
// returns the number of cells used.
func putText(s tcell.Screen, x, y, maxW int, str string, style tcell.Style) int {
	used := 0
	for str != "" {
		var cluster string
		cluster, str, _, _ = uniseg.FirstGraphemeClusterInString(str, -1)
		g, cw, _ := glyph(cluster)
		if cluster == "\t" {
			g, cw = " ", 1
		}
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
	for row := 0; row < r.H; row++ {
		li := m.Ed.TopLine + row
		if li >= m.Ed.Buf.LineCount() {
			break
		}
		drawLine(s, r.X, r.Y+row, r.W, m.Ed.Buf.Line(li), m.Ed.LeftCol, m.Ed.TabWidth)
	}
}

// drawLine draws the part of line visible from display column left in a
// row of width cells starting at screen column x0. Tabs are expanded; a
// cluster cut by either edge is left blank; zero-width clusters take no cell.
func drawLine(s tcell.Screen, x0, y, width int, line string, left, tabWidth int) {
	col := 0 // display column of the current cluster
	for c := 0; c < len(line); {
		n := buffer.NextCol(line, c)
		cluster := line[c:n]
		c = n
		var g string
		var cw int
		style := styleText
		if cluster == "\t" {
			cw = 1
			if tabWidth > 0 {
				cw = tabWidth - col%tabWidth
			}
		} else {
			g, cw, style = glyph(cluster)
		}
		start := col
		col += cw
		if cw == 0 || col <= left {
			continue
		}
		if start-left >= width {
			return
		}
		if start < left || start-left+cw > width {
			// cut by the left or right edge: tabs show their visible part as
			// blanks (already cleared), other clusters are not drawn.
			continue
		}
		if g != "" {
			s.Put(x0+start-left, y, g, style)
		}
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
