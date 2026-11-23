package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/highlight"
	"github.com/networkitout/novim/internal/search"
)

// wrapModel is model(text) with soft wrap on.
func wrapModel(text string) Model {
	m := model(text)
	m.SoftWrap = true
	return m
}

// textWidth6 returns a screen width that leaves six text columns beside the
// gutter of m.
func textWidth6(m Model) int {
	return Compute(80, 6, m).Gutter.W + 6
}

func TestWrapDraw(t *testing.T) {
	m := wrapModel("aaaa bbbb cccc\nz")
	w := textWidth6(m)
	s := newScreen(t, w, 6)
	l := Draw(s, m)
	if l.Text.W != 6 {
		t.Fatalf("text width = %d, want 6", l.Text.W)
	}
	got := lines(s)
	gutter := func(row int) string { return got[row][:min(len(got[row]), l.Text.X)] }
	text := func(row int) string {
		r := []rune(got[row])
		if len(r) <= l.Text.X {
			return ""
		}
		return string(r[l.Text.X:])
	}
	for row, want := range []string{"aaaa", "bbbb", "cccc", "z"} {
		if text(row) != want {
			t.Errorf("row %d text = %q, want %q (rows %q)", row, text(row), want, got[:4])
		}
	}
	if !strings.Contains(got[0], "1 │") || !strings.Contains(got[3], "2 │") {
		t.Errorf("first rows of lines should be numbered: %q", got[:4])
	}
	for _, row := range []int{1, 2} {
		if strings.TrimSpace(gutter(row)) != "" {
			t.Errorf("continuation row %d has gutter %q", row, gutter(row))
		}
	}
}

func TestWrapDrawTopSub(t *testing.T) {
	m := wrapModel("aaaa bbbb cccc\nz")
	m.Ed.TopSub = 1
	s := newScreen(t, textWidth6(m), 6)
	Draw(s, m)
	got := lines(s)
	if strings.TrimSpace(got[0]) != "bbbb" || strings.TrimSpace(got[1]) != "cccc" {
		t.Errorf("rows = %q", got[:3])
	}
	if !strings.HasSuffix(got[2], "z") || !strings.Contains(got[2], "2 │") {
		t.Errorf("row 2 = %q", got[2])
	}
}

func TestWrapHit(t *testing.T) {
	m := wrapModel("aaaa bbbb cccc\nz")
	l := Compute(textWidth6(m), 6, m)
	x0, y0 := l.Text.X, l.Text.Y
	cases := []struct {
		x, y int
		want Target
	}{
		{x0 + 2, y0 + 1, Target{Region: InText, Pos: buffer.Pos{Line: 0, Col: 7}}},
		{x0, y0 + 2, Target{Region: InText, Pos: buffer.Pos{Line: 0, Col: 10}}},
		{x0 + 5, y0 + 2, Target{Region: InText, Pos: buffer.Pos{Line: 0, Col: 14}}}, // right of the last row
		{x0 + 5, y0 + 1, Target{Region: InText, Pos: buffer.Pos{Line: 0, Col: 9}}},  // right of a row: before the break
		{x0 + 1, y0 + 3, Target{Region: InText, Pos: buffer.Pos{Line: 1, Col: 1}}},
		{x0 + 1, y0 + 4, Target{Region: InText, Pos: m.Ed.Buf.End()}},
		{x0 - 1, y0 + 2, Target{Region: InGutter, Pos: buffer.Pos{Line: 0}}},
		{x0 - 1, y0 + 3, Target{Region: InGutter, Pos: buffer.Pos{Line: 1}}},
		{x0 - 1, y0 + 4, Target{Region: InGutter, Pos: m.Ed.Buf.End()}},
	}
	for _, tc := range cases {
		if got := Hit(l, m, tc.x, tc.y); got != tc.want {
			t.Errorf("Hit(%d,%d) = %+v, want %+v", tc.x, tc.y, got, tc.want)
		}
	}
	m.Ed.TopSub = 2
	if got := Hit(l, m, x0+1, y0); got.Pos != (buffer.Pos{Line: 0, Col: 11}) {
		t.Errorf("TopSub 2: Hit = %+v", got)
	}
}

func TestWrapCursor(t *testing.T) {
	m := wrapModel("aaaa bbbb cccc")
	s := newScreen(t, textWidth6(m), 6)
	for col, want := range map[int][2]int{0: {0, 0}, 4: {4, 0}, 5: {0, 1}, 7: {2, 1}, 14: {4, 2}} {
		m.Ed.SetCursor(buffer.Pos{Col: col}, false)
		l := Draw(s, m)
		x, y, vis := s.GetCursor()
		if !vis || x != l.Text.X+want[0] || y != l.Text.Y+want[1] {
			t.Errorf("col %d: cursor = (%d,%d,%v), want (%d,%d)", col, x, y, vis, l.Text.X+want[0], l.Text.Y+want[1])
		}
	}
}

func TestWrapSelectionAndMatches(t *testing.T) {
	m := wrapModel("aaaa bbbb\nx")
	m.LineNumbers = false
	s := newScreen(t, 6, 5)
	m.Ed.SetCursor(buffer.Pos{Col: 2}, false)
	m.Ed.SetCursor(buffer.Pos{Line: 1}, true)
	Draw(s, m)
	// row 0 "aaaa ": cols 2-4 selected, no break marker after the row;
	// row 1 "bbbb" selected and the line break after it.
	if got := reversed(s, 0, 0, 6); got != "..RRR." {
		t.Errorf("row 0 = %s", got)
	}
	if got := reversed(s, 1, 0, 6); got != "RRRRR." {
		t.Errorf("row 1 = %s", got)
	}
	m.Ed.ClearSelection()
	m.Matches = []search.Match{{From: buffer.Pos{Col: 3}, To: buffer.Pos{Col: 7}}}
	m.CurrentMatch = -1
	Draw(s, m)
	if got := underlined(s, 0, 0, 6); got != "...UU." {
		t.Errorf("match row 0 = %s", got)
	}
	if got := underlined(s, 1, 0, 6); got != "UU...." {
		t.Errorf("match row 1 = %s", got)
	}
}

func TestWrapTabsMeasuredFromRowStart(t *testing.T) {
	// width 6, tab width 4: "abcde" fills row 0 up to the break before "f";
	// row 1 starts "f\tg": the tab reaches column 4 of the row.
	m := wrapModel("abcde f\tg")
	m.LineNumbers = false
	m.Ed.TabWidth = 4
	s := newScreen(t, 6, 4)
	Draw(s, m)
	if got := lines(s)[1]; got != "f   g" {
		t.Errorf("row 1 = %q", got)
	}
}

func TestWhitespaceGlyphs(t *testing.T) {
	m := model("a b\tc")
	m.LineNumbers = false
	m.ShowWhitespace = true
	m.Ed.TabWidth = 8
	s := newScreen(t, 20, 3)
	Draw(s, m)
	if got := lines(s)[0]; got != "a·b→    c" {
		t.Errorf("row = %q", got)
	}
	cells, _, _ := s.GetContents()
	for _, x := range []int{1, 3} {
		if fg, _, _ := cells[x].Style.Decompose(); fg != tcell.ColorGray {
			t.Errorf("cell %d colour = %v, want gray", x, fg)
		}
	}
	m.ShowWhitespace = false
	Draw(s, m)
	if got := lines(s)[0]; got != "a b     c" {
		t.Errorf("without whitespace: row = %q", got)
	}
}

// goSpans returns a Spans function for text highlighted as Go.
func goSpans(text string) func(int, int) []highlight.Span {
	h := highlight.New("a.go", "")
	h.Set(h.Tokenise(text))
	return h.Line
}

func TestSyntaxColour(t *testing.T) {
	m := model("var x")
	m.LineNumbers = false
	m.Spans = goSpans("var x")
	s := newScreen(t, 20, 3)
	Draw(s, m)
	cells, _, _ := s.GetContents()
	if fg, _, attr := cells[0].Style.Decompose(); fg != tcell.ColorPurple || attr&tcell.AttrReverse != 0 {
		t.Errorf("'v' style = %v %v, want purple", fg, attr)
	}
	m.Ed.SetCursor(buffer.Pos{}, false)
	m.Ed.SetCursor(buffer.Pos{Col: 3}, true)
	Draw(s, m)
	cells, _, _ = s.GetContents()
	if fg, _, attr := cells[0].Style.Decompose(); fg != tcell.ColorDefault || attr&tcell.AttrReverse == 0 {
		t.Errorf("selected 'v' style = %v %v, want reverse", fg, attr)
	}
	m.Ed.ClearSelection()
	m.Matches = []search.Match{{To: buffer.Pos{Col: 3}}}
	m.CurrentMatch = -1
	Draw(s, m)
	cells, _, _ = s.GetContents()
	if fg, _, attr := cells[0].Style.Decompose(); fg != tcell.ColorDefault || attr&tcell.AttrUnderline == 0 {
		t.Errorf("matched 'v' style = %v %v, want plain underline", fg, attr)
	}
}

func TestSyntaxBeatsWhitespace(t *testing.T) {
	m := model(`s := "a b"`)
	m.LineNumbers = false
	m.ShowWhitespace = true
	m.Spans = goSpans(`s := "a b"`)
	s := newScreen(t, 20, 3)
	Draw(s, m)
	cells, _, _ := s.GetContents()
	// the space inside the string is drawn as a dot in the string colour
	if got := string(cells[7].Runes); got != "·" {
		t.Errorf("cell 7 = %q", got)
	}
	if fg, _, _ := cells[7].Style.Decompose(); fg != tcell.ColorGreen {
		t.Errorf("space in string colour = %v, want green", fg)
	}
	if fg, _, _ := cells[1].Style.Decompose(); fg != tcell.ColorGray {
		t.Errorf("plain space colour = %v, want gray", fg)
	}
}

func TestStyleFor(t *testing.T) {
	want := map[highlight.Kind]tcell.Color{
		highlight.Keyword:     tcell.ColorPurple,
		highlight.String:      tcell.ColorGreen,
		highlight.Comment:     tcell.ColorGray,
		highlight.Number:      tcell.ColorOlive,
		highlight.Type:        tcell.ColorTeal,
		highlight.Function:    tcell.ColorBlue,
		highlight.Constant:    tcell.ColorRed,
		highlight.Operator:    tcell.ColorDefault,
		highlight.Punctuation: tcell.ColorDefault,
		highlight.Plain:       tcell.ColorDefault,
	}
	for k, c := range want {
		if fg, bg, _ := StyleFor(k).Decompose(); fg != c || bg != tcell.ColorDefault {
			t.Errorf("StyleFor(%d) = %v on %v, want %v", k, fg, bg, c)
		}
	}
	if _, _, attr := StyleFor(highlight.Heading).Decompose(); attr&tcell.AttrBold == 0 {
		t.Error("Heading should be bold")
	}
	if _, _, attr := StyleFor(highlight.Emphasis).Decompose(); attr&tcell.AttrItalic == 0 {
		t.Error("Emphasis should be italic")
	}
}

// TestLongLineIsFast is Review Focus 5: one 1 MB line must not make drawing
// slow, with wrap on or off. The time limits do not apply under the race
// detector.
func TestLongLineIsFast(t *testing.T) {
	long := strings.Repeat("ab ", 1<<20/3)
	for _, wrap := range []bool{true, false} {
		m := model(long)
		m.SoftWrap = wrap
		if !wrap {
			m.Ed.LeftCol = 500000
		}
		s := newScreen(t, 80, 24)
		start := time.Now()
		Draw(s, m)
		first := time.Since(start)
		start = time.Now()
		for range 20 {
			Draw(s, m)
		}
		twenty := time.Since(start)
		t.Logf("wrap %v: first Draw %v, 20 Draws %v", wrap, first, twenty)
		if first > 200*time.Millisecond && !raceEnabled {
			t.Errorf("wrap %v: first Draw took %v", wrap, first)
		}
		if twenty > 2*time.Second && !raceEnabled {
			t.Errorf("wrap %v: 20 Draws took %v", wrap, twenty)
		}
		got := lines(s)[0]
		if !strings.Contains(got, "ab ab") {
			t.Errorf("wrap %v: row 0 = %q", wrap, got)
		}
	}
}

// TestWrapCursorAtFullRow: a cursor at or past the text width on its visual
// row (a full row, or after a blank hanging past the width) is drawn on the
// row's last cell.
func TestWrapCursorAtFullRow(t *testing.T) {
	cases := []struct {
		text       string
		col        int
		wantX, row int
	}{
		{"aaaaaa", 6, 5, 0},        // x == W
		{"aaaaaa ", 7, 5, 0},       // x == W+1: hanging blank
		{"aaaaa bbbbbb", 12, 5, 1}, // full second row
		{"aaaaa bbbbbb", 6, 0, 1},  // start of the second row
	}
	for _, tc := range cases {
		m := wrapModel(tc.text)
		m.LineNumbers = false
		s := newScreen(t, 6, 5)
		m.Ed.SetCursor(buffer.Pos{Col: tc.col}, false)
		l := Draw(s, m)
		x, y, vis := s.GetCursor()
		if !vis || x != l.Text.X+tc.wantX || y != l.Text.Y+tc.row {
			t.Errorf("%q col %d: cursor = (%d,%d,%v), want (%d,%d)", tc.text, tc.col, x, y, vis, tc.wantX, tc.row)
		}
	}
}
