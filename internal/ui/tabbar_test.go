package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

// rawRow returns screen row y without trimming, skipping the second cell
// of a wide character.
func rawRow(s tcell.SimulationScreen, y int) string {
	cells, w, _ := s.GetContents()
	var sb strings.Builder
	for x := 0; x < w; x++ {
		str := string(cells[y*w+x].Runes)
		sb.WriteString(str)
		if uniseg.StringWidth(str) == 2 {
			x++
		}
	}
	return sb.String()
}

func tabsModel(names ...string) Model {
	m := model("one\ntwo")
	for _, n := range names {
		m.Tabs = append(m.Tabs, TabView{Name: n})
	}
	return m
}

func TestComputeWithTabs(t *testing.T) {
	m := tabsModel("a.txt")
	if l := Compute(40, 10, m); l.Tabs.H != 0 || l.Text.Y != 0 || l.Text.H != 9 {
		t.Errorf("one tab: %+v", l)
	}
	m = tabsModel("a.txt", "b.txt")
	l := Compute(40, 10, m)
	if l.Tabs != (Rect{0, 0, 40, 1}) || l.Text.Y != 1 || l.Text.H != 8 || l.Gutter != (Rect{0, 1, 5, 8}) {
		t.Errorf("two tabs: %+v", l)
	}
	m.Prompt = findPrompt("a")
	if l = Compute(40, 10, m); l.Prompt != (Rect{0, 8, 40, 1}) || l.Text != (Rect{5, 1, 35, 7}) {
		t.Errorf("tabs and prompt: %+v", l)
	}
	m.Prompt = nil
	if l = Compute(40, 2, m); l.Tabs.H != 0 || l.Text.H != 1 {
		t.Errorf("no room for the tab bar: %+v", l)
	}
	if l = Compute(40, 3, m); l.Tabs.H != 1 || l.Text.Y != 1 || l.Text.H != 1 || l.Scroll.Y != 1 {
		t.Errorf("three rows: %+v", l)
	}
}

func TestDrawTabs(t *testing.T) {
	s := newScreen(t, 40, 5)
	m := tabsModel("a.txt", "b.txt")
	m.Tabs[1].Modified = true
	m.ActiveTab = 1
	Draw(s, m)
	if got := rawRow(s, 0); !strings.HasPrefix(got, " a.txt │ b.txt ● ") {
		t.Errorf("tab row = %q", got)
	}
	cells, _, _ := s.GetContents()
	for x, wantRev := range map[int]bool{1: false, 9: true, 15: true, 7: false} {
		_, _, attr := cells[x].Style.Decompose()
		if rev := attr&tcell.AttrReverse != 0; rev != wantRev {
			t.Errorf("cell %d (%q) reverse = %v, want %v", x, string(cells[x].Runes), rev, wantRev)
		}
	}
	if got := lines(s)[1]; !strings.HasPrefix(got, " 1 │ one") {
		t.Errorf("first text row = %q", got)
	}
}

func TestHitTabs(t *testing.T) {
	m := tabsModel("a.txt", "b.txt")
	l := Compute(40, 5, m)
	cases := map[int]Target{
		0:  {Region: InTab, Index: 0},
		6:  {Region: InTab, Index: 0},
		7:  {Region: None}, // the separator
		8:  {Region: InTab, Index: 1},
		14: {Region: InTab, Index: 1},
		20: {Region: None}, // past the last tab
	}
	for x, want := range cases {
		if got := Hit(l, m, x, 0); got != want {
			t.Errorf("Hit(%d, 0) = %+v, want %+v", x, got, want)
		}
	}
	if got := Hit(l, m, 6, 1); got.Region != InText {
		t.Errorf("row 1 = %+v, want text", got)
	}
}

func TestDrawTabsScroll(t *testing.T) {
	var names []string
	for i := 0; i < 10; i++ {
		names = append(names, "f"+string(rune('0'+i))+".txt")
	}
	m := tabsModel(names...)
	for _, active := range []int{0, 5, 9} {
		m.ActiveTab = active
		s := newScreen(t, 30, 5)
		Draw(s, m)
		row := rawRow(s, 0)
		if !strings.Contains(row, " "+names[active]+" ") {
			t.Errorf("active %d: row %q lacks its name", active, row)
		}
		left, right := strings.HasPrefix(row, "‹"), strings.HasSuffix(row, "›")
		if left != (active > 0) || right != (active < 9) {
			t.Errorf("active %d: row %q, indicators ‹ %v › %v", active, row, left, right)
		}
		l := Compute(30, 5, m)
		hit := false
		for x := 0; x < 30; x++ {
			if Hit(l, m, x, 0) == (Target{Region: InTab, Index: active}) {
				hit = true
			}
		}
		if !hit {
			t.Errorf("active %d: no cell hits the active tab", active)
		}
		if got := Hit(l, m, 0, 0); left && got.Region != None {
			t.Errorf("active %d: the ‹ cell hits %+v", active, got)
		}
	}
}

func TestDrawTabsTinySizes(t *testing.T) {
	var names []string
	for i := 0; i < 10; i++ {
		names = append(names, "日本語ファイル.txt")
	}
	m := tabsModel(names...)
	m.ActiveTab = 4
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {5, 2}, {1, 3}, {2, 3}, {5, 3}} {
		s := newScreen(t, sz[0], sz[1])
		l := Draw(s, m)
		for x := 0; x < sz[0]; x++ {
			Hit(l, m, x, 0)
		}
	}
}
