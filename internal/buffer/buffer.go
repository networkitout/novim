// Package buffer implements the editor's text buffer: a slice of lines
// addressed by Pos, where Col is a byte offset on a grapheme-cluster boundary.
package buffer

import "strings"

// Pos is a position in a Buffer. Col is a byte offset into the line.
type Pos struct{ Line, Col int }

// Less reports whether p comes before q.
func (p Pos) Less(q Pos) bool {
	if p.Line != q.Line {
		return p.Line < q.Line
	}
	return p.Col < q.Col
}

// Buffer holds text as a list of lines without their trailing newlines.
// It always contains at least one line.
type Buffer struct {
	lines []string
}

// New returns a buffer with exactly one empty line.
func New() *Buffer { return &Buffer{lines: []string{""}} }

// FromString splits s on "\n"; "" yields one empty line.
func FromString(s string) *Buffer {
	return &Buffer{lines: strings.Split(s, "\n")}
}

// String returns the lines joined with "\n".
func (b *Buffer) String() string { return strings.Join(b.lines, "\n") }

// LineCount returns the number of lines (at least 1).
func (b *Buffer) LineCount() int { return len(b.lines) }

// Line returns line i, or "" if i is out of range.
func (b *Buffer) Line(i int) string {
	if i < 0 || i >= len(b.lines) {
		return ""
	}
	return b.lines[i]
}

// End returns the position after the last character.
func (b *Buffer) End() Pos {
	last := len(b.lines) - 1
	return Pos{last, len(b.lines[last])}
}

// Clamp moves p into range and onto a grapheme boundary (rounding down).
func (b *Buffer) Clamp(p Pos) Pos {
	if p.Line >= len(b.lines) {
		return b.End()
	}
	if p.Line < 0 {
		p.Line = 0
	}
	line := b.lines[p.Line]
	if p.Col <= 0 {
		return Pos{p.Line, 0}
	}
	if p.Col >= len(line) {
		return Pos{p.Line, len(line)}
	}
	return Pos{p.Line, floorBoundary(line, p.Col)}
}

// Insert inserts text at p (clamped) and returns the position after it.
func (b *Buffer) Insert(p Pos, text string) Pos {
	p = b.Clamp(p)
	line := b.lines[p.Line]
	head, tail := line[:p.Col], line[p.Col:]
	parts := strings.Split(text, "\n")
	if len(parts) == 1 {
		b.lines[p.Line] = head + text + tail
		return Pos{p.Line, p.Col + len(text)}
	}
	last := parts[len(parts)-1]
	newLines := make([]string, 0, len(b.lines)+len(parts)-1)
	newLines = append(newLines, b.lines[:p.Line]...)
	newLines = append(newLines, head+parts[0])
	newLines = append(newLines, parts[1:len(parts)-1]...)
	newLines = append(newLines, last+tail)
	newLines = append(newLines, b.lines[p.Line+1:]...)
	b.lines = newLines
	return Pos{p.Line + len(parts) - 1, len(last)}
}

// Delete removes the text between from and to (in either order, clamped)
// and returns it.
func (b *Buffer) Delete(from, to Pos) string {
	from, to = b.ordered(from, to)
	removed := b.text(from, to)
	head := b.lines[from.Line][:from.Col]
	tail := b.lines[to.Line][to.Col:]
	b.lines[from.Line] = head + tail
	b.lines = append(b.lines[:from.Line+1], b.lines[to.Line+1:]...)
	return removed
}

// Text returns the text between from and to (in either order, clamped)
// without modifying the buffer.
func (b *Buffer) Text(from, to Pos) string {
	from, to = b.ordered(from, to)
	return b.text(from, to)
}

func (b *Buffer) ordered(from, to Pos) (Pos, Pos) {
	from, to = b.Clamp(from), b.Clamp(to)
	if to.Less(from) {
		from, to = to, from
	}
	return from, to
}

// text expects clamped, ordered positions.
func (b *Buffer) text(from, to Pos) string {
	if from.Line == to.Line {
		return b.lines[from.Line][from.Col:to.Col]
	}
	var sb strings.Builder
	sb.WriteString(b.lines[from.Line][from.Col:])
	for i := from.Line + 1; i < to.Line; i++ {
		sb.WriteByte('\n')
		sb.WriteString(b.lines[i])
	}
	sb.WriteByte('\n')
	sb.WriteString(b.lines[to.Line][:to.Col])
	return sb.String()
}
