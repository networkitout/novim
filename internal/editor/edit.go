package editor

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/history"
)

// typingPause is how long a gap between keystrokes closes the open undo step.
const typingPause = time.Second

// Sanitize normalises line endings to "\n" and drops control characters other
// than tab and newline, and DEL.
func Sanitize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if (r < 0x20 && r != '\t' && r != '\n') || r == 0x7f {
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// --- internals ---

// spanEnd returns the position reached by spanning text from start.
func spanEnd(start buffer.Pos, text string) buffer.Pos {
	n := strings.Count(text, "\n")
	if n == 0 {
		return buffer.Pos{Line: start.Line, Col: start.Col + len(text)}
	}
	return buffer.Pos{Line: start.Line + n, Col: len(text) - strings.LastIndexByte(text, '\n') - 1}
}

// boundaryPos returns p clamped into the buffer and, if clamping moved it,
// advanced to the next grapheme boundary (an insertion can leave p inside a
// cluster that its text just extended).
func (e *Editor) boundaryPos(p buffer.Pos) buffer.Pos {
	c := e.Buf.Clamp(p)
	if c != p {
		c.Col = buffer.NextCol(e.Buf.Line(c.Line), c.Col)
	}
	return c
}

// orderedPair returns a and b clamped and in document order.
func (e *Editor) orderedPair(a, b buffer.Pos) (buffer.Pos, buffer.Pos) {
	a, b = e.Buf.Clamp(a), e.Buf.Clamp(b)
	if b.Less(a) {
		a, b = b, a
	}
	return a, b
}

// apply records one edit in the history without touching the cursor.
func (e *Editor) apply(from, to buffer.Pos, text string, after buffer.Pos) {
	e.Hist.Apply(history.Edit{
		Pos:          from,
		Removed:      e.Buf.Text(from, to),
		Inserted:     text,
		CursorBefore: e.Cursor,
		CursorAfter:  after,
	})
	e.gen++
}

// replace swaps [from,to) for text as one edit, leaving the cursor after the
// text with no selection. It reports whether anything changed.
func (e *Editor) replace(from, to buffer.Pos, text string) bool {
	from, to = e.orderedPair(from, to)
	if from == to && text == "" {
		return false
	}
	end := spanEnd(from, text)
	e.apply(from, to, text, end)
	e.Cursor = e.boundaryPos(end)
	e.HasSel = false
	e.desired = -1
	return true
}

// replaceSelection replaces the selection (or inserts at the cursor) with text.
func (e *Editor) replaceSelection(text string) {
	from, to := e.Cursor, e.Cursor
	if f, t, ok := e.orderedSel(); ok {
		from, to = f, t
	}
	e.replace(from, to, text)
}

// deleteSelection removes the selection, reporting whether there was one.
func (e *Editor) deleteSelection() bool {
	from, to, ok := e.orderedSel()
	if !ok {
		return false
	}
	e.replace(from, to, "")
	return true
}

func (e *Editor) indentUnit() string {
	if e.UseSpaces {
		return strings.Repeat(" ", e.tabWidth())
	}
	return "\t"
}

func (e *Editor) tabWidth() int {
	if e.TabWidth < 1 {
		return 1
	}
	return e.TabWidth
}

// --- inserting ---

// InsertText types s at the cursor, replacing the selection. Consecutive
// calls share an undo step unless a pause, or whitespace after a non-space,
// separates them.
func (e *Editor) InsertText(s string) {
	if e.ReadOnly {
		return
	}
	s = Sanitize(s)
	if s == "" {
		if e.HasSel {
			e.Hist.Seal()
			e.deleteSelection()
			e.Hist.Seal()
		}
		return
	}
	now := e.Now()
	if e.HasSel || now.Sub(e.lastTyped) >= typingPause || e.startsWordBreak(s) {
		e.Hist.Seal()
	}
	e.lastTyped = now
	e.replaceSelection(s)
}

// startsWordBreak reports whether s is all whitespace typed right after a
// non-whitespace character.
func (e *Editor) startsWordBreak(s string) bool {
	if strings.TrimFunc(s, unicode.IsSpace) != "" || e.Cursor.Col == 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(e.Buf.Line(e.Cursor.Line)[:e.Cursor.Col])
	return !unicode.IsSpace(r)
}

// Paste inserts s as its own undo step, replacing the selection, without
// auto-indenting.
func (e *Editor) Paste(s string) {
	if e.ReadOnly {
		return
	}
	s = Sanitize(s)
	if s == "" && !e.HasSel {
		return
	}
	e.Hist.Seal()
	e.replaceSelection(s)
	e.Hist.Seal()
}

// Newline inserts a line break followed by the current line's leading
// whitespace (no more than lies left of the cursor), replacing the selection.
func (e *Editor) Newline() {
	if e.ReadOnly {
		return
	}
	start := e.Cursor
	if f, _, ok := e.orderedSel(); ok {
		start = f
	}
	start = e.Buf.Clamp(start)
	line := e.Buf.Line(start.Line)
	n := 0
	for n < start.Col && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	e.Hist.Seal()
	e.replaceSelection("\n" + line[:n])
	e.Hist.Seal()
}

// --- deleting ---

// Backspace deletes the selection, or the character before the cursor. In
// leading spaces it deletes back to the previous indent stop.
func (e *Editor) Backspace() {
	if e.ReadOnly {
		return
	}
	e.Hist.Seal()
	defer e.Hist.Seal()
	if e.deleteSelection() {
		return
	}
	c := e.Buf.Clamp(e.Cursor)
	line := e.Buf.Line(c.Line)
	switch {
	case c.Col == 0 && c.Line == 0:
		e.Cursor, e.desired = c, -1
		return
	case c.Col == 0:
		e.replace(buffer.Pos{Line: c.Line - 1, Col: len(e.Buf.Line(c.Line - 1))}, c, "")
	case e.UseSpaces && strings.Trim(line[:c.Col], " ") == "":
		tw := e.tabWidth()
		e.replace(buffer.Pos{Line: c.Line, Col: (c.Col - 1) / tw * tw}, c, "")
	default:
		e.replace(buffer.Pos{Line: c.Line, Col: buffer.PrevCol(line, c.Col)}, c, "")
	}
}

// Delete deletes the selection, or the character after the cursor.
func (e *Editor) Delete() {
	if e.ReadOnly {
		return
	}
	e.Hist.Seal()
	defer e.Hist.Seal()
	if e.deleteSelection() {
		return
	}
	c := e.Buf.Clamp(e.Cursor)
	line := e.Buf.Line(c.Line)
	switch {
	case c.Col < len(line):
		e.replace(c, buffer.Pos{Line: c.Line, Col: buffer.NextCol(line, c.Col)}, "")
	case c.Line < e.Buf.LineCount()-1:
		e.replace(c, buffer.Pos{Line: c.Line + 1}, "")
	default:
		e.Cursor, e.desired = c, -1
	}
}

// DeleteWordBack deletes the selection, or back to the start of the previous
// word on the line (or the line break when at column 0).
func (e *Editor) DeleteWordBack() {
	if e.ReadOnly {
		return
	}
	e.Hist.Seal()
	defer e.Hist.Seal()
	if e.deleteSelection() {
		return
	}
	c := e.Buf.Clamp(e.Cursor)
	if c.Col == 0 {
		if c.Line > 0 {
			e.replace(buffer.Pos{Line: c.Line - 1, Col: len(e.Buf.Line(c.Line - 1))}, c, "")
		}
		return
	}
	start := e.wordLeft(c)
	if start.Line != c.Line {
		start = buffer.Pos{Line: c.Line}
	}
	e.replace(start, c, "")
}

// --- indentation ---

// touchedLines returns the lines an Indent/Outdent acts on.
func (e *Editor) touchedLines() (first, last int) {
	from, to, ok := e.orderedSel()
	if !ok {
		return e.Cursor.Line, e.Cursor.Line
	}
	last = to.Line
	if to.Col == 0 && to.Line > from.Line {
		last--
	}
	return from.Line, last
}

// lineChange describes the prefix swap an indent or outdent makes to a line.
type lineChange struct {
	line      int
	remove    int
	insertion string
}

// shiftLines applies changes as one undo step and moves the selection ends
// (or the cursor) with them: a position at column 0 stays, others shift by
// the change to their line.
func (e *Editor) shiftLines(changes []lineChange) {
	if len(changes) == 0 {
		return
	}
	shift := map[int]int{}
	for _, c := range changes {
		shift[c.line] = len(c.insertion) - c.remove
	}
	move := func(p buffer.Pos) buffer.Pos {
		if p.Col > 0 {
			p.Col += shift[p.Line]
			if p.Col < 0 {
				p.Col = 0
			}
		}
		return p
	}
	hasSel := e.HasSel && e.Anchor != e.Cursor
	cursor, anchor := move(e.Cursor), move(e.Anchor)
	for _, c := range changes {
		from := buffer.Pos{Line: c.line}
		e.apply(from, buffer.Pos{Line: c.line, Col: c.remove}, c.insertion, cursor)
	}
	e.Cursor, e.Anchor, e.HasSel, e.desired = cursor, anchor, hasSel, -1
}

// Indent inserts one indent unit at the cursor (to the next tab stop when
// indenting with spaces), or prefixes every touched non-empty line when text
// is selected.
func (e *Editor) Indent() {
	if e.ReadOnly {
		return
	}
	e.Hist.Seal()
	defer e.Hist.Seal()
	if _, _, ok := e.orderedSel(); !ok {
		c := e.Buf.Clamp(e.Cursor)
		unit := "\t"
		if e.UseSpaces {
			tw := e.tabWidth()
			x := buffer.ColToDisplay(e.Buf.Line(c.Line), c.Col, tw)
			unit = strings.Repeat(" ", tw-x%tw)
		}
		e.Cursor = c
		e.replace(c, c, unit)
		return
	}
	first, last := e.touchedLines()
	unit := e.indentUnit()
	var changes []lineChange
	for l := first; l <= last; l++ {
		if e.Buf.Line(l) != "" {
			changes = append(changes, lineChange{line: l, insertion: unit})
		}
	}
	e.shiftLines(changes)
}

// Outdent removes up to one indent unit from every touched line (or the
// cursor line when nothing is selected).
func (e *Editor) Outdent() {
	if e.ReadOnly {
		return
	}
	e.Hist.Seal()
	defer e.Hist.Seal()
	first, last := e.touchedLines()
	tw := e.tabWidth()
	var changes []lineChange
	for l := first; l <= last; l++ {
		line := e.Buf.Line(l)
		n := 0
		if strings.HasPrefix(line, "\t") {
			n = 1
		} else {
			for n < len(line) && n < tw && line[n] == ' ' {
				n++
			}
		}
		if n > 0 {
			changes = append(changes, lineChange{line: l, remove: n})
		}
	}
	e.shiftLines(changes)
}

// --- clipboard text ---

// Copy returns the selected text, or the current line plus "\n" when there
// is no selection.
func (e *Editor) Copy() string {
	if from, to, ok := e.orderedSel(); ok {
		return e.Buf.Text(from, to)
	}
	return e.Buf.Line(e.Cursor.Line) + "\n"
}

// Cut returns what Copy would and removes it. With no selection the whole
// line goes, including one line break (the preceding one for the last line).
func (e *Editor) Cut() string {
	if e.ReadOnly {
		return ""
	}
	text := e.Copy()
	e.Hist.Seal()
	defer e.Hist.Seal()
	if e.deleteSelection() {
		return text
	}
	l := e.Buf.Clamp(e.Cursor).Line
	last := e.Buf.LineCount() - 1
	switch {
	case last == 0:
		e.replace(buffer.Pos{}, buffer.Pos{Col: len(e.Buf.Line(0))}, "")
	case l < last:
		e.replace(buffer.Pos{Line: l}, buffer.Pos{Line: l + 1}, "")
	default:
		e.replace(buffer.Pos{Line: l - 1, Col: len(e.Buf.Line(l - 1))}, e.Buf.End(), "")
		e.Cursor = buffer.Pos{Line: l - 1}
	}
	return text
}

// --- history ---

// Undo reverts the last step, reporting whether there was one.
func (e *Editor) Undo() bool {
	if e.ReadOnly {
		return false
	}
	p, ok := e.Hist.Undo()
	if ok {
		e.afterHistory(p)
	}
	return ok
}

// Redo reapplies the last undone step, reporting whether there was one.
func (e *Editor) Redo() bool {
	if e.ReadOnly {
		return false
	}
	p, ok := e.Hist.Redo()
	if ok {
		e.afterHistory(p)
	}
	return ok
}

func (e *Editor) afterHistory(p buffer.Pos) {
	e.gen++
	e.Cursor = e.boundaryPos(p)
	e.HasSel = false
	e.desired = -1
}

// Modified reports whether the buffer differs from the last save.
func (e *Editor) Modified() bool { return e.Hist.Modified() }

// MarkSaved records the current state as saved.
func (e *Editor) MarkSaved() { e.Hist.MarkSaved() }

// --- replace ---

// Replace swaps [from,to) for text as one undo step, leaving the cursor at
// the end of the text with no selection.
func (e *Editor) Replace(from, to buffer.Pos, text string) {
	if e.ReadOnly {
		return
	}
	e.Hist.Seal()
	e.replace(from, to, text)
	e.Hist.Seal()
}

// ReplaceAll replaces every range with text as one undo step and returns how
// many were replaced. Ranges are applied last to first; one that overlaps an
// already-applied later range is skipped. The selection is cleared and the
// cursor stays at its (clamped) old position.
func (e *Editor) ReplaceAll(ranges [][2]buffer.Pos, text string) int {
	if e.ReadOnly || len(ranges) == 0 {
		return 0
	}
	type span struct{ from, to buffer.Pos }
	spans := make([]span, len(ranges))
	for i, r := range ranges {
		spans[i].from, spans[i].to = e.orderedPair(r[0], r[1])
	}
	// Insertion sort, latest start first; the lists are short and mostly sorted.
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j-1].from.Less(spans[j].from); j-- {
			spans[j-1], spans[j] = spans[j], spans[j-1]
		}
	}
	e.Hist.Seal()
	cursor := e.Cursor
	n := 0
	var floor *buffer.Pos
	for _, s := range spans {
		if floor != nil && floor.Less(s.to) {
			continue
		}
		e.apply(s.from, s.to, text, spanEnd(s.from, text))
		from := s.from
		floor = &from
		n++
	}
	e.Hist.Seal()
	e.Cursor = e.Buf.Clamp(cursor)
	e.HasSel = false
	e.desired = -1
	return n
}

// --- saving ---

// Text returns the document as it should be written to disk: line endings
// and the final newline applied. An empty buffer is "", or one line ending
// when LoneLineEnding is set.
func (e *Editor) Text() string {
	s := e.Buf.String()
	switch {
	case s == "" && e.LoneLineEnding:
		s = "\n"
	case s == "":
		return ""
	case e.FinalNewline:
		s += "\n"
	}
	if e.CRLF {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}
