package app

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/editor"
)

// promptRow returns row i of the open prompt as drawn, or "" when the
// prompt has fewer rows.
func promptRow(a *App, s tcell.SimulationScreen, i int) string {
	l, _ := a.layout()
	if i >= l.Prompt.H {
		return ""
	}
	return screenLines(s)[l.Prompt.Y+i]
}

// fieldText is the text of the open prompt's field i.
func fieldText(a *App, i int) string {
	if a.prompt == nil {
		return "<no prompt>"
	}
	return a.prompt.fields[i].text
}

func p(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }

// wantSel checks that the selection is exactly from..to.
func wantSel(t *testing.T, ed *editor.Editor, from, to buffer.Pos) {
	t.Helper()
	f, e, ok := ed.Selection()
	if !ok || f != from || e != to {
		t.Errorf("selection = %v..%v (%v), want %v..%v", f, e, ok, from, to)
	}
}

func wantNoSel(t *testing.T, ed *editor.Editor) {
	t.Helper()
	if f, e, ok := ed.Selection(); ok {
		t.Errorf("selection = %v..%v, want none", f, e)
	}
}

func wantPromptInfo(t *testing.T, a *App, s tcell.SimulationScreen, info string) {
	t.Helper()
	if row := promptRow(a, s, 0); !strings.Contains(row, info) {
		t.Errorf("prompt row = %q, want it to contain %q", row, info)
	}
}

func TestFindIncremental(t *testing.T) {
	a, s := textApp(t, 40, 6, "a foo b foo")
	ed := a.Active().Ed
	press(a, "Ctrl+F")
	typeText(a, "foo")
	wantSel(t, ed, p(0, 2), p(0, 5))
	wantPromptInfo(t, a, s, "1 of 2")
	if row := promptRow(a, s, 0); !strings.HasPrefix(row, " Find: foo") {
		t.Errorf("prompt row = %q", row)
	}
	press(a, "Enter")
	wantSel(t, ed, p(0, 8), p(0, 11))
	wantPromptInfo(t, a, s, "2 of 2")
	press(a, "Enter")
	wantSel(t, ed, p(0, 2), p(0, 5))
	wantPromptInfo(t, a, s, "1 of 2")
	press(a, "Shift+Enter")
	wantSel(t, ed, p(0, 8), p(0, 11))
	press(a, "Shift+F3")
	wantSel(t, ed, p(0, 2), p(0, 5))
	press(a, "F3")
	wantSel(t, ed, p(0, 8), p(0, 11))
}

func TestFindStartsAtCursor(t *testing.T) {
	a, s := textApp(t, 40, 6, "foo x foo y foo")
	ed := a.Active().Ed
	ed.SetCursor(p(0, 4), false)
	press(a, "Ctrl+F")
	typeText(a, "foo")
	wantSel(t, ed, p(0, 6), p(0, 9))
	wantPromptInfo(t, a, s, "2 of 3")
}

func TestFindNoMatches(t *testing.T) {
	a, s := textApp(t, 40, 6, "a foo")
	ed := a.Active().Ed
	ed.SetCursor(p(0, 1), false)
	press(a, "Ctrl+F")
	typeText(a, "zzz")
	wantPromptInfo(t, a, s, "No matches")
	wantNoSel(t, ed)
	if ed.Cursor != p(0, 1) {
		t.Errorf("cursor = %v", ed.Cursor)
	}
	// A query that matched and then stops matching returns to the origin.
	press(a, "Ctrl+A")
	typeText(a, "foo")
	wantSel(t, ed, p(0, 2), p(0, 5))
	typeText(a, "x")
	wantNoSel(t, ed)
	if ed.Cursor != p(0, 1) {
		t.Errorf("cursor after losing the match = %v", ed.Cursor)
	}
	press(a, "Ctrl+A", "Backspace")
	wantNoSel(t, ed)
	if row := promptRow(a, s, 0); strings.Contains(row, "No matches") {
		t.Errorf("empty query shows %q", row)
	}
}

func TestFindEscKeepsSelection(t *testing.T) {
	a, _ := textApp(t, 40, 6, "a foo b foo")
	ed := a.Active().Ed
	press(a, "Ctrl+F")
	typeText(a, "foo")
	press(a, "Enter", "Esc")
	if a.prompt != nil {
		t.Fatal("prompt still open after Esc")
	}
	if l, _ := a.layout(); l.Prompt.H != 0 {
		t.Errorf("prompt rect after Esc = %+v", l.Prompt)
	}
	wantSel(t, ed, p(0, 8), p(0, 11))
	// Reopening offers the remembered query (here the selected text), selected.
	press(a, "Ctrl+F")
	if got := fieldText(a, 0); got != "foo" {
		t.Errorf("reopened query = %q", got)
	}
}

func TestFindNextAfterClose(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo x foo y foo")
	ed := a.Active().Ed
	press(a, "Ctrl+F")
	typeText(a, "foo")
	press(a, "Esc")
	wantSel(t, ed, p(0, 0), p(0, 3))
	press(a, "F3")
	wantSel(t, ed, p(0, 6), p(0, 9))
	press(a, "Ctrl+G")
	wantSel(t, ed, p(0, 12), p(0, 15))
	press(a, "Shift+F3")
	wantSel(t, ed, p(0, 6), p(0, 9))
	if a.prompt != nil {
		t.Error("F3 opened a prompt")
	}
	ed.SetCursor(p(0, 13), false)
	press(a, "F3")
	wantSel(t, ed, p(0, 0), p(0, 3)) // wraps
}

func TestFindNextWithoutQueryOpensFind(t *testing.T) {
	a, s := textApp(t, 40, 6, "foo")
	press(a, "F3")
	if a.prompt == nil || !strings.HasPrefix(promptRow(a, s, 0), " Find:") {
		t.Fatalf("F3 without a query: prompt row = %q", promptRow(a, s, 0))
	}
	press(a, "Esc")
	press(a, "Shift+F3")
	if a.prompt == nil {
		t.Fatal("Shift+F3 without a query did not open Find")
	}
}

func TestFindNextNoMatchesStatus(t *testing.T) {
	a, s := textApp(t, 40, 6, "foo")
	press(a, "Ctrl+F")
	typeText(a, "zz")
	press(a, "Esc", "F3")
	if !strings.Contains(statusRow(s), "No matches") {
		t.Errorf("status = %q", statusRow(s))
	}
}

func TestFindUsesSingleLineSelection(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo bar\nbaz")
	ed := a.Active().Ed
	ed.SetCursor(p(0, 4), false)
	ed.SetCursor(p(0, 7), true)
	press(a, "Ctrl+F")
	if got := fieldText(a, 0); got != "bar" {
		t.Fatalf("query = %q", got)
	}
	typeText(a, "b") // the initial text is selected: typing replaces it
	if got := fieldText(a, 0); got != "b" {
		t.Errorf("query after typing = %q", got)
	}
	press(a, "Esc")
	// A selection over two lines is ignored: the remembered query is used.
	ed.SetCursor(p(0, 0), false)
	ed.SetCursor(p(1, 2), true)
	press(a, "Ctrl+F")
	if got := fieldText(a, 0); got != "b" {
		t.Errorf("query with a multi-line selection = %q", got)
	}
}

func TestFindToggles(t *testing.T) {
	a, s := textApp(t, 60, 6, "Foo foo foobar")
	ed := a.Active().Ed
	press(a, "Ctrl+F")
	typeText(a, "foo")
	wantPromptInfo(t, a, s, "1 of 3")
	press(a, "Alt+C")
	wantPromptInfo(t, a, s, "1 of 2")
	wantSel(t, ed, p(0, 4), p(0, 7))
	press(a, "Alt+W")
	wantPromptInfo(t, a, s, "1 of 1")
	// Clicking a toggle flips it too.
	row := promptRow(a, s, 0)
	x := strings.Index(row, "[Aa]")
	if x < 0 {
		t.Fatalf("no case toggle in %q", row)
	}
	l, _ := a.layout()
	click(a, x+1, l.Prompt.Y)
	wantPromptInfo(t, a, s, "1 of 2")
	press(a, "Esc", "Ctrl+F")
	if !a.search.opts.WholeWord || a.search.opts.CaseSensitive {
		t.Errorf("remembered options = %+v", a.search.opts)
	}
}

func TestFindAfterClickInText(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo foo foo")
	ed := a.Active().Ed
	press(a, "Ctrl+F")
	typeText(a, "foo")
	l, _ := a.layout()
	click(a, l.Text.X+5, l.Text.Y)
	press(a, "Enter")
	wantSel(t, ed, p(0, 8), p(0, 11))
	click(a, l.Text.X+6, l.Text.Y) // another cell, so not a double click
	press(a, "Shift+Enter")
	wantSel(t, ed, p(0, 4), p(0, 7))
}

func TestFindQueryRememberedAcrossTabs(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo")
	press(a, "Ctrl+F")
	typeText(a, "bar")
	press(a, "Esc")
	a.NewTab()
	ed := a.Active().Ed
	ed.Paste("x bar")
	ed.SetCursor(p(0, 0), false)
	press(a, "F3")
	wantSel(t, ed, p(0, 2), p(0, 5))
}

func TestFindHighlightsMatches(t *testing.T) {
	a, s := textApp(t, 40, 6, "foo foo foo")
	press(a, "Ctrl+F")
	typeText(a, "foo")
	l, _ := a.layout()
	cells, w, _ := s.GetContents()
	var sb strings.Builder
	for x := l.Text.X; x < l.Text.X+11; x++ {
		_, _, attr := cells[l.Text.Y*w+x].Style.Decompose()
		switch {
		case attr&tcell.AttrReverse != 0:
			sb.WriteByte('R')
		case attr&tcell.AttrUnderline != 0:
			sb.WriteByte('U')
		default:
			sb.WriteByte('.')
		}
	}
	if got := sb.String(); got != "RRR.UUU.UUU" {
		t.Errorf("match styles = %s", got)
	}
	press(a, "Esc")
	cells, _, _ = s.GetContents()
	if _, _, attr := cells[l.Text.Y*w+l.Text.X+4].Style.Decompose(); attr&tcell.AttrUnderline != 0 {
		t.Error("matches still underlined after the prompt closed")
	}
}

func TestReplaceOne(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo foo")
	ed := a.Active().Ed
	press(a, "Ctrl+R")
	typeText(a, "foo")
	press(a, "Tab")
	typeText(a, "bar")
	if got := fieldText(a, 1); got != "bar" {
		t.Fatalf("replacement = %q", got)
	}
	press(a, "Enter")
	if got := ed.Buf.String(); got != "bar foo" {
		t.Errorf("buffer = %q", got)
	}
	wantSel(t, ed, p(0, 4), p(0, 7))
	press(a, "Enter")
	if got := ed.Buf.String(); got != "bar bar" {
		t.Errorf("buffer = %q", got)
	}
	press(a, "Esc", "Ctrl+Z")
	if got := ed.Buf.String(); got != "bar foo" {
		t.Errorf("one undo = %q (each replacement is one step)", got)
	}
}

func TestReplaceSkip(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo foo foo")
	ed := a.Active().Ed
	press(a, "Ctrl+R")
	typeText(a, "foo")
	press(a, "Tab")
	typeText(a, "bar")
	press(a, "Ctrl+G")
	wantSel(t, ed, p(0, 4), p(0, 7))
	press(a, "Enter")
	if got := ed.Buf.String(); got != "foo bar foo" {
		t.Errorf("buffer = %q", got)
	}
	wantSel(t, ed, p(0, 8), p(0, 11))
	press(a, "Shift+F3")
	wantSel(t, ed, p(0, 0), p(0, 3))
}

func TestReplaceAllContainsQuery(t *testing.T) {
	a, s := textApp(t, 40, 6, "a a a")
	ed := a.Active().Ed
	ed.MarkSaved()
	press(a, "Ctrl+R")
	typeText(a, "a")
	press(a, "Tab")
	typeText(a, "aa")
	press(a, "Alt+A")
	if got := ed.Buf.String(); got != "aa aa aa" {
		t.Errorf("buffer = %q", got)
	}
	if !strings.Contains(statusRow(s), "Replaced 3 occurrences") {
		t.Errorf("status = %q", statusRow(s))
	}
	wantPromptInfo(t, a, s, "No matches") // the inserted text is not searched again
	press(a, "Esc", "Ctrl+Z")
	if got := ed.Buf.String(); got != "a a a" {
		t.Errorf("after one undo = %q", got)
	}
}

func TestReplaceAllOneOccurrence(t *testing.T) {
	a, s := textApp(t, 40, 6, "a b")
	press(a, "Ctrl+R")
	typeText(a, "b")
	press(a, "Tab")
	typeText(a, "c")
	press(a, "Alt+A")
	if !strings.Contains(statusRow(s), "Replaced 1 occurrence") || strings.Contains(statusRow(s), "occurrences") {
		t.Errorf("status = %q", statusRow(s))
	}
}

func TestReplaceAllNoMatches(t *testing.T) {
	a, s := textApp(t, 40, 6, "a b")
	ed := a.Active().Ed
	ed.MarkSaved()
	press(a, "Ctrl+R")
	typeText(a, "z")
	press(a, "Tab")
	typeText(a, "c")
	press(a, "Alt+A")
	if !strings.Contains(statusRow(s), "No matches") {
		t.Errorf("status = %q", statusRow(s))
	}
	if ed.Modified() || ed.Buf.String() != "a b" {
		t.Errorf("buffer = %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	ed.Undo() // undoes the text the test started with, not a replace step
	if got := ed.Buf.String(); got != "" {
		t.Errorf("after one undo = %q: replace all with no matches left an undo step", got)
	}
}

func TestReplaceWithEmpty(t *testing.T) {
	a, _ := textApp(t, 40, 6, "x-y-z")
	ed := a.Active().Ed
	press(a, "Ctrl+R")
	typeText(a, "-")
	press(a, "Alt+A")
	if got := ed.Buf.String(); got != "xyz" {
		t.Errorf("replace all with empty = %q", got)
	}
	press(a, "Esc")

	a, _ = textApp(t, 40, 6, "a-b-c")
	ed = a.Active().Ed
	press(a, "Ctrl+R")
	typeText(a, "-")
	press(a, "Enter", "Enter")
	if got := ed.Buf.String(); got != "abc" {
		t.Errorf("replace one by one with empty = %q", got)
	}
}

func TestReplaceInSelection(t *testing.T) {
	a, s := textApp(t, 40, 6, "x\nx\nx")
	ed := a.Active().Ed
	ed.SelectLineAt(0)
	ed.SetCursor(p(2, 0), true)
	press(a, "Ctrl+R")
	wantPromptInfo(t, a, s, "in selection")
	typeText(a, "x")
	press(a, "Tab")
	typeText(a, "y")
	press(a, "Alt+A")
	if got := ed.Buf.String(); got != "y\ny\nx" {
		t.Errorf("buffer = %q", got)
	}
}

func TestReplaceScopeTracksEdits(t *testing.T) {
	a, s := textApp(t, 40, 6, "a a\na a\na a")
	ed := a.Active().Ed
	ed.SetCursor(p(0, 0), false)
	ed.SetCursor(p(1, 3), true) // the first two lines
	press(a, "Ctrl+R")
	typeText(a, "a")
	press(a, "Tab")
	typeText(a, "aaa")
	press(a, "Enter", "Enter", "Enter", "Enter")
	want := "aaa aaa\naaa aaa\na a"
	if got := ed.Buf.String(); got != want {
		t.Fatalf("after four replacements = %q, want %q", got, want)
	}
	press(a, "Enter")
	if got := ed.Buf.String(); got != want {
		t.Errorf("a fifth Enter changed the buffer: %q", got)
	}
	wantPromptInfo(t, a, s, "No matches")
}

func TestReplaceReadOnly(t *testing.T) {
	a, s := textApp(t, 40, 6, "foo foo")
	ed := a.Active().Ed
	ed.ReadOnly = true
	press(a, "Ctrl+R")
	typeText(a, "foo")
	press(a, "Tab")
	typeText(a, "bar")
	for _, k := range []string{"Enter", "Alt+A"} {
		a.status = ""
		press(a, k)
		if !strings.Contains(statusRow(s), "Read-only") {
			t.Errorf("%s: status = %q", k, statusRow(s))
		}
		if got := ed.Buf.String(); got != "foo foo" {
			t.Errorf("%s: buffer = %q", k, got)
		}
	}
}

func TestGotoLine(t *testing.T) {
	a, s := textApp(t, 40, 8, "first\nsecond\n\tx\nfourth")
	ed := a.Active().Ed
	gotoLine := func(in string) {
		t.Helper()
		press(a, "Ctrl+L")
		typeText(a, in)
		press(a, "Enter")
	}
	gotoLine("3")
	if ed.Cursor != p(2, 0) || a.prompt != nil {
		t.Errorf("3: cursor %v, prompt open %v", ed.Cursor, a.prompt != nil)
	}
	gotoLine("999")
	if ed.Cursor != p(3, 0) {
		t.Errorf("999: cursor %v", ed.Cursor)
	}
	gotoLine("2:4")
	if ed.Cursor != p(1, 3) || !strings.Contains(statusRow(s), "Ln 2, Col 4") {
		t.Errorf("2:4: cursor %v, status %q", ed.Cursor, statusRow(s))
	}
	gotoLine("3:5") // a tab spans display columns 1-4, so column 5 is the x
	if ed.Cursor != p(2, 1) {
		t.Errorf("3:5: cursor %v", ed.Cursor)
	}
	for _, in := range []string{"0", "-5", " 1 "} {
		ed.SetCursor(p(3, 2), false)
		gotoLine(in)
		if ed.Cursor != p(0, 0) {
			t.Errorf("%q: cursor %v", in, ed.Cursor)
		}
	}
	ed.SetCursor(p(1, 1), false)
	for _, in := range []string{"abc", "2:x", ""} {
		gotoLine(in)
		if a.prompt == nil {
			t.Fatalf("%q closed the prompt", in)
		}
		wantPromptInfo(t, a, s, "Enter a line number")
		if ed.Cursor != p(1, 1) {
			t.Errorf("%q moved the cursor to %v", in, ed.Cursor)
		}
		press(a, "Esc")
	}
}

func TestPromptShrinksTextArea(t *testing.T) {
	a, s := textApp(t, 40, 7, "foo") // the menu bar, 5 text rows, the status bar
	if l, _ := a.layout(); l.Text.H != 5 {
		t.Fatalf("text rows without a prompt = %d", l.Text.H)
	}
	press(a, "Ctrl+F")
	l, _ := a.layout()
	if l.Text.H != 4 || l.Prompt.Y != 5 || l.Prompt.H != 1 || l.Prompt.W != 40 {
		t.Errorf("Find layout: text %+v prompt %+v", l.Text, l.Prompt)
	}
	press(a, "Ctrl+R")
	l, _ = a.layout()
	if l.Text.H != 3 || l.Prompt.Y != 4 || l.Prompt.H != 2 {
		t.Errorf("Replace layout: text %+v prompt %+v", l.Text, l.Prompt)
	}
	if !strings.HasPrefix(promptRow(a, s, 1), " Replace:") {
		t.Errorf("second prompt row = %q", promptRow(a, s, 1))
	}
	press(a, "Esc")
	if l, _ := a.layout(); l.Text.H != 5 || l.Prompt.H != 0 {
		t.Errorf("after Esc: text %+v prompt %+v", l.Text, l.Prompt)
	}
}

func TestTypingInPromptDoesNotEditBuffer(t *testing.T) {
	path := writeFile(t, "a.txt", "hello foo\n")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, path)
	ed := a.Active().Ed
	a.opts.Clipboard.Copy("clip")
	press(a, "Ctrl+F")
	typeText(a, "foo")
	press(a, "Backspace", "Delete", "Left", "Enter", "Tab", "Shift+Tab", "Ctrl+V",
		"Ctrl+X", "Ctrl+Z", "Ctrl+Y", "Alt+Backspace", "Ctrl+A", "Shift+Left", "PageDown")
	typeText(a, "zz")
	press(a, "Ctrl+L")
	typeText(a, "q")
	press(a, "Ctrl+R", "Tab")
	typeText(a, "w")
	if ed.Buf.String() != "hello foo" || ed.Modified() {
		t.Errorf("buffer = %q, modified %v", ed.Buf.String(), ed.Modified())
	}
}

func TestPromptRouting(t *testing.T) {
	path := writeFile(t, "a.txt", "foo bar\n")
	a, s := newTestApp(t, 40, 6)
	mustOpen(t, a, path)
	ed := a.Active().Ed
	press(a, "Ctrl+F")
	typeText(a, "foo")
	press(a, "Alt+C")
	press(a, "Ctrl+R")
	if !strings.HasPrefix(promptRow(a, s, 0), " Find:    foo") || !strings.HasPrefix(promptRow(a, s, 1), " Replace:") {
		t.Errorf("after Ctrl+R: %q / %q", promptRow(a, s, 0), promptRow(a, s, 1))
	}
	if !a.search.opts.CaseSensitive {
		t.Error("switching to Replace lost the case toggle")
	}
	press(a, "Ctrl+F")
	if fieldText(a, 0) != "foo" || len(a.prompt.fields) != 1 {
		t.Errorf("back to Find: fields %d, query %q", len(a.prompt.fields), fieldText(a, 0))
	}
	ed.SetCursor(p(0, 0), false)
	ed.SetCursor(p(0, 3), true)
	ed.Paste("Z") // a change to save
	press(a, "Ctrl+S")
	if got := readFile(t, path); got != "Z bar\n" {
		t.Errorf("file after Ctrl+S = %q", got)
	}
	if a.prompt == nil {
		t.Error("Ctrl+S closed the prompt")
	}
	ed.SetCursor(p(0, 0), false)
	ed.SetCursor(p(0, 1), true)
	press(a, "Ctrl+X")
	if ed.Buf.String() != "Z bar" || ttyOutput(a) != "" {
		t.Errorf("Ctrl+X acted: buffer %q, clipboard output %q", ed.Buf.String(), ttyOutput(a))
	}
	if quit := a.HandleEvent(tcell.NewEventKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl)); !quit || a.prompt != nil {
		t.Errorf("Ctrl+Q: quit %v, prompt open %v", quit, a.prompt != nil)
	}
}

func TestPromptKeysWinOverKeymap(t *testing.T) {
	a, s := textApp(t, 40, 6, "Foo foo")
	if err := a.opts.Keys.Override("edit.selectall", []string{"Alt+C"}); err != nil {
		t.Fatal(err)
	}
	press(a, "Ctrl+F")
	typeText(a, "foo")
	press(a, "Alt+C")
	wantPromptInfo(t, a, s, "1 of 1")
}

func TestPromptFieldEditing(t *testing.T) {
	a, _ := textApp(t, 40, 6, "")
	press(a, "Ctrl+F")
	typeText(a, "abc")
	press(a, "Left", "Left")
	typeText(a, "X")
	press(a, "Home")
	typeText(a, "Y")
	press(a, "End", "Backspace", "Home", "Delete")
	if got := fieldText(a, 0); got != "aXb" {
		t.Errorf("after editing = %q", got)
	}
	press(a, "Ctrl+A")
	typeText(a, "foo bar_1 baz")
	press(a, "Ctrl+Left", "Ctrl+Left")
	typeText(a, "|")
	press(a, "Ctrl+Right")
	typeText(a, "#")
	if got := fieldText(a, 0); got != "foo |bar_1# baz" {
		t.Errorf("word motions = %q", got)
	}
	press(a, "Ctrl+A", "Backspace")
	if got := fieldText(a, 0); got != "" {
		t.Errorf("select all + Backspace = %q", got)
	}
	typeText(a, "éx") // Backspace removes a whole cluster
	press(a, "Left", "Backspace")
	if got := fieldText(a, 0); got != "x" {
		t.Errorf("cluster backspace = %q", got)
	}
}

func TestPromptInitialTextSelected(t *testing.T) {
	a, _ := textApp(t, 40, 6, "foo")
	press(a, "Ctrl+F")
	typeText(a, "foo")
	press(a, "Esc", "Ctrl+F", "Left")
	typeText(a, "x")
	if got := fieldText(a, 0); got != "xfoo" {
		t.Errorf("Left then type = %q", got)
	}
	press(a, "Esc", "Ctrl+F", "End")
	typeText(a, "y")
	if got := fieldText(a, 0); got != "xfooy" {
		t.Errorf("End then type = %q", got)
	}
}

func TestPromptPasteFirstLine(t *testing.T) {
	a, _ := textApp(t, 40, 6, "abc")
	ed := a.Active().Ed
	a.opts.Clipboard.Copy("ab\r\ncd")
	press(a, "Ctrl+F", "Ctrl+V")
	if got := fieldText(a, 0); got != "ab" {
		t.Errorf("Ctrl+V = %q", got)
	}
	press(a, "Ctrl+A")
	a.HandleEvent(tcell.NewEventPaste(true))
	typeText(a, "ab")
	press(a, "Enter")
	typeText(a, "cd")
	a.HandleEvent(tcell.NewEventPaste(false))
	a.Draw()
	if got := fieldText(a, 0); got != "ab" {
		t.Errorf("bracketed paste = %q", got)
	}
	if got := ed.Buf.String(); got != "abc" {
		t.Errorf("buffer = %q", got)
	}
	wantSel(t, ed, p(0, 0), p(0, 2))
}

func TestPromptFieldScrolls(t *testing.T) {
	a, s := textApp(t, 20, 6, "foo")
	press(a, "Ctrl+F")
	long := strings.Repeat("abcdefghij", 4) + "Z"
	typeText(a, long)
	row := promptRow(a, s, 0)
	if !strings.Contains(row, "Z") {
		t.Errorf("end of the query not visible: %q", row)
	}
	x, y, visible := s.GetCursor()
	l, _ := a.layout()
	if !visible || y != l.Prompt.Y || x < 0 || x >= 20 {
		t.Errorf("cursor at %d,%d visible %v", x, y, visible)
	}
	press(a, "Home")
	if row := promptRow(a, s, 0); !strings.Contains(row, "Find: abc") {
		t.Errorf("after Home: %q", row)
	}
	if x2, _, _ := s.GetCursor(); x2 != len(" Find: ") {
		t.Errorf("cursor after Home at x=%d", x2)
	}
}

func TestPromptTinyScreens(t *testing.T) {
	for _, sz := range [][2]int{{20, 2}, {20, 1}, {3, 1}, {1, 3}} {
		a, _ := textApp(t, sz[0], sz[1], "foo foo\nbar")
		press(a, "Ctrl+F")
		typeText(a, "foo")
		press(a, "Enter", "Ctrl+R", "Tab")
		typeText(a, "x")
		press(a, "Enter", "Ctrl+L")
		typeText(a, "2")
		press(a, "Ctrl+F", "Esc")
	}
}

func TestReplaceSearchChangeForgetsReplaced(t *testing.T) {
	a, s := textApp(t, 40, 6, "foo foo")
	press(a, "Ctrl+R")
	typeText(a, "foo")
	press(a, "Tab")
	typeText(a, "bar")
	press(a, "Enter", "Tab", "Ctrl+A")
	typeText(a, "bar") // the inserted text is searchable under a new query
	wantPromptInfo(t, a, s, "1 of 1")
	wantSel(t, a.Active().Ed, p(0, 0), p(0, 3))
}

func TestReplaceToggleForgetsReplaced(t *testing.T) {
	a, s := textApp(t, 40, 6, "a a")
	press(a, "Ctrl+R")
	typeText(a, "a")
	press(a, "Tab")
	typeText(a, "aa")
	press(a, "Enter", "Alt+C")
	wantPromptInfo(t, a, s, "of 3")
}

func TestReplacementChangeForgetsReplaced(t *testing.T) {
	a, s := textApp(t, 40, 6, "a a")
	press(a, "Ctrl+R")
	typeText(a, "a")
	press(a, "Tab")
	typeText(a, "aa")
	press(a, "Enter")
	typeText(a, "x")
	wantPromptInfo(t, a, s, "of 3")
}
