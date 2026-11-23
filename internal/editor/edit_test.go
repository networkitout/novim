package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/networkitout/novim/internal/buffer"
)

// at places the cursor without touching history.
func at(e *Editor, l, c int) *Editor {
	e.Cursor, e.HasSel = pos(l, c), false
	return e
}

// sel selects from a to b (cursor ends at b).
func sel(e *Editor, a, b buffer.Pos) *Editor {
	e.Anchor, e.Cursor, e.HasSel = a, b, true
	return e
}

func wantText(t *testing.T, e *Editor, want string) {
	t.Helper()
	if got := e.Buf.String(); got != want {
		t.Fatalf("buffer = %q, want %q", got, want)
	}
}

func wantCursor(t *testing.T, e *Editor, want buffer.Pos) {
	t.Helper()
	if e.Cursor != want {
		t.Fatalf("cursor = %v, want %v", e.Cursor, want)
	}
}

func TestTypeReplacesSelection(t *testing.T) {
	e := New("hello")
	sel(e, pos(0, 0), pos(0, 5))
	e.InsertText("X")
	wantText(t, e, "X")
	wantCursor(t, e, pos(0, 1))
	if e.HasSel {
		t.Fatal("selection should be gone")
	}
	e.Undo()
	wantText(t, e, "hello")
	if e.HasSel {
		t.Fatal("selection should stay gone after undo")
	}
}

func TestTypingGroupsByPause(t *testing.T) {
	now := time.Unix(0, 0)
	e := New("")
	e.Now = func() time.Time { return now }
	e.InsertText("a")
	e.InsertText("b")
	now = now.Add(2 * time.Second)
	e.InsertText("c")
	e.Undo()
	wantText(t, e, "ab")
	e.Undo()
	wantText(t, e, "")
}

func TestWordBreakSplitsUndo(t *testing.T) {
	now := time.Unix(0, 0)
	e := New("")
	e.Now = func() time.Time { return now }
	e.InsertText("a")
	e.InsertText("b")
	e.InsertText(" ")
	e.InsertText("c")
	e.InsertText("d")
	e.Undo()
	wantText(t, e, "ab")
}

func TestMoveSplitsUndo(t *testing.T) {
	now := time.Unix(0, 0)
	e := New("")
	e.Now = func() time.Time { return now }
	e.InsertText("a")
	e.Move(Right, false)
	e.InsertText("b")
	e.Undo()
	wantText(t, e, "a")
}

func TestOtherCommandSplitsTyping(t *testing.T) {
	now := time.Unix(0, 0)
	e := New("")
	e.Now = func() time.Time { return now }
	e.InsertText("a")
	e.Newline()
	e.InsertText("b")
	e.Undo()
	wantText(t, e, "a\n")
	e.Undo()
	wantText(t, e, "a")
}

func TestNewlineKeepsIndent(t *testing.T) {
	e := New("    foo")
	at(e, 0, 7)
	e.Newline()
	wantText(t, e, "    foo\n    ")
	wantCursor(t, e, pos(1, 4))
}

func TestNewlineInsideIndentDoesNotDuplicate(t *testing.T) {
	e := New("    foo")
	at(e, 0, 2)
	e.Newline()
	wantText(t, e, "  \n  "+"  foo")
	wantCursor(t, e, pos(1, 2))
}

func TestNewlineReplacesSelection(t *testing.T) {
	e := New("  ab cd")
	sel(e, pos(0, 4), pos(0, 5))
	e.Newline()
	wantText(t, e, "  ab\n  cd")
}

func TestBackspaceJoinsLines(t *testing.T) {
	e := New("a\nb")
	at(e, 1, 0)
	e.Backspace()
	wantText(t, e, "ab")
	wantCursor(t, e, pos(0, 1))
}

func TestBackspaceGrapheme(t *testing.T) {
	e := New("é")
	at(e, 0, 3)
	e.Backspace()
	wantText(t, e, "")
}

func TestBackspaceAtStartIsNoop(t *testing.T) {
	e := New("a")
	e.Backspace()
	wantText(t, e, "a")
	if e.Modified() {
		t.Fatal("no-op must not modify")
	}
}

func TestBackspaceDeletesSelection(t *testing.T) {
	e := New("hello")
	sel(e, pos(0, 4), pos(0, 1))
	e.Backspace()
	wantText(t, e, "ho")
	wantCursor(t, e, pos(0, 1))
	if e.HasSel {
		t.Fatal("selection should be gone")
	}
}

func TestBackspaceIndentStop(t *testing.T) {
	cases := []struct {
		text string
		col  int
		want string
	}{
		{"      x", 6, "    x"},
		{"    x", 4, "x"},
		{"        x", 8, "    x"},
		{"     x", 5, "    x"},
		{"      x", 7, "      "}, // not in leading space: deletes the x
	}
	for _, c := range cases {
		e := New(c.text)
		at(e, 0, c.col)
		e.Backspace()
		wantText(t, e, c.want)
	}
}

func TestBackspaceAfterTextDeletesOne(t *testing.T) {
	e := New("ab    ")
	at(e, 0, 6)
	e.Backspace()
	wantText(t, e, "ab   ")
}

func TestBackspaceTabsMode(t *testing.T) {
	e := New("        x")
	e.UseSpaces = false
	at(e, 0, 8)
	e.Backspace()
	wantText(t, e, "       x")
}

func TestDeleteForward(t *testing.T) {
	e := New("ab\ncd")
	at(e, 0, 1)
	e.Delete()
	wantText(t, e, "a\ncd")
	e.Delete()
	wantText(t, e, "acd")
	wantCursor(t, e, pos(0, 1))
	at(e, 0, 3)
	e.Delete()
	wantText(t, e, "acd")
}

func TestDeleteGraphemeAndSelection(t *testing.T) {
	e := New("éx")
	e.Delete()
	wantText(t, e, "x")
	e = New("hello")
	sel(e, pos(0, 1), pos(0, 3))
	e.Delete()
	wantText(t, e, "hlo")
}

func TestDeleteWordBack(t *testing.T) {
	e := New("foo bar")
	at(e, 0, 7)
	e.DeleteWordBack()
	wantText(t, e, "foo ")
	wantCursor(t, e, pos(0, 4))
}

func TestDeleteWordBackLineStartJoins(t *testing.T) {
	e := New("foo\nbar")
	at(e, 1, 0)
	e.DeleteWordBack()
	wantText(t, e, "foobar")
	wantCursor(t, e, pos(0, 3))
}

func TestDeleteWordBackStaysOnLine(t *testing.T) {
	e := New("foo\n   ")
	at(e, 1, 3)
	e.DeleteWordBack()
	wantText(t, e, "foo\n")
}

func TestDeleteWordBackSelection(t *testing.T) {
	e := New("foo bar")
	sel(e, pos(0, 1), pos(0, 2))
	e.DeleteWordBack()
	wantText(t, e, "fo bar")
}

func TestIndentOutdentSelection(t *testing.T) {
	e := New("a\nb\nc")
	sel(e, pos(0, 0), pos(2, 0))
	e.Indent()
	wantText(t, e, "    a\n    b\nc")
	e.Outdent()
	wantText(t, e, "a\nb\nc")
	e.Undo()
	wantText(t, e, "    a\n    b\nc")
	e.Undo()
	wantText(t, e, "a\nb\nc")
}

func TestIndentSelectionTouchesEndLineWhenPastColumnZero(t *testing.T) {
	e := New("a\nb\nc")
	sel(e, pos(0, 0), pos(2, 1))
	e.Indent()
	wantText(t, e, "    a\n    b\n    c")
}

func TestIndentSkipsEmptyLines(t *testing.T) {
	e := New("a\n\nb")
	sel(e, pos(0, 0), pos(2, 1))
	e.Indent()
	wantText(t, e, "    a\n\n    b")
}

func TestIndentSelectionIsPreserved(t *testing.T) {
	e := New("ab\ncd\nef")
	sel(e, pos(0, 1), pos(2, 2))
	e.Indent()
	if !e.HasSel || e.Anchor != pos(0, 5) || e.Cursor != pos(2, 6) {
		t.Fatalf("anchor=%v cursor=%v hassel=%v", e.Anchor, e.Cursor, e.HasSel)
	}
	e = New("ab\ncd\nef")
	sel(e, pos(2, 0), pos(0, 0))
	e.Indent()
	if e.Anchor != pos(2, 0) || e.Cursor != pos(0, 0) {
		t.Fatalf("col-0 endpoints moved: %v %v", e.Anchor, e.Cursor)
	}
	e.Outdent()
	if !e.HasSel || e.Anchor != pos(2, 0) || e.Cursor != pos(0, 0) {
		t.Fatalf("after outdent: %v %v", e.Anchor, e.Cursor)
	}
}

func TestOutdentShiftsAndClampsEndpoints(t *testing.T) {
	e := New("    ab\n  cd")
	sel(e, pos(0, 5), pos(1, 1))
	e.Outdent()
	wantText(t, e, "ab\ncd")
	if e.Anchor != pos(0, 1) || e.Cursor != pos(1, 0) {
		t.Fatalf("anchor=%v cursor=%v", e.Anchor, e.Cursor)
	}
}

func TestIndentNoSelectionAlignsToStop(t *testing.T) {
	e := New("ab")
	at(e, 0, 2)
	e.Indent()
	wantText(t, e, "ab  ")
	wantCursor(t, e, pos(0, 4))
	e.Indent()
	wantText(t, e, "ab      ")
	e = New("")
	e.Indent()
	wantText(t, e, "    ")
}

func TestIndentNoSelectionTabs(t *testing.T) {
	e := New("ab")
	e.UseSpaces = false
	at(e, 0, 1)
	e.Indent()
	wantText(t, e, "a\tb")
}

func TestOutdentNoSelection(t *testing.T) {
	e := New("      x")
	at(e, 0, 7)
	e.Outdent()
	wantText(t, e, "  x")
	wantCursor(t, e, pos(0, 3))
	e.Outdent()
	wantText(t, e, "x")
	wantCursor(t, e, pos(0, 1))
	e.Outdent()
	wantText(t, e, "x")
	e = New("\tx")
	at(e, 0, 2)
	e.Outdent()
	wantText(t, e, "x")
}

func TestCutCopyNoSelection(t *testing.T) {
	e := New("a\nb")
	if got := e.Copy(); got != "a\n" {
		t.Fatalf("Copy = %q", got)
	}
	wantText(t, e, "a\nb")
	if got := e.Cut(); got != "a\n" {
		t.Fatalf("Cut = %q", got)
	}
	wantText(t, e, "b")
	wantCursor(t, e, pos(0, 0))
}

func TestCutMiddleLine(t *testing.T) {
	e := New("a\nb\nc")
	at(e, 1, 1)
	if got := e.Cut(); got != "b\n" {
		t.Fatalf("Cut = %q", got)
	}
	wantText(t, e, "a\nc")
	wantCursor(t, e, pos(1, 0))
}

func TestCutLastLineRemovesPrecedingBreak(t *testing.T) {
	e := New("a\nb")
	at(e, 1, 1)
	if got := e.Cut(); got != "b\n" {
		t.Fatalf("Cut = %q", got)
	}
	wantText(t, e, "a")
	wantCursor(t, e, pos(0, 0))
}

func TestCutSingleLineEmpties(t *testing.T) {
	e := New("abc")
	at(e, 0, 2)
	if got := e.Cut(); got != "abc\n" {
		t.Fatalf("Cut = %q", got)
	}
	wantText(t, e, "")
	wantCursor(t, e, pos(0, 0))
}

func TestCutCopySelection(t *testing.T) {
	e := New("hello")
	sel(e, pos(0, 1), pos(0, 3))
	if got := e.Copy(); got != "el" {
		t.Fatalf("Copy = %q", got)
	}
	if got := e.Cut(); got != "el" {
		t.Fatalf("Cut = %q", got)
	}
	wantText(t, e, "hlo")
	wantCursor(t, e, pos(0, 1))
	if e.HasSel {
		t.Fatal("selection should be gone")
	}
}

func TestPasteIsOneStepNoIndent(t *testing.T) {
	e := New("    ")
	at(e, 0, 4)
	e.Paste("x\ny")
	wantText(t, e, "    x\ny")
	wantCursor(t, e, pos(1, 1))
	e.Undo()
	wantText(t, e, "    ")
}

func TestPasteSeparateFromTyping(t *testing.T) {
	e := New("")
	e.InsertText("a")
	e.Paste("b")
	e.InsertText("c")
	e.Undo()
	wantText(t, e, "ab")
	e.Undo()
	wantText(t, e, "a")
}

func TestPasteReplacesSelection(t *testing.T) {
	e := New("hello")
	sel(e, pos(0, 0), pos(0, 5))
	e.Paste("yo")
	wantText(t, e, "yo")
}

func TestSanitize(t *testing.T) {
	if got := Sanitize("a\r\nb\rc\x1b[31m\x00\td\x7f"); got != "a\nb\nc[31m\td" {
		t.Fatalf("got %q", got)
	}
}

func TestPasteSanitizes(t *testing.T) {
	e := New("")
	e.Paste("x\r\ny\x1b")
	wantText(t, e, "x\ny")
}

func TestInsertTextSanitizes(t *testing.T) {
	e := New("")
	e.InsertText("a\x00b")
	wantText(t, e, "ab")
}

func TestEmptyInsertIsNoop(t *testing.T) {
	e := New("abc")
	e.InsertText("")
	e.InsertText("\x1b")
	e.Paste("")
	e.Paste("\x00")
	wantText(t, e, "abc")
	if e.Modified() || e.Undo() {
		t.Fatal("empty insert must not create an undo step")
	}
}

func TestEmptyInsertDeletesSelection(t *testing.T) {
	e := New("hello")
	sel(e, pos(0, 0), pos(0, 2))
	e.InsertText("")
	wantText(t, e, "llo")
	sel(e, pos(0, 0), pos(0, 1))
	e.Paste("\x1b")
	wantText(t, e, "lo")
	if e.HasSel {
		t.Fatal("selection should be gone")
	}
}

func TestCursorLandsOnGraphemeBoundary(t *testing.T) {
	e := New("́")
	e.InsertText("e")
	wantText(t, e, "é")
	wantCursor(t, e, pos(0, 3))
}

func TestReplaceAllOneStep(t *testing.T) {
	e := New("a a a")
	ranges := [][2]buffer.Pos{
		{pos(0, 0), pos(0, 1)},
		{pos(0, 2), pos(0, 3)},
		{pos(0, 4), pos(0, 5)},
	}
	if n := e.ReplaceAll(ranges, "xyz"); n != 3 {
		t.Fatalf("count = %d", n)
	}
	wantText(t, e, "xyz xyz xyz")
	e.Undo()
	wantText(t, e, "a a a")
	if e.Undo() {
		t.Fatal("expected a single undo step")
	}
}

func TestReplaceAllKeepsCursorClearsSelection(t *testing.T) {
	e := New("a a a")
	sel(e, pos(0, 0), pos(0, 4))
	e.ReplaceAll([][2]buffer.Pos{{pos(0, 0), pos(0, 1)}, {pos(0, 2), pos(0, 3)}}, "")
	wantText(t, e, "  a")
	if e.HasSel {
		t.Fatal("selection should be cleared")
	}
	wantCursor(t, e, pos(0, 3))
}

func TestReplaceAllEmpty(t *testing.T) {
	e := New("abc")
	if n := e.ReplaceAll(nil, "x"); n != 0 || e.Modified() {
		t.Fatalf("n=%d modified=%v", n, e.Modified())
	}
}

func TestReplaceCursorAtEnd(t *testing.T) {
	e := New("hello world")
	sel(e, pos(0, 0), pos(0, 2))
	e.Replace(pos(0, 6), pos(0, 11), "there\nfriend")
	wantText(t, e, "hello there\nfriend")
	wantCursor(t, e, pos(1, 6))
	if e.HasSel {
		t.Fatal("selection should be cleared")
	}
	e.Undo()
	wantText(t, e, "hello world")
}

func TestUndoRedoCursorAndSelection(t *testing.T) {
	e := New("hello")
	at(e, 0, 5)
	e.Backspace()
	sel(e, pos(0, 0), pos(0, 2))
	if !e.Undo() {
		t.Fatal("undo failed")
	}
	wantText(t, e, "hello")
	wantCursor(t, e, pos(0, 5))
	if e.HasSel {
		t.Fatal("undo should clear selection")
	}
	sel(e, pos(0, 0), pos(0, 2))
	if !e.Redo() {
		t.Fatal("redo failed")
	}
	wantText(t, e, "hell")
	wantCursor(t, e, pos(0, 4))
	if e.HasSel {
		t.Fatal("redo should clear selection")
	}
	if e.Redo() {
		t.Fatal("nothing left to redo")
	}
}

func TestReadOnlyBlocksEdits(t *testing.T) {
	e := New("abc\ndef")
	e.ReadOnly = true
	sel(e, pos(0, 0), pos(0, 2))
	e.InsertText("x")
	e.Paste("x")
	e.Newline()
	e.Backspace()
	e.Delete()
	e.DeleteWordBack()
	e.Indent()
	e.Outdent()
	e.Replace(pos(0, 0), pos(0, 1), "z")
	if n := e.ReplaceAll([][2]buffer.Pos{{pos(0, 0), pos(0, 1)}}, "z"); n != 0 {
		t.Fatalf("ReplaceAll = %d", n)
	}
	if got := e.Cut(); got != "" {
		t.Fatalf("Cut = %q", got)
	}
	if e.Undo() || e.Redo() {
		t.Fatal("undo/redo must be blocked")
	}
	wantText(t, e, "abc\ndef")
	if got := e.Copy(); got != "ab" {
		t.Fatalf("Copy = %q", got)
	}
}

func TestTextAppliesLineEndings(t *testing.T) {
	e := New("a\nb")
	e.CRLF, e.FinalNewline = true, true
	if got := e.Text(); got != "a\r\nb\r\n" {
		t.Fatalf("got %q", got)
	}
	e.FinalNewline = false
	if got := e.Text(); got != "a\r\nb" {
		t.Fatalf("got %q", got)
	}
}

func TestTextKeepsTrailingBlankLine(t *testing.T) {
	e := New("a\n") // two lines, "a" and ""
	if got := e.Text(); got != "a\n\n" {
		t.Fatalf("got %q", got)
	}
	e.CRLF = true
	if got := e.Text(); got != "a\r\n\r\n" {
		t.Fatalf("CRLF: got %q", got)
	}
	e.FinalNewline = false
	if got := e.Text(); got != "a\r\n" {
		t.Fatalf("no final newline: got %q", got)
	}
}

func TestTextLoneLineEnding(t *testing.T) {
	e := New("")
	e.LoneLineEnding = true
	if got := e.Text(); got != "\n" {
		t.Fatalf("got %q", got)
	}
	e.CRLF = true
	if got := e.Text(); got != "\r\n" {
		t.Fatalf("CRLF: got %q", got)
	}
	e.InsertText("x")
	if got := e.Text(); got != "x\r\n" {
		t.Fatalf("after typing: got %q", got)
	}
}

func TestTextEmptyBuffer(t *testing.T) {
	e := New("")
	e.FinalNewline, e.CRLF = true, true
	if got := e.Text(); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestModifiedAfterSave(t *testing.T) {
	e := New("a")
	if e.Modified() {
		t.Fatal("fresh editor modified")
	}
	e.InsertText("b")
	if !e.Modified() {
		t.Fatal("expected modified")
	}
	e.MarkSaved()
	if e.Modified() {
		t.Fatal("modified right after save")
	}
	e.Undo()
	if !e.Modified() {
		t.Fatal("undo past save point should modify")
	}
}

func TestEditsResetDesiredColumn(t *testing.T) {
	mutators := map[string]func(e *Editor){
		"InsertText":     func(e *Editor) { e.InsertText("x") },
		"Paste":          func(e *Editor) { e.Paste("x") },
		"Newline":        func(e *Editor) { e.Newline() },
		"Backspace":      func(e *Editor) { e.Backspace() },
		"Delete":         func(e *Editor) { e.Delete() },
		"DeleteWordBack": func(e *Editor) { e.DeleteWordBack() },
		"Indent":         func(e *Editor) { e.Indent() },
		"Outdent":        func(e *Editor) { e.Outdent() },
		"Cut":            func(e *Editor) { e.Cut() },
		"Undo":           func(e *Editor) { e.Undo() },
		"Redo":           func(e *Editor) { e.Undo(); e.desired = 5; e.Redo() },
		"Replace":        func(e *Editor) { e.Replace(pos(0, 0), pos(0, 1), "z") },
		"ReplaceAll": func(e *Editor) {
			e.ReplaceAll([][2]buffer.Pos{{pos(0, 0), pos(0, 1)}}, "z")
		},
	}
	for name, f := range mutators {
		e := New("    abc\n    def")
		at(e, 1, 7)
		e.InsertText("q") // gives Undo something to revert
		at(e, 1, 4)
		e.Move(Up, false) // sets desired
		e.Cursor = pos(0, 6)
		e.desired = 5
		f(e)
		if e.desired != -1 {
			t.Errorf("%s did not reset desired column (got %d)", name, e.desired)
		}
	}
}

func TestSanitizeKeepsUnicode(t *testing.T) {
	in := "héllo 世界\t\n"
	if got := Sanitize(in); got != in || !strings.Contains(got, "世界") {
		t.Fatalf("got %q", got)
	}
}
