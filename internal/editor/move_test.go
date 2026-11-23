package editor

import (
	"strings"
	"testing"

	"github.com/networkitout/novim/internal/buffer"
)

func pos(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }

func TestShiftExtendThenCollapse(t *testing.T) {
	e := New("hello world")
	e.Move(Right, true)
	e.Move(Right, true)
	if f, to, ok := e.Selection(); !ok || f.Col != 0 || to.Col != 2 {
		t.Fatalf("selection = %v %v %v", f, to, ok)
	}
	e.Move(Left, false)
	if e.HasSel || e.Cursor.Col != 0 {
		t.Fatalf("after collapse: HasSel=%v cursor=%v", e.HasSel, e.Cursor)
	}
}

func TestCollapseRightGoesToEnd(t *testing.T) {
	e := New("hello world")
	e.Move(Right, true)
	e.Move(Right, true)
	e.Move(Right, false)
	if e.HasSel || e.Cursor != pos(0, 2) {
		t.Fatalf("HasSel=%v cursor=%v", e.HasSel, e.Cursor)
	}
}

func TestLeftRightAcrossLines(t *testing.T) {
	e := New("ab\ncd")
	e.SetCursor(pos(1, 0), false)
	e.Move(Left, false)
	if e.Cursor != pos(0, 2) {
		t.Fatalf("left: %v", e.Cursor)
	}
	e.Move(Right, false)
	if e.Cursor != pos(1, 0) {
		t.Fatalf("right: %v", e.Cursor)
	}
	e.Move(FileEnd, false)
	e.Move(Right, false)
	if e.Cursor != pos(1, 2) {
		t.Fatalf("right at end: %v", e.Cursor)
	}
	e.Move(FileStart, false)
	e.Move(Left, false)
	if e.Cursor != pos(0, 0) {
		t.Fatalf("left at start: %v", e.Cursor)
	}
}

func TestWordMotion(t *testing.T) {
	e := New("foo.bar  baz\nqux")
	for i, want := range []buffer.Pos{pos(0, 3), pos(0, 7), pos(0, 12), pos(1, 3), pos(1, 3)} {
		e.Move(WordRight, false)
		if e.Cursor != want {
			t.Fatalf("WordRight step %d = %v, want %v", i, e.Cursor, want)
		}
	}
	e.SetCursor(pos(1, 3), false)
	for i, want := range []buffer.Pos{pos(1, 0), pos(0, 9), pos(0, 4), pos(0, 0), pos(0, 0)} {
		e.Move(WordLeft, false)
		if e.Cursor != want {
			t.Fatalf("WordLeft step %d = %v, want %v", i, e.Cursor, want)
		}
	}
}

func TestWordMotionUnicodeAndUnderscore(t *testing.T) {
	e := New("héllo_w1 日本")
	e.Move(WordRight, false)
	if e.Cursor.Col != len("héllo_w1") {
		t.Fatalf("got %v", e.Cursor)
	}
}

func TestVerticalKeepsColumn(t *testing.T) {
	e := New("abcdef\nab\nabcdef")
	e.SetCursor(pos(0, 5), false)
	e.Move(Down, false)
	if e.Cursor != pos(1, 2) {
		t.Fatalf("first down: %v", e.Cursor)
	}
	e.Move(Down, false)
	if e.Cursor != pos(2, 5) {
		t.Fatalf("second down: %v", e.Cursor)
	}
	e.Move(Up, false)
	e.Move(Left, false) // resets the remembered column
	e.Move(Down, false)
	if e.Cursor != pos(2, 1) {
		t.Fatalf("after reset: %v", e.Cursor)
	}
}

func TestVerticalEdges(t *testing.T) {
	e := New("abc\ndef")
	e.SetCursor(pos(0, 2), false)
	e.Move(Up, false)
	if e.Cursor != pos(0, 0) {
		t.Fatalf("up on first row: %v", e.Cursor)
	}
	e.SetCursor(pos(1, 1), false)
	e.Move(Down, false)
	if e.Cursor != pos(1, 3) {
		t.Fatalf("down on last row: %v", e.Cursor)
	}
}

func TestVerticalWideChars(t *testing.T) {
	e := New("日本語\nabcdef")
	e.SetCursor(pos(1, 3), false)
	e.Move(Up, false)
	if e.Cursor != pos(0, 3) {
		t.Fatalf("got %v", e.Cursor)
	}
}

func TestWrappedUpDown(t *testing.T) {
	e := New("aaaa bbbb cccc")
	e.WrapWidth = 5
	e.SetCursor(pos(0, 1), false)
	e.Move(Down, false)
	if e.Cursor != pos(0, 6) {
		t.Fatalf("down: %v", e.Cursor)
	}
	e.Move(Down, false)
	if e.Cursor != pos(0, 11) {
		t.Fatalf("down 2: %v", e.Cursor)
	}
	e.Move(Up, false)
	e.Move(Up, false)
	if e.Cursor != pos(0, 1) {
		t.Fatalf("up: %v", e.Cursor)
	}
}

func TestWrappedLineStartEnd(t *testing.T) {
	e := New("aaaa bbbb cccc")
	e.WrapWidth = 5
	e.SetCursor(pos(0, 7), false)
	e.Move(LineStart, false)
	if e.Cursor != pos(0, 5) {
		t.Fatalf("start: %v", e.Cursor)
	}
	e.Move(LineEnd, false)
	if e.Cursor != pos(0, 9) {
		t.Fatalf("end of middle row: %v", e.Cursor)
	}
	e.Move(Down, false)
	e.Move(LineEnd, false)
	if e.Cursor != pos(0, 14) {
		t.Fatalf("end of last row: %v", e.Cursor)
	}
}

func TestPageMotion(t *testing.T) {
	e := New(strings.Repeat("x\n", 29) + "x")
	e.PageRows = 10
	e.Move(PageDown, false)
	if e.Cursor.Line != 9 {
		t.Fatalf("page down: %v", e.Cursor)
	}
	e.Move(PageUp, false)
	if e.Cursor.Line != 0 {
		t.Fatalf("page up: %v", e.Cursor)
	}
	e.PageRows = 0
	e.Move(PageDown, false)
	if e.Cursor.Line != 1 {
		t.Fatalf("min step: %v", e.Cursor)
	}
}

func TestLineStartToggle(t *testing.T) {
	e := New("    x")
	e.SetCursor(pos(0, 5), false)
	for i, want := range []int{4, 0, 4} {
		e.Move(LineStart, false)
		if e.Cursor.Col != want {
			t.Fatalf("step %d: col %d, want %d", i, e.Cursor.Col, want)
		}
	}
	e.Move(LineEnd, false)
	if e.Cursor.Col != 5 {
		t.Fatalf("line end: %v", e.Cursor)
	}
}

func TestFileStartEnd(t *testing.T) {
	e := New("ab\ncd")
	e.Move(FileEnd, true)
	if f, to, ok := e.Selection(); !ok || f != pos(0, 0) || to != pos(1, 2) {
		t.Fatalf("selection %v %v %v", f, to, ok)
	}
	if got := e.SelectedText(); got != "ab\ncd" {
		t.Fatalf("text %q", got)
	}
	e.Move(FileStart, false)
	if e.HasSel || e.Cursor != pos(0, 0) {
		t.Fatalf("file start: %v", e.Cursor)
	}
}

func TestSelectWordAndLine(t *testing.T) {
	e := New("foo bar")
	e.SelectWordAt(pos(0, 5))
	if f, to, ok := e.Selection(); !ok || f.Col != 4 || to.Col != 7 {
		t.Fatalf("word: %v %v %v", f, to, ok)
	}
	e.SelectWordAt(pos(0, 3))
	if f, to, ok := e.Selection(); !ok || f.Col != 3 || to.Col != 4 {
		t.Fatalf("space: %v %v %v", f, to, ok)
	}
	e = New("a.b")
	e.SelectWordAt(pos(0, 1))
	if got := e.SelectedText(); got != "." {
		t.Fatalf("punct: %q", got)
	}
	e = New("a\nb")
	e.SelectLineAt(0)
	if f, to, ok := e.Selection(); !ok || f != pos(0, 0) || to != pos(1, 0) {
		t.Fatalf("line 0: %v %v %v", f, to, ok)
	}
	e.SelectLineAt(1)
	if f, to, ok := e.Selection(); !ok || f != pos(1, 0) || to != pos(1, 1) {
		t.Fatalf("last line: %v %v %v", f, to, ok)
	}
}

func TestSelectAllEmpty(t *testing.T) {
	e := New("")
	e.SelectAll()
	if _, _, ok := e.Selection(); ok {
		t.Fatal("empty buffer selection should be !ok")
	}
	e = New("a\nb")
	e.SelectAll()
	if got := e.SelectedText(); got != "a\nb" {
		t.Fatalf("got %q", got)
	}
	e.ClearSelection()
	if e.HasSel {
		t.Fatal("not cleared")
	}
}

func TestMotionSealsHistory(t *testing.T) {
	e := New("ab")
	e.Hist.Apply(editOf(pos(0, 0), "", "x"))
	e.Move(Right, false)
	e.Hist.Apply(editOf(pos(0, 1), "", "y"))
	if _, ok := e.Hist.Undo(); !ok || e.Buf.String() != "xab" {
		t.Fatalf("motion did not seal: %q", e.Buf.String())
	}
}

func TestEnsureVisible(t *testing.T) {
	e := New(strings.Repeat("x\n", 20))
	e.SetCursor(pos(10, 0), false)
	e.EnsureVisible(3, 20)
	if e.TopLine != 8 {
		t.Fatalf("TopLine = %d", e.TopLine)
	}
	e.SetCursor(pos(2, 0), false)
	e.EnsureVisible(3, 20)
	if e.TopLine != 2 {
		t.Fatalf("TopLine up = %d", e.TopLine)
	}

	e = New(strings.Repeat("y", 60))
	e.SetCursor(pos(0, 50), false)
	e.EnsureVisible(3, 20)
	if e.LeftCol < 31 {
		t.Fatalf("LeftCol = %d", e.LeftCol)
	}
	e.SetCursor(pos(0, 0), false)
	e.EnsureVisible(3, 20)
	if e.LeftCol != 0 {
		t.Fatalf("LeftCol back = %d", e.LeftCol)
	}
	e.EnsureVisible(0, 0) // no-op
}

func TestEnsureVisibleWrapped(t *testing.T) {
	e := New("aaaa bbbb cccc dddd eeee")
	e.WrapWidth = 5
	e.SetCursor(pos(0, 20), false) // row 4
	e.EnsureVisible(2, 5)
	if e.TopLine != 0 || e.TopSub != 3 || e.LeftCol != 0 {
		t.Fatalf("top=%d/%d left=%d", e.TopLine, e.TopSub, e.LeftCol)
	}
}

func TestScrollBy(t *testing.T) {
	e := New(strings.Repeat("x\n", 9) + "x")
	e.SetCursor(pos(5, 0), false)
	e.ScrollBy(3)
	if e.TopLine != 3 || e.Cursor != pos(5, 0) {
		t.Fatalf("top=%d cursor=%v", e.TopLine, e.Cursor)
	}
	e.ScrollBy(100)
	if e.TopLine != 9 {
		t.Fatalf("clamp bottom: %d", e.TopLine)
	}
	e.ScrollBy(-100)
	if e.TopLine != 0 || e.TopSub != 0 {
		t.Fatalf("clamp top: %d/%d", e.TopLine, e.TopSub)
	}

	w := New("aaaa bbbb cccc\nz")
	w.WrapWidth = 5
	w.ScrollBy(2)
	if w.TopLine != 0 || w.TopSub != 2 {
		t.Fatalf("wrapped: %d/%d", w.TopLine, w.TopSub)
	}
	w.ScrollBy(1)
	if w.TopLine != 1 || w.TopSub != 0 {
		t.Fatalf("wrapped next line: %d/%d", w.TopLine, w.TopSub)
	}
}

func TestEmptySelectionDoesNotCollapseToOrigin(t *testing.T) {
	e := New("abcdefgh")
	e.SetCursor(pos(0, 3), false)
	e.Move(Right, true)
	e.Move(Left, true) // anchor == cursor, HasSel still true
	e.Move(Left, false)
	if e.HasSel || e.Cursor != pos(0, 2) {
		t.Fatalf("left: HasSel=%v cursor=%v", e.HasSel, e.Cursor)
	}

	e.SetCursor(pos(0, 3), false)
	e.Move(Right, true)
	e.Move(Left, true)
	e.Move(Right, false)
	if e.HasSel || e.Cursor != pos(0, 4) {
		t.Fatalf("right: HasSel=%v cursor=%v", e.HasSel, e.Cursor)
	}

	e = New("")
	e.SelectAll()
	e.Move(Left, false)
	if e.Cursor != pos(0, 0) || e.HasSel {
		t.Fatalf("empty buffer: %v", e.Cursor)
	}
}

func TestScrollByWithinLastLine(t *testing.T) {
	e := New(strings.Repeat("x", 200))
	e.WrapWidth = 10 // 20 visual rows
	e.ScrollBy(5)
	if e.TopLine != 0 || e.TopSub != 5 {
		t.Fatalf("ScrollBy(5): %d/%d", e.TopLine, e.TopSub)
	}
	e.ScrollBy(1000)
	if e.TopLine != 0 || e.TopSub != 19 {
		t.Fatalf("ScrollBy(1000): %d/%d, want the last row 0/19", e.TopLine, e.TopSub)
	}
	e.ScrollBy(-1000)
	if e.TopLine != 0 || e.TopSub != 0 {
		t.Fatalf("ScrollBy(-1000): %d/%d", e.TopLine, e.TopSub)
	}
}
