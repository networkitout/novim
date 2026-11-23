package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/editor"
)

func newScreen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(w, h)
	return s
}

// lines returns each screen row's text with trailing spaces trimmed. The
// second cell of a wide character is skipped.
func lines(s tcell.SimulationScreen) []string {
	cells, w, h := s.GetContents()
	out := make([]string, h)
	for y := 0; y < h; y++ {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			str := string(cells[y*w+x].Runes)
			sb.WriteString(str)
			if uniseg.StringWidth(str) == 2 {
				x++
			}
		}
		out[y] = strings.TrimRight(sb.String(), " ")
	}
	return out
}

func model(text string) Model {
	return Model{Ed: editor.New(text), Name: "a.txt", LineNumbers: true}
}

func TestDrawGutterAndStatus(t *testing.T) {
	s := newScreen(t, 40, 5)
	Draw(s, model("one\ntwo"))
	got := lines(s)
	if got[0] != " 1 │ one" || got[1] != " 2 │ two" {
		t.Errorf("rows = %q", got[:2])
	}
	if got[2] != "" || got[3] != "" {
		t.Errorf("rows past the end should be blank: %q", got[2:4])
	}
	if !strings.HasPrefix(got[4], "a.txt") || !strings.HasSuffix(got[4], "UTF-8  LF  Spaces:4") {
		t.Errorf("status = %q", got[4])
	}
	if !strings.Contains(got[4], "Ln 1, Col 1   UTF-8") {
		t.Errorf("status lacks position: %q", got[4])
	}
	cells, w, _ := s.GetContents()
	if _, _, attr := cells[4*w].Style.Decompose(); attr&tcell.AttrReverse == 0 {
		t.Error("status bar should be reverse video")
	}
}

func TestDrawStatusFields(t *testing.T) {
	s := newScreen(t, 60, 3)
	m := model("\tx")
	m.Ed.CRLF = true
	m.Ed.UseSpaces = false
	m.Ed.Move(editor.LineEnd, false)
	m.Language = "Go"
	Draw(s, m)
	if got := lines(s)[2]; !strings.HasSuffix(got, "Ln 1, Col 6   UTF-8  CRLF  Tabs  Go") {
		t.Errorf("status = %q", got)
	}
}

func TestDrawStatusMessageAndNote(t *testing.T) {
	s := newScreen(t, 40, 3)
	m := model("x")
	m.Note = "read-only"
	Draw(s, m)
	if got := lines(s)[2]; !strings.HasPrefix(got, "a.txt (read-only)") {
		t.Errorf("status = %q", got)
	}
	m.Status = "Saved a.txt"
	Draw(s, m)
	if got := lines(s)[2]; !strings.HasPrefix(got, "Saved a.txt") {
		t.Errorf("status = %q", got)
	}
}

func TestDrawStatusDropsRightFields(t *testing.T) {
	m := model("x")
	m.Language = "Go"
	cases := map[int]string{
		// width: expected end of the status row
		30: "Ln 1, Col 1   UTF-8  LF",
		24: "Ln 1, Col 1",
		12: "a.txt",
	}
	for w, want := range cases {
		s := newScreen(t, w, 2)
		Draw(s, m)
		if got := lines(s)[1]; !strings.HasSuffix(got, want) || !strings.HasPrefix(got, "a.txt") {
			t.Errorf("width %d: status = %q, want suffix %q", w, got, want)
		}
	}
}

func TestDrawModifiedMarker(t *testing.T) {
	s := newScreen(t, 40, 5)
	m := model("one")
	m.Ed.InsertText("x")
	Draw(s, m)
	if got := lines(s)[4]; !strings.HasPrefix(got, "a.txt ●") {
		t.Errorf("status = %q", got)
	}
}

func TestDrawTinySizes(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {5, 1}, {3, 2}, {2, 10}, {6, 3}} {
		s := newScreen(t, sz[0], sz[1])
		m := model("hello\n世界\tx")
		m.Ed.InsertText("y")
		lay := Draw(s, m)
		if lay.Text.W < 0 || lay.Text.H < 0 || lay.Gutter.W < 0 {
			t.Errorf("%v: negative layout %+v", sz, lay)
		}
	}
}

func TestComputeLayout(t *testing.T) {
	m := model(strings.Repeat("x\n", 120)) // 121 lines: 3 digits
	l := Compute(40, 10, m)
	if l.Gutter != (Rect{0, 0, 7, 9}) || l.Text != (Rect{7, 0, 32, 9}) || l.Scroll != (Rect{39, 0, 1, 9}) ||
		l.Status != (Rect{0, 9, 40, 1}) {
		t.Errorf("layout = %+v", l)
	}
	if l = Compute(7, 10, m); l.Gutter.W != 0 || l.Text.W != 7 {
		t.Errorf("narrow layout should drop the gutter: %+v", l)
	}
	if l = Compute(40, 1, m); l.Status.H != 0 || l.Text.H != 1 {
		t.Errorf("one-row layout should drop the status bar: %+v", l)
	}
	m.LineNumbers = false
	if l = Compute(40, 10, m); l.Gutter.W != 0 || l.Text.W != 39 {
		t.Errorf("no line numbers: %+v", l)
	}
}

func TestDrawWideCharAtEdge(t *testing.T) {
	s := newScreen(t, 4, 2)
	m := model("abc世d")
	m.LineNumbers = false
	Draw(s, m)
	cells, w, _ := s.GetContents()
	if r := cells[3].Runes; len(r) != 1 || r[0] != ' ' {
		t.Errorf("edge cell = %q, want blank", string(r))
	}
	for i := 0; i < w; i++ {
		if strings.ContainsRune(string(cells[i].Runes), '世') {
			t.Errorf("wide rune drawn at %d", i)
		}
	}
	if got := lines(s)[0]; got != "abc" {
		t.Errorf("row = %q", got)
	}
}

func TestDrawHorizontalScroll(t *testing.T) {
	s := newScreen(t, 10, 2)
	m := model("a\tb世cdefgh")
	m.LineNumbers = false
	m.Ed.TabWidth = 4
	// display: a(0) tab(1-3) b(4) 世(5-6) c(7) ...
	m.Ed.LeftCol = 2
	Draw(s, m)
	if got := lines(s)[0]; got != "  b世cdefg" {
		t.Errorf("LeftCol 2: row = %q", got)
	}
	m.Ed.LeftCol = 6 // starts inside the wide rune
	Draw(s, m)
	if got := lines(s)[0]; got != " cdefgh" {
		t.Errorf("LeftCol 6: row = %q", got)
	}
}

func TestCursorPosition(t *testing.T) {
	s := newScreen(t, 40, 5)
	m := model("\tab")
	m.Ed.Move(editor.LineEnd, false)
	lay := Draw(s, m)
	x, y, vis := s.GetCursor()
	if !vis || x != lay.Gutter.W+6 || y != 0 {
		t.Errorf("cursor = (%d,%d,%v), want (%d,0,true)", x, y, vis, lay.Gutter.W+6)
	}
	if lay.Gutter.W != 5 {
		t.Errorf("gutter width = %d", lay.Gutter.W)
	}
}

func TestCursorHiddenOffScreen(t *testing.T) {
	s := newScreen(t, 20, 3)
	m := model("a\nb\nc\nd")
	m.Ed.Move(editor.FileEnd, false) // line 4, but only rows 0-1 are text
	Draw(s, m)
	if _, _, vis := s.GetCursor(); vis {
		t.Error("cursor outside the text area should be hidden")
	}
}

func TestDrawControlChars(t *testing.T) {
	s := newScreen(t, 30, 3)
	m := model("a\x1b[31mb\r")
	m.LineNumbers = false
	Draw(s, m)
	if got := lines(s)[0]; got != "a␛[31mb␍" {
		t.Errorf("row = %q", got)
	}
	cells, w, h := s.GetContents()
	for i := 0; i < w*h; i++ {
		for _, r := range cells[i].Runes {
			if buffer.IsControl(r) {
				t.Fatalf("cell %d holds control rune %U", i, r)
			}
		}
	}
	if fg, _, _ := cells[1].Style.Decompose(); fg != tcell.ColorGray {
		t.Errorf("control glyph colour = %v", fg)
	}
}

func TestDrawGraphemeClusters(t *testing.T) {
	flag := "\U0001F1E9\U0001F1EA" // two regional indicators
	for _, tc := range []struct{ line, prefix string }{
		{flag + "x", flag},
		{"éx", "é"},
		{"a​x", "a​"}, // zero-width cluster
	} {
		s := newScreen(t, 30, 3)
		m := model(tc.line)
		lay := Draw(s, m)
		want := lay.Gutter.W + buffer.ColToDisplay(tc.line, len(tc.prefix), 4)
		cells, _, _ := s.GetContents()
		if r := cells[want].Runes; len(r) != 1 || r[0] != 'x' {
			t.Errorf("%q: cell %d = %q, want x", tc.line, want, string(r))
		}
	}
	s := newScreen(t, 30, 3)
	lay := Draw(s, model(flag+"x"))
	cells, _, _ := s.GetContents()
	if got := string(cells[lay.Gutter.W].Runes); got != flag {
		t.Errorf("flag cell = %q", got)
	}
}

// reversed reports, for each cell of row y from x0 to x1 (exclusive),
// whether it is drawn in reverse video.
func reversed(s tcell.SimulationScreen, y, x0, x1 int) string {
	cells, w, _ := s.GetContents()
	var sb strings.Builder
	for x := x0; x < x1; x++ {
		if _, _, attr := cells[y*w+x].Style.Decompose(); attr&tcell.AttrReverse != 0 {
			sb.WriteByte('R')
		} else {
			sb.WriteByte('.')
		}
	}
	return sb.String()
}

func TestDrawSelection(t *testing.T) {
	s := newScreen(t, 20, 4)
	m := model("hello world\nab\ncd")
	m.LineNumbers = false
	m.Ed.SetCursor(buffer.Pos{Line: 0, Col: 6}, false)
	m.Ed.SetCursor(buffer.Pos{Line: 2, Col: 1}, true)
	Draw(s, m)
	// row 0: "world" plus its line break; row 1: "ab" plus break; row 2: "c".
	if got := reversed(s, 0, 0, 13); got != "......RRRRRR." {
		t.Errorf("row 0 = %s", got)
	}
	if got := reversed(s, 1, 0, 4); got != "RRR." {
		t.Errorf("row 1 = %s", got)
	}
	if got := reversed(s, 2, 0, 3); got != "R.." {
		t.Errorf("row 2 = %s", got)
	}
	if got := lines(s)[0]; got != "hello world" {
		t.Errorf("text changed: %q", got)
	}
}

func TestDrawSelectionReversedAnchor(t *testing.T) {
	s := newScreen(t, 20, 3)
	m := model("abcdef")
	m.LineNumbers = false
	m.Ed.SetCursor(buffer.Pos{Col: 4}, false)
	m.Ed.SetCursor(buffer.Pos{Col: 1}, true)
	Draw(s, m)
	if got := reversed(s, 0, 0, 7); got != ".RRR..." {
		t.Errorf("row = %s", got)
	}
}

func TestDrawSelectionTabsAndControls(t *testing.T) {
	s := newScreen(t, 20, 3)
	m := model("\tx\x01y")
	m.LineNumbers = false
	m.Ed.SelectAll()
	Draw(s, m)
	// tab (4 cells), x, ␁, y; the last line has no line break to show.
	if got := reversed(s, 0, 0, 8); got != "RRRRRRR." {
		t.Errorf("row = %s", got)
	}
	cells, _, _ := s.GetContents()
	if fg, _, _ := cells[5].Style.Decompose(); fg != tcell.ColorGray {
		t.Errorf("selected control glyph colour = %v", fg)
	}
}

func TestDrawSelectionScrolled(t *testing.T) {
	s := newScreen(t, 5, 2) // 5 text columns, no gutter
	m := model("abcdefgh\nx")
	m.LineNumbers = false
	m.Ed.SelectAll()
	m.Ed.LeftCol = 4
	Draw(s, m)
	// "efgh" then the line break at display column 8 (screen 4).
	if got := reversed(s, 0, 0, 5); got != "RRRRR" {
		t.Errorf("row = %s", got)
	}
	m.Ed.LeftCol = 0
	Draw(s, m)
	if got := reversed(s, 0, 0, 5); got != "RRRRR" {
		t.Errorf("unscrolled row = %s", got)
	}
}

func TestDrawEmptySelectionNotShown(t *testing.T) {
	s := newScreen(t, 20, 3)
	m := model("abc")
	m.LineNumbers = false
	m.Ed.SetCursor(buffer.Pos{Col: 1}, false)
	m.Ed.SetCursor(buffer.Pos{Col: 1}, true) // anchor == cursor
	Draw(s, m)
	if got := reversed(s, 0, 0, 4); got != "...." {
		t.Errorf("row = %s", got)
	}
}
