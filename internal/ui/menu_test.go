package ui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

var menuTitles = []string{"File", "Edit", "Search", "View", "Help"}

// menuModel is model("") with the menu bar, the menu open showing items.
func menuModel(open, focus int, items ...MenuItemView) Model {
	m := model("")
	m.Menu = MenuView{Titles: menuTitles, Open: open, Items: items, Focus: focus}
	return m
}

func bold(s tcell.SimulationScreen, x, y int) bool {
	cells, w, _ := s.GetContents()
	_, _, attr := cells[y*w+x].Style.Decompose()
	return attr&tcell.AttrBold != 0
}

func TestComputeMenuRow(t *testing.T) {
	m := menuModel(-1, 0)
	if l := Compute(80, 4, m); l.Menu != (Rect{0, 0, 80, 1}) || l.Text.Y != 1 || l.Text.H != 2 {
		t.Errorf("h=4: %+v", l)
	}
	if l := Compute(80, 3, m); l.Menu.H != 0 || l.Text.Y != 0 {
		t.Errorf("h=3: %+v", l)
	}
	m.Tabs = []TabView{{Name: "a"}, {Name: "b"}}
	if l := Compute(80, 6, m); l.Menu.Y != 0 || l.Tabs != (Rect{0, 1, 80, 1}) || l.Text.Y != 2 || l.Text.H != 3 {
		t.Errorf("with tabs: %+v", l)
	}
	if l := Compute(80, 6, model("")); l.Menu.H != 0 {
		t.Errorf("without titles: %+v", l)
	}
}

func TestDrawMenuBar(t *testing.T) {
	s := newScreen(t, 80, 6)
	Draw(s, menuModel(-1, 0))
	row := rawRow(s, 0)
	if want := " File  Edit  Search  View  Help"; !strings.HasPrefix(row, want) {
		t.Errorf("row 0 = %q", row)
	}
	if !strings.HasSuffix(row, "novim ") {
		t.Errorf("row 0 = %q, want novim and a margin at the end", row)
	}
	if got := reversed(s, 0, 0, 80); got != strings.Repeat("R", 80) {
		t.Errorf("reverse = %s", got)
	}

	s = newScreen(t, 38, 6) // no room for the name at the right
	Draw(s, menuModel(-1, 0))
	if got := lines(s)[0]; got != " File  Edit  Search  View  Help" {
		t.Errorf("38 wide: row 0 = %q", got)
	}

	s = newScreen(t, 30, 6)
	m := menuModel(-1, 0)
	m.Menu.Titles = []string{"≡"}
	Draw(s, m)
	if got := lines(s)[0]; got != " ≡" {
		t.Errorf("collapsed: row 0 = %q", got)
	}
}

func TestDrawOpenTitle(t *testing.T) {
	s := newScreen(t, 80, 6)
	Draw(s, menuModel(1, 0, MenuItemView{Title: "Undo", Keys: "Ctrl+Z"}))
	// " File  Edit": the open title and a cell either side in normal video
	if got := reversed(s, 0, 0, 13); got != "RRRRRR......R" {
		t.Errorf("reverse = %s", got)
	}
}

func TestDrawDropdown(t *testing.T) {
	s := newScreen(t, 80, 8)
	items := []MenuItemView{
		{Title: "New", Keys: "Ctrl+N"},
		{Title: "Save as…", Keys: "Alt+S"},
		{},
		{Title: "Line numbers", Checkable: true, Checked: true},
		{Title: "Soft wrap", Checkable: true},
	}
	m := menuModel(0, 1, items...)
	l := Draw(s, m)
	// widest title "✓ Line numbers" (14), two spaces, widest keys (6), a
	// cell of padding either side
	if l.Dropdown != (Rect{0, 1, 24, 5}) {
		t.Fatalf("dropdown = %+v", l.Dropdown)
	}
	want := []string{
		" New             Ctrl+N",
		" Save as…         Alt+S",
		" ──────────────────────",
		" ✓ Line numbers",
		"   Soft wrap",
	}
	if got := lines(s)[1:6]; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if got := reversed(s, 1, 0, 25); got != strings.Repeat("R", 24)+"." {
		t.Errorf("item row reverse = %s", got)
	}
	if got := reversed(s, 2, 0, 24); got != strings.Repeat(".", 24) || !bold(s, 1, 2) {
		t.Errorf("focused row reverse = %s, bold %v", got, bold(s, 1, 2))
	}
	if _, _, vis := s.GetCursor(); vis {
		t.Error("cursor shown with a menu open")
	}
}

func TestDropdownUnderTitleAndClamped(t *testing.T) {
	item := MenuItemView{Title: "Keyboard shortcuts", Keys: "F1"}
	l := Compute(80, 8, menuModel(2, 0, item)) // Search starts at column 13
	if l.Dropdown != (Rect{12, 1, 24, 1}) {
		t.Errorf("Search dropdown = %+v", l.Dropdown)
	}
	l = Compute(40, 8, menuModel(4, 0, item)) // Help starts at column 27
	if l.Dropdown != (Rect{16, 1, 24, 1}) {
		t.Errorf("clamped dropdown = %+v", l.Dropdown)
	}
	l = Compute(10, 8, menuModel(0, 0, item))
	if l.Dropdown != (Rect{0, 1, 10, 1}) {
		t.Errorf("narrow screen dropdown = %+v", l.Dropdown)
	}
	if l := Compute(80, 8, menuModel(-1, 0, item)); l.Dropdown.H != 0 {
		t.Errorf("closed menu dropdown = %+v", l.Dropdown)
	}
}

func TestDropdownTooTall(t *testing.T) {
	var items []MenuItemView
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		items = append(items, MenuItemView{Title: n})
	}
	m := menuModel(0, 4, items...)
	m.LineNumbers = false
	s := newScreen(t, 20, 5) // rows 1-3 are free
	l := Draw(s, m)
	if l.Dropdown.H != 3 {
		t.Fatalf("dropdown = %+v", l.Dropdown)
	}
	if got := lines(s)[1:4]; !reflect.DeepEqual(got, []string{" c", " d", " e"}) {
		t.Errorf("rows = %q", got)
	}
	if got := Hit(l, m, 1, 1); got != (Target{Region: InMenuItem, Index: 2}) {
		t.Errorf("Hit = %+v", got)
	}
}

func TestHitMenu(t *testing.T) {
	m := menuModel(0, 0, MenuItemView{Title: "New", Keys: "Ctrl+N"}, MenuItemView{Title: "Open…", Keys: "Ctrl+O"})
	l := Compute(80, 8, m)
	cases := []struct {
		x, y int
		want Target
	}{
		{0, 0, Target{Region: InMenu, Index: 0}},
		{4, 0, Target{Region: InMenu, Index: 0}},
		{5, 0, Target{Region: InMenu, Index: 0}},
		{6, 0, Target{Region: InMenu, Index: 1}},
		{13, 0, Target{Region: InMenu, Index: 2}},
		{31, 0, Target{Region: InMenu, Index: 4}},
		{33, 0, Target{Region: InMenu, Index: -1}},
		{1, 1, Target{Region: InMenuItem, Index: 0}},
		{14, 2, Target{Region: InMenuItem, Index: 1}},
	}
	for _, tc := range cases {
		if got := Hit(l, m, tc.x, tc.y); got != tc.want {
			t.Errorf("Hit(%d,%d) = %+v, want %+v", tc.x, tc.y, got, tc.want)
		}
	}
	if got := Hit(l, m, 40, 1); got.Region != InText {
		t.Errorf("right of the dropdown: %+v", got)
	}
}

func TestDrawHelp(t *testing.T) {
	m := model("text")
	m.Menu = MenuView{Titles: menuTitles, Open: -1}
	m.Help = &HelpView{Lines: []string{"File", "  Save    Ctrl+S", "one two three four"}}
	s := newScreen(t, 10, 3)
	Draw(s, m)
	if got := lines(s); !reflect.DeepEqual(got, []string{"File", "  Save", "Ctrl+S"}) {
		t.Errorf("rows = %q", got)
	}
	if _, _, vis := s.GetCursor(); vis {
		t.Error("cursor shown on the help screen")
	}
	if got := HelpMaxScroll(10, 3, m.Help); got != 2 { // 5 rows in all
		t.Errorf("HelpMaxScroll = %d", got)
	}
	m.Help.Scroll = 99 // clamped
	Draw(s, m)
	if got := lines(s); !reflect.DeepEqual(got, []string{"Ctrl+S", "one two", "three four"}) {
		t.Errorf("scrolled rows = %q", got)
	}
	if got := HelpMaxScroll(80, 10, m.Help); got != 0 {
		t.Errorf("HelpMaxScroll when it fits = %d", got)
	}
	for _, size := range [][2]int{{1, 1}, {2, 1}, {1, 5}} {
		s := newScreen(t, size[0], size[1])
		Draw(s, m) // must not panic
		_ = HelpMaxScroll(size[0], size[1], m.Help)
	}
}
