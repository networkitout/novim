package ui

import (
	"fmt"
	"sort"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/highlight"
)

var styleWhitespace = tcell.StyleDefault.Foreground(tcell.ColorGray)

// Whitespace glyphs drawn when Model.ShowWhitespace is set.
const (
	glyphSpace = "·"
	glyphTab   = "→"
)

// StyleFor is the style of text of syntax kind k: a foreground colour from
// the 16-colour palette, or bold or italic, on the default background.
func StyleFor(k highlight.Kind) tcell.Style {
	st := tcell.StyleDefault
	switch k {
	case highlight.Keyword:
		return st.Foreground(tcell.ColorPurple)
	case highlight.String:
		return st.Foreground(tcell.ColorGreen)
	case highlight.Comment:
		return st.Foreground(tcell.ColorGray)
	case highlight.Number:
		return st.Foreground(tcell.ColorOlive)
	case highlight.Type:
		return st.Foreground(tcell.ColorTeal)
	case highlight.Function:
		return st.Foreground(tcell.ColorBlue)
	case highlight.Constant:
		return st.Foreground(tcell.ColorRed)
	case highlight.Heading:
		return st.Bold(true)
	case highlight.Emphasis:
		return st.Italic(true)
	}
	return st
}

// visRow is one screen row of the text area: bytes [from, to) of buffer
// line li, which is visual row sub of that line. last is set on the line's
// final visual row.
type visRow struct {
	li, sub  int
	from, to int
	last     bool
}

// wrapWidth is the width rows wrap at, 0 when soft wrap is off.
func wrapWidth(l Layout, m Model) int {
	if m.SoftWrap {
		return l.Text.W
	}
	return 0
}

// textRows lists the visual rows shown in the text area, from TopLine and
// TopSub down, stopping at the last line. Only lines on screen are wrapped.
func textRows(l Layout, m Model) []visRow {
	ed := m.Ed
	if ed == nil || l.Text.H <= 0 {
		return nil
	}
	width := wrapWidth(l, m)
	rows := make([]visRow, 0, l.Text.H)
	sub := ed.TopSub
	for li := max(ed.TopLine, 0); li < ed.Buf.LineCount() && len(rows) < l.Text.H; li++ {
		line := ed.Buf.Line(li)
		starts := buffer.WrapLine(line, width, ed.TabWidth)
		sub = min(max(sub, 0), len(starts)-1)
		for r := sub; r < len(starts) && len(rows) < l.Text.H; r++ {
			end := len(line)
			if r+1 < len(starts) {
				end = starts[r+1]
			}
			rows = append(rows, visRow{li: li, sub: r, from: starts[r], to: end, last: r+1 == len(starts)})
		}
		sub = 0
	}
	return rows
}

// MoreBelow reports whether text lies below the text area's last row: a
// later visual row of the line shown there, or a later line.
func MoreBelow(l Layout, m Model) bool {
	rows := textRows(l, m)
	if len(rows) == 0 || len(rows) < l.Text.H {
		return false
	}
	last := rows[len(rows)-1]
	return !last.last || last.li < m.Ed.Buf.LineCount()-1
}

// drawGutter numbers the first visual row of each line; continuation rows
// have an empty gutter.
func drawGutter(s tcell.Screen, r Rect, rows []visRow) {
	if r.W == 0 {
		return
	}
	digits := r.W - 4
	for i, row := range rows {
		if row.sub == 0 {
			putText(s, r.X, r.Y+i, r.W, fmt.Sprintf(" %*d │ ", digits, row.li+1), styleGutter)
		}
	}
}

func drawText(s tcell.Screen, r Rect, m Model, rows []visRow) {
	ed := m.Ed
	from, to, hasSel := ed.Selection()
	wrap := m.SoftWrap
	var marks []span
	li := -1
	var line string
	var sel span
	var spans []highlight.Span
	for i, row := range rows {
		if row.li != li {
			li = row.li
			line = ed.Buf.Line(li)
			sel = span{}
			if hasSel {
				sel = lineSpan(li, len(line), from, to)
			}
			marks = lineMarks(marks[:0], m, li)
			spans = nil
			if m.Spans != nil {
				spans = m.Spans(li, len(line))
			}
		}
		rt := rowText{
			line: line, from: row.from, to: row.to, last: row.last,
			tabWidth: ed.TabWidth, sel: sel, marks: marks, spans: spans,
			whitespace: m.ShowWhitespace,
		}
		if !wrap {
			// start at the cluster under the left edge, measured from the
			// start of the line
			rt.from = buffer.DisplayToCol(line, ed.LeftCol, ed.TabWidth)
			rt.x = buffer.ColToDisplay(line, rt.from, ed.TabWidth)
			rt.left = ed.LeftCol
		}
		drawRow(s, r.X, r.Y+i, r.W, rt)
	}
}

// lineMarks appends to dst the matches on line li other than the current
// one, as byte spans.
func lineMarks(dst []span, m Model, li int) []span {
	i := sort.Search(len(m.Matches), func(i int) bool { return m.Matches[i].To.Line >= li })
	for ; i < len(m.Matches) && m.Matches[i].From.Line <= li; i++ {
		if i == m.CurrentMatch {
			continue
		}
		mt := m.Matches[i]
		sp := span{0, len(m.Ed.Buf.Line(li))}
		if mt.From.Line == li {
			sp.from = mt.From.Col
		}
		if mt.To.Line == li {
			sp.to = mt.To.Col
		}
		dst = append(dst, sp)
	}
	return dst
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

// marked reports whether col lies in one of marks, which are ordered and do
// not overlap.
func marked(marks []span, col int) bool {
	i := sort.Search(len(marks), func(i int) bool { return marks[i].to > col })
	return i < len(marks) && marks[i].has(col)
}

// rowText is one visual row to draw: bytes [from, to) of line, the first of
// which starts at display column x; display column left is at the row's
// screen start. Tab stops count from where x is 0.
type rowText struct {
	line       string
	from, to   int
	x, left    int
	tabWidth   int
	last       bool // the row ends the line: a selected line break shows after it
	sel        span
	marks      []span
	spans      []highlight.Span // syntax spans of the line, ordered
	whitespace bool             // draw spaces and tabs as glyphs
}

// drawLine draws the part of a single-row line visible from display column
// left in a row of width cells starting at screen column x0.
func drawLine(s tcell.Screen, x0, y, width int, line string, left, tabWidth int, sel span, marks []span) {
	drawRow(s, x0, y, width, rowText{line: line, to: len(line), left: left, tabWidth: tabWidth, last: true, sel: sel, marks: marks})
}

// drawRow draws a row in width cells from screen column x0. Tabs are
// expanded; a cluster cut by either edge is left blank; zero-width clusters
// take no cell. A cell's style is, in order of precedence: reverse video
// when selected, underlined when inside a mark, its syntax colour, gray for
// a whitespace glyph, else the default. Control glyphs stay gray when
// selected or marked. Drawing stops at the right edge, so only the visible
// part of a long line is measured.
func drawRow(s tcell.Screen, x0, y, width int, rt rowText) {
	line, left := rt.line, rt.left
	si := sort.Search(len(rt.spans), func(i int) bool { return rt.spans[i].End > rt.from })
	col := rt.x // display column of the current cluster
	for c := rt.from; c < rt.to; {
		n := buffer.NextCol(line, c)
		cluster := line[c:n]
		for si < len(rt.spans) && rt.spans[si].End <= c {
			si++
		}
		kind := highlight.Plain
		if si < len(rt.spans) && rt.spans[si].Start <= c {
			kind = rt.spans[si].Kind
		}
		st := cellStyle(cluster, rt.sel.has(c), marked(rt.marks, c), kind, rt.whitespace)
		g := cellGlyph(cluster, rt.whitespace)
		c = n
		cw := buffer.CellWidth(cluster, col, rt.tabWidth)
		start := col
		col += cw
		if cw == 0 || col <= left {
			continue
		}
		if start-left >= width {
			return
		}
		if cluster == "\t" {
			// a tab shows its visible part as blanks after its glyph
			for x := max(start, left); x < min(col, left+width); x++ {
				cell := " "
				if x == start {
					cell = g
				}
				if cell != " " || st != styleText {
					s.Put(x0+x-left, y, cell, st)
				}
			}
			continue
		}
		if start < left || start-left+cw > width {
			continue // cut by the left or right edge: not drawn
		}
		s.Put(x0+start-left, y, g, st)
	}
	if rt.last && rt.sel.has(len(line)) && col >= left && col-left < width {
		s.Put(x0+col-left, y, " ", styleText.Reverse(true))
	}
}

// cellGlyph is what one cluster is drawn as; for a tab, its first cell.
func cellGlyph(cluster string, whitespace bool) string {
	switch {
	case cluster == "\t" && whitespace:
		return glyphTab
	case cluster == "\t":
		return " "
	case cluster == " " && whitespace:
		return glyphSpace
	}
	g, _ := glyph(cluster)
	return g
}

// cellStyle is the style of one cluster; see drawRow.
func cellStyle(cluster string, selected, underline bool, kind highlight.Kind, whitespace bool) tcell.Style {
	base := styleText
	control := false
	if cluster != "\t" {
		_, base = glyph(cluster)
		control = base == styleControl
	}
	switch {
	case selected:
		return base.Reverse(true)
	case underline:
		return base.Underline(true)
	case control:
		return base
	case kind != highlight.Plain:
		return StyleFor(kind)
	case whitespace && (cluster == " " || cluster == "\t"):
		return styleWhitespace
	}
	return base
}

// cursorCell returns the text-area cell of the cursor, ok false when it is
// not on one of the rows shown. With soft wrap a cursor at or past the text
// width is placed on its row's last cell.
func cursorCell(l Layout, m Model, rows []visRow) (x, y int, ok bool) {
	ed := m.Ed
	cur := ed.Cursor
	found := -1
	for i, row := range rows {
		if row.li == cur.Line && row.from <= cur.Col {
			found = i
		}
	}
	if found < 0 {
		return 0, 0, false
	}
	row := rows[found]
	if cur.Col > row.to || (cur.Col == row.to && !row.last) {
		return 0, 0, false // on a row below the screen
	}
	line := ed.Buf.Line(cur.Line)
	if m.SoftWrap {
		// at the end of a full row, or after a blank hanging past the
		// width, the cursor stays on the row's last cell
		x := buffer.ColToDisplayFrom(line, row.from, cur.Col, ed.TabWidth)
		return min(x, max(wrapWidth(l, m)-1, 0)), found, true
	}
	return buffer.ColToDisplay(line, cur.Col, ed.TabWidth) - ed.LeftCol, found, true
}

func placeCursor(s tcell.Screen, l Layout, m Model, rows []visRow) {
	r := l.Text
	x, y, ok := cursorCell(l, m, rows)
	if ok && x >= 0 && x < r.W && y >= 0 && y < r.H {
		s.ShowCursor(r.X+x, r.Y+y)
	}
}

// textPos maps cell (x, y) of the text area to a buffer position: the
// grapheme boundary at or before the cell, the end of the line right of its
// last character (on a row followed by another row of the same line, the
// last position before the break), and the end of the buffer below the
// last line.
func textPos(l Layout, m Model, x, y int) buffer.Pos {
	ed := m.Ed
	rows := textRows(l, m)
	i := y - l.Text.Y
	if i < 0 || i >= len(rows) {
		return ed.Buf.End()
	}
	row := rows[i]
	line := ed.Buf.Line(row.li)
	dx := x - l.Text.X
	if !m.SoftWrap {
		return buffer.Pos{Line: row.li, Col: buffer.DisplayToCol(line, dx+ed.LeftCol, ed.TabWidth)}
	}
	col := row.from + buffer.DisplayToCol(line[row.from:row.to], dx, ed.TabWidth)
	if !row.last && col >= row.to {
		col = buffer.PrevCol(line, row.to)
	}
	return buffer.Pos{Line: row.li, Col: col}
}

// gutterPos is the start of the line shown on screen row y, or the end of
// the buffer below the last line.
func gutterPos(l Layout, m Model, y int) buffer.Pos {
	rows := textRows(l, m)
	if i := y - l.Gutter.Y; i >= 0 && i < len(rows) {
		return buffer.Pos{Line: rows[i].li}
	}
	return m.Ed.Buf.End()
}
