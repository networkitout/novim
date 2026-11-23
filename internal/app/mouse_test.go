package app

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/clipboard"
)

// mouse sends one mouse event and redraws, as Run does.
func mouse(a *App, x, y int, btn tcell.ButtonMask, mod tcell.ModMask) {
	a.HandleEvent(tcell.NewEventMouse(x, y, btn, mod))
	a.Draw()
}

// click presses and releases the primary button at (x, y).
func click(a *App, x, y int) {
	mouse(a, x, y, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, x, y, tcell.ButtonNone, tcell.ModNone)
}

// fakeClock makes the app's clock return *now.
func fakeClock(a *App) *time.Time {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	return &now
}

// textTop is the screen row of the first text row, below the menu bar.
func textTop(a *App) int {
	l, _ := a.layout()
	return l.Text.Y
}

// gutterW is the active layout's gutter width.
func gutterW(a *App) int {
	l, _ := a.layout()
	return l.Gutter.W
}

// textApp returns an app on a w x h screen holding text in an unnamed tab.
func textApp(t *testing.T, w, h int, text string) (*App, tcell.SimulationScreen) {
	t.Helper()
	a, s := newTestApp(t, w, h)
	a.Active().Ed.Paste(text)
	a.Active().Ed.SetCursor(buffer.Pos{}, false)
	a.Draw()
	return a, s
}

func numbered(n int) string {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		sb.WriteString("line " + string(rune('a'+i%26)) + "\n")
	}
	return sb.String()
}

func TestClickPlacesCursor(t *testing.T) {
	a, s := textApp(t, 40, 7, "hello\nworld")
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	click(a, g+3, top+1)
	if ed.Cursor != (buffer.Pos{Line: 1, Col: 3}) || ed.HasSel {
		t.Errorf("cursor = %v, sel = %v", ed.Cursor, ed.HasSel)
	}
	if x, y, vis := s.GetCursor(); !vis || x != g+3 || y != top+1 {
		t.Errorf("screen cursor = (%d,%d,%v)", x, y, vis)
	}
	click(a, g+20, top)
	if ed.Cursor != (buffer.Pos{Line: 0, Col: 5}) {
		t.Errorf("past line end: cursor = %v", ed.Cursor)
	}
	click(a, g+1, top+4)
	if ed.Cursor != ed.Buf.End() {
		t.Errorf("below last line: cursor = %v", ed.Cursor)
	}
}

func TestDragSelects(t *testing.T) {
	a, _ := textApp(t, 40, 6, "hello world")
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	mouse(a, g, top, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g+3, top, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g+3, top, tcell.ButtonNone, tcell.ModNone)
	if got := ed.SelectedText(); got != "hel" {
		t.Errorf("selection = %q", got)
	}
	press(a, "Ctrl+C")
	if got := ttyOutput(a); got != clipboard.OSC52("hel") {
		t.Errorf("tty = %q", got)
	}
	// After the release, moving without the button does not extend.
	mouse(a, g+6, top, tcell.ButtonNone, tcell.ModNone)
	if got := ed.SelectedText(); got != "hel" {
		t.Errorf("selection after release = %q", got)
	}
}

func TestDoubleTripleClick(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo bar\nbaz")
	top := textTop(a)
	ed := a.Active().Ed
	now := fakeClock(a)
	x := gutterW(a) + 5 // on "bar"
	click(a, x, top)
	if ed.HasSel {
		t.Fatal("single click selected")
	}
	*now = now.Add(100 * time.Millisecond)
	click(a, x, top)
	if got := ed.SelectedText(); got != "bar" {
		t.Errorf("double click selected %q", got)
	}
	*now = now.Add(100 * time.Millisecond)
	click(a, x, top)
	if got := ed.SelectedText(); got != "foo bar\n" {
		t.Errorf("triple click selected %q", got)
	}
	*now = now.Add(100 * time.Millisecond)
	click(a, x, top) // the count wraps to a single click
	if ed.HasSel || ed.Cursor != (buffer.Pos{Col: 5}) {
		t.Errorf("fourth click: sel %q, cursor %v", ed.SelectedText(), ed.Cursor)
	}
	*now = now.Add(100 * time.Millisecond)
	click(a, x, top)
	if got := ed.SelectedText(); got != "bar" {
		t.Errorf("double click after wrap selected %q", got)
	}
	*now = now.Add(500 * time.Millisecond)
	click(a, x, top)
	if ed.HasSel || ed.Cursor != (buffer.Pos{Col: 5}) {
		t.Errorf("late click: sel %q, cursor %v", ed.SelectedText(), ed.Cursor)
	}
	*now = now.Add(100 * time.Millisecond)
	click(a, x+1, top) // another cell: a single click again
	if ed.HasSel || ed.Cursor != (buffer.Pos{Col: 6}) {
		t.Errorf("click on another cell: sel %q, cursor %v", ed.SelectedText(), ed.Cursor)
	}
}

func TestShiftClickExtends(t *testing.T) {
	a, _ := textApp(t, 40, 6, "hello\nworld")
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	click(a, g+2, top)
	mouse(a, g+3, top+1, tcell.ButtonPrimary, tcell.ModShift)
	mouse(a, g+3, top+1, tcell.ButtonNone, tcell.ModNone)
	if got := ed.SelectedText(); got != "llo\nwor" {
		t.Errorf("selection = %q", got)
	}
}

func TestGutterClickSelectsLine(t *testing.T) {
	a, _ := textApp(t, 40, 6, "hello\nworld\nend")
	top := textTop(a)
	ed := a.Active().Ed
	click(a, 1, top+1)
	if got := ed.SelectedText(); got != "world\n" {
		t.Errorf("selection = %q", got)
	}
}

func TestWheelScrollsWithoutMovingCursor(t *testing.T) {
	a, s := textApp(t, 40, 6, numbered(30))
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	mouse(a, g+2, top+2, tcell.WheelDown, tcell.ModNone)
	mouse(a, g+2, top+2, tcell.WheelDown, tcell.ModNone)
	if ed.TopLine != 6 || ed.Cursor != (buffer.Pos{}) {
		t.Errorf("TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
	if !strings.HasPrefix(screenLines(s)[top], "  7 │") {
		t.Errorf("first text row = %q", screenLines(s)[top])
	}
	if _, _, vis := s.GetCursor(); vis {
		t.Error("cursor scrolled off screen should be hidden")
	}
	mouse(a, g+2, top+2, tcell.WheelUp, tcell.ModNone)
	if ed.TopLine != 3 {
		t.Errorf("after WheelUp TopLine = %d", ed.TopLine)
	}
	press(a, "Right") // a key brings the cursor back into view
	if ed.TopLine != 0 || ed.Cursor != (buffer.Pos{Col: 1}) {
		t.Errorf("after Right: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
}

func TestScrollbarClickAndDrag(t *testing.T) {
	a, _ := textApp(t, 40, 12, numbered(99)) // 100 lines, the menu bar, 10 text rows
	top := textTop(a)
	ed := a.Active().Ed
	l, _ := a.layout()
	if l.Scroll.W != 1 {
		t.Fatalf("no scrollbar: %+v", l)
	}
	x := l.Scroll.X
	mouse(a, x, top+9, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 90 || ed.Cursor != (buffer.Pos{}) {
		t.Errorf("press at bottom: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
	mouse(a, x-5, top+3, tcell.ButtonPrimary, tcell.ModNone) // dragging off the column still scrolls
	if ed.TopLine != 30 {
		t.Errorf("drag: TopLine = %d", ed.TopLine)
	}
	mouse(a, x, top+10, tcell.ButtonPrimary, tcell.ModNone) // the status row, below the scrollbar
	if ed.TopLine != 90 {
		t.Errorf("drag below: TopLine = %d", ed.TopLine)
	}
	mouse(a, x, top, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, x, top, tcell.ButtonNone, tcell.ModNone)
	if ed.TopLine != 0 || ed.HasSel {
		t.Errorf("drag to top: TopLine = %d, sel = %v", ed.TopLine, ed.HasSel)
	}
}

func TestDragPastEdgeScrolls(t *testing.T) {
	a, _ := textApp(t, 40, 7, numbered(30)) // the menu bar, 5 text rows, the status bar
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	mouse(a, g, top, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g+2, top+5, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 1 || ed.Cursor != (buffer.Pos{Line: 5, Col: 2}) {
		t.Errorf("first drag: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
	mouse(a, g+2, top+5, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 2 || ed.Cursor != (buffer.Pos{Line: 6, Col: 2}) {
		t.Errorf("second drag: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
	if from, _, ok := ed.Selection(); !ok || from != (buffer.Pos{}) {
		t.Errorf("selection start = %v, %v", from, ok)
	}
	mouse(a, g+2, top+5, tcell.ButtonNone, tcell.ModNone)
	if ed.TopLine != 2 {
		t.Errorf("release scrolled: TopLine = %d", ed.TopLine)
	}
}

func TestDragSurvivesWheel(t *testing.T) {
	a, _ := textApp(t, 40, 7, numbered(30))
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	mouse(a, g, top+1, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g+2, top+1, tcell.ButtonPrimary, tcell.ModNone)
	// tcell posts a wheel turn during a drag without the button bit, and
	// the following motion events with it again.
	mouse(a, g+2, top+1, tcell.WheelDown, tcell.ModNone)
	if ed.TopLine != 3 {
		t.Errorf("wheel during drag: TopLine = %d", ed.TopLine)
	}
	mouse(a, g+4, top+2, tcell.ButtonPrimary, tcell.ModNone)
	from, to, ok := ed.Selection()
	if !ok || from != (buffer.Pos{Line: 1}) || to != (buffer.Pos{Line: 5, Col: 4}) {
		t.Errorf("selection = %v..%v (%v)", from, to, ok)
	}
	mouse(a, g+4, top+2, tcell.ButtonNone, tcell.ModNone)
	mouse(a, g+1, top+2, tcell.WheelUp, tcell.ModNone) // a wheel turn after release
	if _, _, ok := ed.Selection(); !ok || ed.TopLine != 0 {
		t.Errorf("after release: sel %v, TopLine %d", ok, ed.TopLine)
	}
}

func TestDragOnEdgeRowsScrolls(t *testing.T) {
	a, _ := textApp(t, 40, 7, numbered(30)) // 31 lines, 5 text rows (top to top+4)
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	mouse(a, g+1, top+2, tcell.WheelDown, tcell.ModNone)
	mouse(a, g+1, top+2, tcell.WheelDown, tcell.ModNone) // TopLine 6
	mouse(a, g+1, top+2, tcell.ButtonPrimary, tcell.ModNone)
	if ed.Cursor != (buffer.Pos{Line: 8, Col: 1}) {
		t.Fatalf("press: cursor = %v", ed.Cursor)
	}
	mouse(a, g+1, top, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 5 || ed.Cursor != (buffer.Pos{Line: 5, Col: 1}) {
		t.Errorf("first row: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
	mouse(a, g+1, top, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 4 || ed.Cursor != (buffer.Pos{Line: 4, Col: 1}) {
		t.Errorf("first row again: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
	mouse(a, g+1, top+4, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 5 || ed.Cursor != (buffer.Pos{Line: 9, Col: 1}) {
		t.Errorf("last row: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
	if from, _, ok := ed.Selection(); !ok || from != (buffer.Pos{Line: 8, Col: 1}) {
		t.Errorf("anchor = %v (%v)", from, ok)
	}
	mouse(a, g+1, top+4, tcell.ButtonNone, tcell.ModNone)
	// At the top of the buffer the first row does not scroll.
	mouse(a, g+1, top+2, tcell.WheelUp, tcell.ModNone)
	mouse(a, g+1, top+2, tcell.WheelUp, tcell.ModNone)
	mouse(a, g+1, top+2, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g+1, top, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 0 || ed.Cursor != (buffer.Pos{Line: 0, Col: 1}) {
		t.Errorf("top of buffer: TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
}

func TestDragOnLastRowAtEndDoesNotScroll(t *testing.T) {
	a, _ := textApp(t, 40, 7, "a\nb\nc")
	top := textTop(a)
	ed := a.Active().Ed
	g := gutterW(a)
	mouse(a, g, top, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g, top+4, tcell.ButtonPrimary, tcell.ModNone)
	if ed.TopLine != 0 || ed.Cursor != ed.Buf.End() {
		t.Errorf("TopLine = %d, cursor = %v", ed.TopLine, ed.Cursor)
	}
}

func TestDragFromStatusBarDoesNothing(t *testing.T) {
	a, _ := textApp(t, 40, 6, "hello\nworld")
	ed := a.Active().Ed
	ed.SetCursor(buffer.Pos{Line: 1, Col: 2}, false)
	g, top := gutterW(a), textTop(a)
	mouse(a, g+1, 5, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g+3, top, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, g+4, top, tcell.ButtonNone, tcell.ModNone)
	if ed.Cursor != (buffer.Pos{Line: 1, Col: 2}) || ed.HasSel {
		t.Errorf("cursor = %v, sel = %v", ed.Cursor, ed.HasSel)
	}
}

func TestCutPasteUndoRedo(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	ed := a.Active().Ed
	typeText(a, "hello")
	press(a, "Ctrl+A", "Ctrl+X")
	if got := ed.Buf.String(); got != "" {
		t.Errorf("after cut = %q", got)
	}
	if got := ttyOutput(a); got != clipboard.OSC52("hello") {
		t.Errorf("tty = %q", got)
	}
	press(a, "Ctrl+V", "Ctrl+V")
	if got := ed.Buf.String(); got != "hellohello" {
		t.Errorf("after paste = %q", got)
	}
	press(a, "Ctrl+Z", "Ctrl+Z")
	if got := ed.Buf.String(); got != "" {
		t.Errorf("after undo = %q", got)
	}
	press(a, "Ctrl+Y")
	if got := ed.Buf.String(); got != "hello" {
		t.Errorf("after redo = %q", got)
	}
}

func TestCtrlShiftZRedoes(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	typeText(a, "abc")
	press(a, "Ctrl+Z")
	if got := a.Active().Ed.Buf.String(); got != "" {
		t.Fatalf("after undo = %q", got)
	}
	press(a, "Ctrl+Shift+Z")
	if got := a.Active().Ed.Buf.String(); got != "abc" {
		t.Errorf("buffer = %q", got)
	}
}

func TestCopyWithoutSelectionCopiesLine(t *testing.T) {
	a, _ := textApp(t, 40, 6, "one\ntwo")
	press(a, "Down", "Ctrl+C")
	if got := ttyOutput(a); got != clipboard.OSC52("two\n") {
		t.Errorf("tty = %q", got)
	}
	press(a, "Ctrl+X")
	if got := a.Active().Ed.Buf.String(); got != "one" {
		t.Errorf("after cut = %q", got)
	}
}

func TestBracketedPaste(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	ed := a.Active().Ed
	typeText(a, "    ")
	a.HandleEvent(tcell.NewEventPaste(true))
	typeText(a, "a")
	press(a, "Enter")
	typeText(a, "b")
	if got := ed.Buf.String(); got != "    " {
		t.Errorf("text inserted before the paste ended: %q", got)
	}
	a.HandleEvent(tcell.NewEventPaste(false))
	a.Draw()
	if got := ed.Buf.String(); got != "    a\nb" {
		t.Errorf("after paste = %q", got)
	}
	press(a, "Ctrl+Z")
	if got := ed.Buf.String(); got != "    " {
		t.Errorf("after undo = %q", got)
	}
}

func TestBracketedPasteKeysAreData(t *testing.T) {
	p := writeFile(t, "a.txt", "x\n")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	before := a.Active().Ed.Buf.String()
	a.HandleEvent(tcell.NewEventPaste(true))
	typeText(a, "a")
	for _, k := range []string{"Ctrl+Q", "Ctrl+S", "Esc", "Backspace", "Left"} {
		press(a, k)
	}
	a.HandleEvent(tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone))
	a.HandleEvent(tcell.NewEventKey(tcell.KeyCtrlJ, 'j', tcell.ModCtrl)) // a raw "\n", as tcell posts it
	typeText(a, "b")
	if quit := a.HandleEvent(tcell.NewEventPaste(false)); quit {
		t.Error("Ctrl+Q inside a paste quit the editor")
	}
	if got := a.Active().Ed.Buf.String(); got != "a\t\nb"+before {
		t.Errorf("buffer = %q", got)
	}
	if got := readFile(t, p); got != "x\n" {
		t.Errorf("file saved during paste: %q", got)
	}
}

func TestBracketedPasteCRLF(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	typeText(a, "  ")
	a.HandleEvent(tcell.NewEventPaste(true))
	a.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	a.HandleEvent(tcell.NewEventKey(tcell.KeyCtrlJ, 'j', tcell.ModCtrl))
	typeText(a, "z")
	a.HandleEvent(tcell.NewEventPaste(false))
	if got := a.Active().Ed.Buf.String(); got != "  \nz" {
		t.Errorf("CR LF pasted as %q", got)
	}
}

// TestBracketedPasteLF feeds the events tcell v2.13.10 posts for the pasted
// bytes "A\nB": a bare LF (0x0a) arrives as KeyCtrlJ, rune 'j', ModCtrl.
func TestBracketedPasteLF(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	for _, ev := range []tcell.Event{
		tcell.NewEventPaste(true),
		tcell.NewEventKey(tcell.KeyRune, 'A', tcell.ModNone),
		tcell.NewEventKey(tcell.KeyCtrlJ, 'j', tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyRune, 'B', tcell.ModNone),
		tcell.NewEventKey(tcell.KeyCtrlJ, 'j', tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyCtrlJ, 'j', tcell.ModCtrl),
		tcell.NewEventPaste(false),
	} {
		a.HandleEvent(ev)
	}
	if got := a.Active().Ed.Buf.String(); got != "A\nB\n\n" {
		t.Errorf("buffer = %q", got)
	}
}

func TestEmptyPasteDoesNothing(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	ed := a.Active().Ed
	typeText(a, "hello")
	press(a, "Ctrl+A", "Ctrl+V") // the clipboard is empty
	if got := ed.Buf.String(); got != "hello" || ed.SelectedText() != "hello" {
		t.Errorf("Ctrl+V: buffer %q, selection %q", got, ed.SelectedText())
	}
	a.HandleEvent(tcell.NewEventPaste(true))
	press(a, "Ctrl+Q") // dropped: the paste collects nothing
	a.HandleEvent(tcell.NewEventPaste(false))
	if got := ed.Buf.String(); got != "hello" || ed.SelectedText() != "hello" {
		t.Errorf("bracketed: buffer %q, selection %q", got, ed.SelectedText())
	}
	press(a, "Ctrl+Z") // the only undo step is the typing
	if got := ed.Buf.String(); got != "" {
		t.Errorf("after one undo = %q", got)
	}
}

func TestUnterminatedPasteTimesOut(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	ed := a.Active().Ed
	now := fakeClock(a)
	a.HandleEvent(tcell.NewEventPaste(true))
	typeText(a, "a")
	*now = now.Add(2100 * time.Millisecond)
	press(a, "Ctrl+A") // handled as a command once the paste is abandoned
	if got := ed.Buf.String(); got != "a" {
		t.Errorf("buffer = %q", got)
	}
	if got := ed.SelectedText(); got != "a" {
		t.Errorf("Ctrl+A after the timeout did not select all: %q", got)
	}
	typeText(a, "b")
	if got := ed.Buf.String(); got != "b" {
		t.Errorf("typing after the timeout = %q", got)
	}
}

func TestSelectAllEscClears(t *testing.T) {
	a, s := textApp(t, 40, 6, "one\ntwo")
	ed := a.Active().Ed
	press(a, "Ctrl+A")
	if got := ed.SelectedText(); got != "one\ntwo" {
		t.Errorf("selection = %q", got)
	}
	first := textTop(a)*40 + gutterW(a) // the first text cell
	cells, _, _ := s.GetContents()
	if _, _, attr := cells[first].Style.Decompose(); attr&tcell.AttrReverse == 0 {
		t.Error("selected text not drawn reversed")
	}
	press(a, "Esc")
	if ed.HasSel {
		t.Error("Esc did not clear the selection")
	}
	cells, _, _ = s.GetContents()
	if _, _, attr := cells[first].Style.Decompose(); attr&tcell.AttrReverse != 0 {
		t.Error("selection still drawn after Esc")
	}
}

func TestRunPaste(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	for _, ev := range []tcell.Event{
		tcell.NewEventPaste(true),
		tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone),
		tcell.NewEventKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyRune, 'b', tcell.ModNone),
		tcell.NewEventPaste(false),
		tcell.NewEventKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyRune, 'd', tcell.ModNone), // Don't save
	} {
		if err := s.PostEvent(ev); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if got := a.Active().Ed.Buf.String(); got != "ab" {
		t.Errorf("buffer = %q", got)
	}
}
