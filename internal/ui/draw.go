package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/networkitout/novim/internal/buffer"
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
		rows := textRows(l, m)
		drawGutter(s, l.Gutter, rows)
		drawText(s, l.Text, m, rows)
		drawScrollbar(s, l, m)
		switch {
		case m.Dialog != nil:
			drawDialog(s, l.Prompt, m.Dialog)
		case m.Prompt != nil:
			drawPrompt(s, l.Prompt, m.Prompt)
		case l.Menu.H > 0 && m.Menu.Open >= 0:
			// a menu is open: no cursor
		default:
			placeCursor(s, l, m, rows)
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
