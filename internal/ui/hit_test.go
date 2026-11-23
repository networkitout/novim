package ui

import (
	"strings"
	"testing"

	"github.com/networkitout/novim/internal/buffer"
)

func TestHitText(t *testing.T) {
	m := model("hello\n\tab")
	l := Compute(40, 6, m)
	gw := l.Gutter.W
	if gw != 5 {
		t.Fatalf("gutter width = %d, want 5", gw)
	}
	cases := []struct {
		x, y int
		want Target
	}{
		{gw - 1, 0, Target{Region: InGutter, Pos: buffer.Pos{Line: 0}}},
		{gw, 0, Target{Region: InText, Pos: buffer.Pos{Line: 0, Col: 0}}},
		{gw + 2, 0, Target{Region: InText, Pos: buffer.Pos{Line: 0, Col: 2}}},
		{gw + 1, 1, Target{Region: InText, Pos: buffer.Pos{Line: 1, Col: 0}}}, // inside the tab
		{gw + 4, 1, Target{Region: InText, Pos: buffer.Pos{Line: 1, Col: 1}}}, // "a" after the tab
		{gw + 30, 0, Target{Region: InText, Pos: buffer.Pos{Line: 0, Col: 5}}},
		{gw + 2, 4, Target{Region: InText, Pos: m.Ed.Buf.End()}},
		{gw - 1, 4, Target{Region: InGutter, Pos: m.Ed.Buf.End()}},
		{3, 5, Target{Region: InStatus}},
		{-1, 0, Target{Region: None}},
		{40, 0, Target{Region: None}},
	}
	for _, tc := range cases {
		if got := Hit(l, m, tc.x, tc.y); got != tc.want {
			t.Errorf("Hit(%d,%d) = %+v, want %+v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestHitScrolled(t *testing.T) {
	m := model("zero\none\ntwo\nthree three")
	m.LineNumbers = false
	m.Ed.TopLine, m.Ed.LeftCol = 2, 3
	l := Compute(20, 4, m)
	if got := Hit(l, m, 0, 1); got.Pos != (buffer.Pos{Line: 3, Col: 3}) {
		t.Errorf("Hit = %+v", got)
	}
}

func TestHitWide(t *testing.T) {
	m := model("a日b")
	m.LineNumbers = false
	l := Compute(20, 3, m)
	for x, want := range []int{0, 1, 1, 4, 5} { // a, 日 left, 日 right, b, past end
		if got := Hit(l, m, x, 0); got.Region != InText || got.Pos != (buffer.Pos{Col: want}) {
			t.Errorf("Hit(%d,0) = %+v, want col %d", x, got, want)
		}
	}
}

func TestComputeScrollbar(t *testing.T) {
	m := model(strings.Repeat("x\n", 99)) // 100 lines
	m.LineNumbers = false
	l := Compute(30, 11, m)
	if l.Scroll != (Rect{29, 0, 1, 10}) || l.Text != (Rect{0, 0, 29, 10}) {
		t.Errorf("layout = %+v", l)
	}
	if l = Compute(9, 11, m); l.Scroll.W != 0 || l.Text.W != 9 {
		t.Errorf("narrow text area should have no scrollbar: %+v", l)
	}
	short := model("a\nb")
	if l = Compute(30, 11, short); l.Scroll.W != 0 || l.Text.W != 30-l.Gutter.W {
		t.Errorf("everything fits: %+v", l)
	}
	if got := Hit(Compute(30, 11, m), m, 29, 4); got.Region != InScroll {
		t.Errorf("Hit on scrollbar = %+v", got)
	}
}

// scrollColumn returns the runes drawn in column x of the text rows.
func scrollColumn(t *testing.T, m Model, w, h int) string {
	t.Helper()
	s := newScreen(t, w, h)
	l := Draw(s, m)
	cells, sw, _ := s.GetContents()
	var sb strings.Builder
	for y := 0; y < l.Scroll.H; y++ {
		sb.WriteString(string(cells[y*sw+l.Scroll.X].Runes))
	}
	return sb.String()
}

func TestScrollbarThumb(t *testing.T) {
	m := model(strings.Repeat("x\n", 99)) // 100 lines, 10 text rows
	if got := scrollColumn(t, m, 40, 11); got != "█"+strings.Repeat("░", 9) {
		t.Errorf("TopLine 0: column = %q", got)
	}
	m.Ed.TopLine = 90
	if got := scrollColumn(t, m, 40, 11); got != strings.Repeat("░", 9)+"█" {
		t.Errorf("TopLine 90: column = %q", got)
	}
	m.Ed.TopLine = 45
	if got := scrollColumn(t, m, 40, 11); got != strings.Repeat("░", 4)+"█"+strings.Repeat("░", 5) {
		t.Errorf("TopLine 45: column = %q", got)
	}
	m.Ed.TopLine = 99 // scrolled past the last full page
	if got := scrollColumn(t, m, 40, 11); got != strings.Repeat("░", 9)+"█" {
		t.Errorf("TopLine 99: column = %q", got)
	}
	m = model(strings.Repeat("x\n", 19)) // 20 lines: thumb of 5
	if got := scrollColumn(t, m, 40, 11); got != strings.Repeat("█", 5)+strings.Repeat("░", 5) {
		t.Errorf("20 lines: column = %q", got)
	}
}

func TestScrollTopAt(t *testing.T) {
	m := model(strings.Repeat("x\n", 99)) // 100 lines, 10 text rows: TopLine 0..90
	l := Compute(40, 11, m)
	for y, want := range map[int]int{0: 0, 9: 90, 3: 30, -5: 0, 20: 90} {
		if got := ScrollTopAt(l, m, y); got != want {
			t.Errorf("ScrollTopAt(%d) = %d, want %d", y, got, want)
		}
	}
	if got := ScrollTopAt(Compute(40, 11, model("a")), model("a"), 3); got != 0 {
		t.Errorf("no scrollbar: %d", got)
	}
}
