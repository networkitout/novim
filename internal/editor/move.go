package editor

import (
	"unicode"
	"unicode/utf8"

	"novim/internal/buffer"
)

// Move applies motion m. With extend the selection grows from its anchor
// (starting at the old cursor if there was none); without it the selection is
// cleared, and Left/Right collapse an existing selection to its start/end.
func (e *Editor) Move(m Motion, extend bool) {
	e.Hist.Seal()
	vertical := m == Up || m == Down || m == PageUp || m == PageDown
	if !vertical {
		e.desired = -1
	}
	if !extend && e.HasSel && (m == Left || m == Right) {
		if from, to, ok := e.orderedSel(); ok {
			if m == Left {
				e.Cursor = from
			} else {
				e.Cursor = to
			}
			e.HasSel = false
			return
		}
		e.HasSel = false // empty selection: fall through to a normal move
	}
	e.beginSelection(extend)

	switch m {
	case Left:
		e.Cursor = e.left(e.Cursor)
	case Right:
		e.Cursor = e.right(e.Cursor)
	case Up:
		e.moveRows(-1)
	case Down:
		e.moveRows(1)
	case PageUp:
		e.moveRows(-e.pageStep())
	case PageDown:
		e.moveRows(e.pageStep())
	case WordLeft:
		e.Cursor = e.wordLeft(e.Cursor)
	case WordRight:
		e.Cursor = e.wordRight(e.Cursor)
	case LineStart:
		e.lineStart()
	case LineEnd:
		e.lineEnd()
	case FileStart:
		e.Cursor = buffer.Pos{}
	case FileEnd:
		e.Cursor = e.Buf.End()
	}
}

// SetCursor moves the cursor to p (clamped), extending the selection if asked.
func (e *Editor) SetCursor(p buffer.Pos, extend bool) {
	e.Hist.Seal()
	e.desired = -1
	e.beginSelection(extend)
	e.Cursor = e.Buf.Clamp(p)
}

// beginSelection prepares for a cursor move: it anchors a new selection at
// the cursor when extending, or drops the selection otherwise.
func (e *Editor) beginSelection(extend bool) {
	if !extend {
		e.HasSel = false
		return
	}
	if !e.HasSel {
		e.Anchor = e.Cursor
		e.HasSel = true
	}
}

func (e *Editor) orderedSel() (from, to buffer.Pos, ok bool) {
	if !e.HasSel || e.Anchor == e.Cursor {
		return buffer.Pos{}, buffer.Pos{}, false
	}
	from, to = e.Anchor, e.Cursor
	if to.Less(from) {
		from, to = to, from
	}
	return from, to, true
}

// Selection returns the selection ordered start to end; ok is false when
// there is no selection or it is empty.
func (e *Editor) Selection() (from, to buffer.Pos, ok bool) { return e.orderedSel() }

// SelectedText returns the selected text, or "" when nothing is selected.
func (e *Editor) SelectedText() string {
	from, to, ok := e.orderedSel()
	if !ok {
		return ""
	}
	return e.Buf.Text(from, to)
}

// SelectAll selects the whole buffer, leaving the cursor at its end.
func (e *Editor) SelectAll() {
	e.Hist.Seal()
	e.desired = -1
	e.Anchor, e.Cursor, e.HasSel = buffer.Pos{}, e.Buf.End(), true
}

// ClearSelection drops the selection without moving the cursor.
func (e *Editor) ClearSelection() { e.HasSel = false }

// SelectWordAt selects the word under p. A character that is not part of a
// word (a space, punctuation) is selected on its own. At the end of a line the
// last character before p is used; on an empty line nothing is selected.
func (e *Editor) SelectWordAt(p buffer.Pos) {
	e.Hist.Seal()
	e.desired = -1
	p = e.Buf.Clamp(p)
	line := e.Buf.Line(p.Line)
	if line == "" {
		e.Cursor, e.HasSel = p, false
		return
	}
	if p.Col >= len(line) {
		p.Col = buffer.PrevCol(line, len(line))
	}
	start, end := p.Col, buffer.NextCol(line, p.Col)
	if isWordAt(line, p.Col) {
		for start > 0 && isWordAt(line, buffer.PrevCol(line, start)) {
			start = buffer.PrevCol(line, start)
		}
		for end < len(line) && isWordAt(line, end) {
			end = buffer.NextCol(line, end)
		}
	}
	e.Anchor = buffer.Pos{Line: p.Line, Col: start}
	e.Cursor = buffer.Pos{Line: p.Line, Col: end}
	e.HasSel = true
}

// SelectLineAt selects a whole line, including its line break unless it is the
// last line.
func (e *Editor) SelectLineAt(line int) {
	e.Hist.Seal()
	e.desired = -1
	if line < 0 {
		line = 0
	}
	if last := e.Buf.LineCount() - 1; line > last {
		line = last
	}
	e.Anchor = buffer.Pos{Line: line}
	if line < e.Buf.LineCount()-1 {
		e.Cursor = buffer.Pos{Line: line + 1}
	} else {
		e.Cursor = buffer.Pos{Line: line, Col: len(e.Buf.Line(line))}
	}
	e.HasSel = true
}

// --- character and word motions ---

func (e *Editor) left(p buffer.Pos) buffer.Pos {
	if p.Col > 0 {
		return buffer.Pos{Line: p.Line, Col: buffer.PrevCol(e.Buf.Line(p.Line), p.Col)}
	}
	if p.Line > 0 {
		return buffer.Pos{Line: p.Line - 1, Col: len(e.Buf.Line(p.Line - 1))}
	}
	return p
}

func (e *Editor) right(p buffer.Pos) buffer.Pos {
	line := e.Buf.Line(p.Line)
	if p.Col < len(line) {
		return buffer.Pos{Line: p.Line, Col: buffer.NextCol(line, p.Col)}
	}
	if p.Line < e.Buf.LineCount()-1 {
		return buffer.Pos{Line: p.Line + 1}
	}
	return p
}

// isWordAt reports whether the cluster starting at col is a word character:
// a letter, digit or underscore.
func isWordAt(line string, col int) bool {
	r, _ := utf8.DecodeRuneInString(line[col:])
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// wordRight skips non-word characters (line breaks included), then a word.
func (e *Editor) wordRight(p buffer.Pos) buffer.Pos {
	last := e.Buf.LineCount() - 1
	line := e.Buf.Line(p.Line)
	for {
		if p.Col >= len(line) {
			if p.Line >= last {
				return p
			}
			p = buffer.Pos{Line: p.Line + 1}
			line = e.Buf.Line(p.Line)
			continue
		}
		if isWordAt(line, p.Col) {
			break
		}
		p.Col = buffer.NextCol(line, p.Col)
	}
	for p.Col < len(line) && isWordAt(line, p.Col) {
		p.Col = buffer.NextCol(line, p.Col)
	}
	return p
}

// wordLeft skips non-word characters backwards, then a word backwards, so it
// stops at the start of a word.
func (e *Editor) wordLeft(p buffer.Pos) buffer.Pos {
	line := e.Buf.Line(p.Line)
	for {
		if p.Col == 0 {
			if p.Line == 0 {
				return p
			}
			p.Line--
			line = e.Buf.Line(p.Line)
			p.Col = len(line)
			continue
		}
		if isWordAt(line, buffer.PrevCol(line, p.Col)) {
			break
		}
		p.Col = buffer.PrevCol(line, p.Col)
	}
	for p.Col > 0 && isWordAt(line, buffer.PrevCol(line, p.Col)) {
		p.Col = buffer.PrevCol(line, p.Col)
	}
	return p
}

// --- visual rows ---

// rowStarts returns the byte column at which each visual row of buffer line i
// starts; a single row when wrap is off.
func (e *Editor) rowStarts(i int) []int {
	return buffer.WrapLine(e.Buf.Line(i), e.WrapWidth, e.TabWidth)
}

// rowOf returns the index of the visual row containing col.
func rowOf(starts []int, col int) int {
	r := 0
	for i, s := range starts {
		if s <= col {
			r = i
		}
	}
	return r
}

// rowEnd returns the byte column just past visual row r.
func rowEnd(line string, starts []int, r int) int {
	if r+1 < len(starts) {
		return starts[r+1]
	}
	return len(line)
}

// colInRow returns the column in row r nearest display column x (measured
// from the row start). In a row that is followed by another, the result
// stays before the row break.
func colInRow(line string, starts []int, r, x, tabWidth int) int {
	s, end := starts[r], rowEnd(line, starts, r)
	col := s + buffer.DisplayToCol(line[s:end], x, tabWidth)
	if r+1 < len(starts) && col >= end {
		col = buffer.PrevCol(line, end)
	}
	return col
}

func (e *Editor) pageStep() int {
	if n := e.PageRows - 1; n > 1 {
		return n
	}
	return 1
}

// moveRows moves the cursor by n visual rows (negative is up), keeping the
// desired display column. Up from the first row goes to the start of the
// document, Down from the last row to its end.
func (e *Editor) moveRows(n int) {
	if e.desired < 0 {
		line := e.Buf.Line(e.Cursor.Line)
		starts := e.rowStarts(e.Cursor.Line)
		s := starts[rowOf(starts, e.Cursor.Col)]
		e.desired = buffer.ColToDisplayFrom(line, s, e.Cursor.Col, e.TabWidth)
	}
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for ; n > 0; n-- {
		l := e.Cursor.Line
		starts := e.rowStarts(l)
		r := rowOf(starts, e.Cursor.Col)
		switch {
		case step < 0 && r > 0:
			r--
		case step < 0 && l > 0:
			l--
			starts = e.rowStarts(l)
			r = len(starts) - 1
		case step < 0:
			e.Cursor = buffer.Pos{Line: 0, Col: 0}
			return
		case r+1 < len(starts):
			r++
		case l+1 < e.Buf.LineCount():
			l++
			starts = e.rowStarts(l)
			r = 0
		default:
			e.Cursor = e.Buf.End()
			return
		}
		e.Cursor = buffer.Pos{Line: l, Col: colInRow(e.Buf.Line(l), starts, r, e.desired, e.TabWidth)}
	}
}

// lineStart moves to the start of the visual row. On the first row of a line
// it toggles between the first non-blank column and column 0.
func (e *Editor) lineStart() {
	line := e.Buf.Line(e.Cursor.Line)
	starts := e.rowStarts(e.Cursor.Line)
	r := rowOf(starts, e.Cursor.Col)
	s := starts[r]
	indent := 0
	for indent < len(line) && (line[indent] == ' ' || line[indent] == '\t') {
		indent++
	}
	if r == 0 && e.Cursor.Col != indent {
		s = indent
	}
	e.Cursor.Col = s
}

// lineEnd moves to the end of the visual row.
func (e *Editor) lineEnd() {
	line := e.Buf.Line(e.Cursor.Line)
	starts := e.rowStarts(e.Cursor.Line)
	r := rowOf(starts, e.Cursor.Col)
	if r+1 < len(starts) {
		e.Cursor.Col = buffer.PrevCol(line, starts[r+1])
		return
	}
	e.Cursor.Col = len(line)
}

// --- scrolling ---

type rowPos struct{ line, sub int }

func (a rowPos) less(b rowPos) bool {
	return a.line < b.line || (a.line == b.line && a.sub < b.sub)
}

// clampTop forces the scroll position onto an existing visual row.
func (e *Editor) clampTop() {
	last := e.Buf.LineCount() - 1
	if e.TopLine > last {
		e.TopLine, e.TopSub = last, 0
	}
	if e.TopLine < 0 {
		e.TopLine = 0
	}
	if n := len(e.rowStarts(e.TopLine)); e.TopSub >= n {
		e.TopSub = n - 1
	}
	if e.TopSub < 0 {
		e.TopSub = 0
	}
}

func (e *Editor) nextRow(p rowPos) (rowPos, bool) {
	if p.sub+1 < len(e.rowStarts(p.line)) {
		return rowPos{p.line, p.sub + 1}, true
	}
	if p.line+1 < e.Buf.LineCount() {
		return rowPos{p.line + 1, 0}, true
	}
	return p, false
}

func (e *Editor) prevRow(p rowPos) (rowPos, bool) {
	if p.sub > 0 {
		return rowPos{p.line, p.sub - 1}, true
	}
	if p.line > 0 {
		return rowPos{p.line - 1, len(e.rowStarts(p.line-1)) - 1}, true
	}
	return p, false
}

// EnsureVisible adjusts the scroll position so the cursor is inside a
// rows x cols text area. It does nothing for an empty area.
func (e *Editor) EnsureVisible(rows, cols int) {
	if rows <= 0 || cols <= 0 {
		return
	}
	e.clampTop()
	starts := e.rowStarts(e.Cursor.Line)
	cur := rowPos{e.Cursor.Line, rowOf(starts, e.Cursor.Col)}
	top := rowPos{e.TopLine, e.TopSub}

	visible := false
	for p, i, ok := top, 0, true; ok && i < rows; p, ok = e.nextRow(p) {
		if p == cur {
			visible = true
			break
		}
		i++
	}
	if !visible {
		if cur.less(top) {
			top = cur
		} else {
			top = cur
			for i := 1; i < rows; i++ {
				prev, ok := e.prevRow(top)
				if !ok {
					break
				}
				top = prev
			}
		}
		e.TopLine, e.TopSub = top.line, top.sub
	}

	if e.WrapWidth > 0 {
		e.LeftCol = 0
		return
	}
	x := buffer.ColToDisplay(e.Buf.Line(e.Cursor.Line), e.Cursor.Col, e.TabWidth)
	if x < e.LeftCol {
		e.LeftCol = x
	} else if x >= e.LeftCol+cols {
		e.LeftCol = x - cols + 1
	}
}

// ScrollBy scrolls the view by visualRows (negative is up) without moving the
// cursor. It stops at the first visual row and at the last buffer line.
func (e *Editor) ScrollBy(visualRows int) {
	e.clampTop()
	p := rowPos{e.TopLine, e.TopSub}
	lastLine := e.Buf.LineCount() - 1
	for ; visualRows > 0 && p.line < lastLine; visualRows-- {
		next, ok := e.nextRow(p)
		if !ok {
			break
		}
		p = next
	}
	for ; visualRows < 0; visualRows++ {
		prev, ok := e.prevRow(p)
		if !ok {
			break
		}
		p = prev
	}
	e.TopLine, e.TopSub = p.line, p.sub
}
