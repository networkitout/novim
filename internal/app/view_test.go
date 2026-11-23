package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
)

// textRow returns the text-area part of screen row y.
func textRow(a *App, s tcell.SimulationScreen, y int) string {
	l, _ := a.layout()
	r := []rune(screenLines(s)[y])
	if len(r) <= l.Text.X {
		return ""
	}
	return string(r[l.Text.X:])
}

func TestToggleWrap(t *testing.T) {
	long := strings.Repeat("word ", 20)
	a, s := textApp(t, 30, 8, long+"\nsecond")
	l, _ := a.layout()
	if a.Active().Ed.WrapWidth != l.Text.W {
		t.Fatalf("WrapWidth = %d, want the text width %d", a.Active().Ed.WrapWidth, l.Text.W)
	}
	if got := textRow(a, s, l.Text.Y+1); !strings.HasPrefix(got, "word") {
		t.Errorf("wrap on: second row = %q, want the long line's continuation", got)
	}
	if g := screenLines(s)[l.Text.Y+1][:l.Gutter.W]; strings.TrimSpace(g) != "" {
		t.Errorf("continuation row gutter = %q", g)
	}
	a.Exec("view.softwrap")
	a.Draw()
	if a.Active().Ed.WrapWidth != 0 {
		t.Errorf("wrap off: WrapWidth = %d", a.Active().Ed.WrapWidth)
	}
	if got := screenLines(s)[l.Text.Y+1]; !strings.Contains(got, "2 │ second") {
		t.Errorf("wrap off: second row = %q, want line 2", got)
	}
	a.Exec("view.softwrap")
	a.Draw()
	if got := textRow(a, s, l.Text.Y+1); !strings.HasPrefix(got, "word") {
		t.Errorf("wrap on again: second row = %q", got)
	}
}

func TestWrapOnResetsLeftCol(t *testing.T) {
	a, _ := textApp(t, 30, 8, strings.Repeat("x", 100))
	a.Exec("view.softwrap") // off
	a.Draw()
	a.Exec("move.lineend")
	a.Draw()
	ed := a.Active().Ed
	if ed.LeftCol == 0 {
		t.Fatal("wrap off: the view should have scrolled right")
	}
	a.Exec("view.softwrap") // on
	a.Draw()
	if ed.LeftCol != 0 {
		t.Errorf("wrap on: LeftCol = %d", ed.LeftCol)
	}
}

func TestWrapFollowsResize(t *testing.T) {
	text := strings.Repeat("word ", 30) + "end"
	a, s := textApp(t, 40, 8, text)
	a.Exec("move.fileend")
	a.Draw()
	for _, w := range []int{25, 60, 15} {
		s.SetSize(w, 8)
		a.HandleEvent(tcell.NewEventResize(w, 8))
		a.Draw()
		l, _ := a.layout()
		ed := a.Active().Ed
		if ed.WrapWidth != l.Text.W {
			t.Errorf("width %d: WrapWidth = %d, want %d", w, ed.WrapWidth, l.Text.W)
		}
		starts := buffer.WrapLine(text, l.Text.W, 4)
		wantX := l.Text.X + len(text) - starts[len(starts)-1]
		x, y, vis := s.GetCursor()
		if !vis || y < l.Text.Y || y >= l.Text.Y+l.Text.H || x != wantX {
			t.Errorf("width %d: cursor (%d,%d,%v), want x %d after \"end\" in the text area %+v", w, x, y, vis, wantX, l.Text)
		}
	}
}

func TestWrapFollowsLineNumberToggle(t *testing.T) {
	a, _ := textApp(t, 40, 8, "x")
	before := a.Active().Ed.WrapWidth
	a.Exec("view.linenumbers")
	a.Draw()
	l, _ := a.layout()
	if got := a.Active().Ed.WrapWidth; got != l.Text.W || got == before {
		t.Errorf("WrapWidth = %d (was %d), want %d", got, before, l.Text.W)
	}
}

func TestDragAutoscrollCountsVisualRows(t *testing.T) {
	// three lines of three visual rows each; the text area shows five rows,
	// so content remains below although TopLine+rows >= LineCount
	line := strings.Repeat("abcd ", 6) // 30 cells: rows of 10, 10 and 10 at width 12
	a, _ := newTestApp(t, 17, 7)       // gutter 5, 12 text columns; menu, 5 text rows, status
	a.Active().Ed.Paste(line + "\n" + line + "\n" + line)
	a.Active().Ed.SetCursor(buffer.Pos{}, false)
	a.Draw()
	l, _ := a.layout()
	ed := a.Active().Ed
	if ed.WrapWidth != l.Text.W || len(buffer.WrapLine(line, l.Text.W, 4)) < 2 {
		t.Fatalf("setup: WrapWidth %d, text %+v", ed.WrapWidth, l.Text)
	}
	if ed.TopLine+l.Text.H < ed.Buf.LineCount() {
		t.Fatalf("setup: the buffer lines alone overflow the text area")
	}
	g := l.Text.X
	mouse(a, g, l.Text.Y, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g, l.Text.Y+l.Text.H-1, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine == 0 && ed.TopSub == 0 {
		t.Errorf("drag on the last row did not scroll: TopLine %d, TopSub %d", ed.TopLine, ed.TopSub)
	}
	for range 20 {
		mouse(a, g, l.Text.Y+l.Text.H-1, tcell.ButtonPrimary, tcell.ModNone)
	}
	if ed.Cursor.Line != 2 {
		t.Errorf("dragging down should reach the last line: cursor %v", ed.Cursor)
	}
	top, sub := ed.TopLine, ed.TopSub
	mouse(a, g, l.Text.Y+l.Text.H-1, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != top || ed.TopSub != sub {
		t.Errorf("no content below: scrolled to %d/%d from %d/%d", ed.TopLine, ed.TopSub, top, sub)
	}
}

func TestLargeFileDisablesHighlight(t *testing.T) {
	const fiveMB = 5 << 20
	unit := "var x = 1 // c\n"
	src := strings.Repeat(unit, fiveMB/len(unit)+1)[:fiveMB+1]
	if src[len(src)-1] == '\n' {
		src = src[:len(src)-1] + "x"
	}
	path := filepath.Join(t.TempDir(), "big.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a, s := newTestApp(t, 120, 8)
	f := syncHooks(a)
	mustOpen(t, a, path)
	if row := statusRow(s); !strings.Contains(row, "Highlighting off (file over 5 MB)") {
		t.Errorf("status = %q", row)
	}
	if m := a.model(); m.Language != "Plain text" || m.Spans != nil {
		t.Errorf("language %q, spans set %v", m.Language, m.Spans != nil)
	}
	press(a, "x")
	f.idle(a, s)
	if f.runs != 0 {
		t.Errorf("tokenise jobs run: %d", f.runs)
	}
}

func TestSaveAsRedetectsLanguage(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	typeText(a, "print(1)")
	if m := a.model(); m.Language != "Plain text" {
		t.Errorf("untitled language = %q", m.Language)
	}
	press(a, "Ctrl+S")
	wantPrompt(t, a, "Save as")
	replaceField(a, filepath.Join(t.TempDir(), "x.py"))
	press(a, "Enter")
	if row := statusRow(s); !strings.HasSuffix(row, "Python") {
		t.Errorf("status = %q, want the language Python", row)
	}
	if fg := cellFg(a, s, 0, 0); fg != tcell.ColorBlue && fg != tcell.ColorRed {
		t.Errorf("print colour = %v, want a highlighted name", fg)
	}
}

func TestStatusShowsLanguage(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	mustOpen(t, a, writeFile(t, "a.go", "package main\n"))
	if row := statusRow(s); !strings.HasSuffix(row, "Spaces:4  Go") {
		t.Errorf("status = %q", row)
	}
	mustOpen(t, a, writeFile(t, "notes", "hello\n"))
	if row := statusRow(s); !strings.HasSuffix(row, "Plain text") {
		t.Errorf("status = %q", row)
	}
}

func TestShowWhitespaceToggle(t *testing.T) {
	a, s := textApp(t, 40, 6, "a b")
	l, _ := a.layout()
	if got := textRow(a, s, l.Text.Y); got != "a b" {
		t.Errorf("off: row = %q", got)
	}
	a.Exec("view.whitespace")
	a.Draw()
	if got := textRow(a, s, l.Text.Y); got != "a·b" {
		t.Errorf("on: row = %q", got)
	}
}

func TestWrapCursorVisibleAtFullRow(t *testing.T) {
	a, s := newTestApp(t, 30, 8)
	l, _ := a.layout()
	wantVisible := func(what string) {
		t.Helper()
		l, _ := a.layout()
		x, y, vis := s.GetCursor()
		if !vis || x < l.Text.X || x >= l.Text.X+l.Text.W || y < l.Text.Y || y >= l.Text.Y+l.Text.H {
			t.Errorf("%s: cursor (%d,%d,%v) outside the text area %+v", what, x, y, vis, l.Text)
		}
	}
	typeText(a, strings.Repeat("a", l.Text.W))
	wantVisible("after a full row")
	typeText(a, " ")
	wantVisible("after a hanging space")
}

func TestWheelScrollsWithinOneWrappedLine(t *testing.T) {
	a, s := textApp(t, 30, 8, strings.Repeat("abcdefghij", 40))
	l, _ := a.layout()
	before := textRow(a, s, l.Text.Y)
	mouse(a, l.Text.X+1, l.Text.Y+1, tcell.WheelDown, tcell.ModNone)
	if got := textRow(a, s, l.Text.Y); got == before {
		t.Errorf("wheel down did not change the top row %q", got)
	}
	if ed := a.Active().Ed; ed.TopLine != 0 || ed.TopSub != wheelStep {
		t.Errorf("wheel down: %d/%d", ed.TopLine, ed.TopSub)
	}
}

func TestDragAutoscrollWithinOneWrappedLine(t *testing.T) {
	a, _ := textApp(t, 30, 8, strings.Repeat("abcdefghij", 40))
	l, _ := a.layout()
	ed := a.Active().Ed
	mouse(a, l.Text.X, l.Text.Y, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, l.Text.X, l.Text.Y+l.Text.H-1, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopSub == 0 {
		t.Errorf("drag on the last row did not scroll: %d/%d", ed.TopLine, ed.TopSub)
	}
}
