package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/search"
)

func findPrompt(query string) *PromptView {
	return &PromptView{
		Label:   "Find",
		Fields:  []FieldView{{Label: "Find", Text: query, Cursor: len(query)}},
		Info:    "2 of 5",
		Toggles: []ToggleView{{"Aa", true}, {"Word", false}},
		Hint:    "Enter=next  Esc",
	}
}

func TestComputeWithPrompt(t *testing.T) {
	m := model("x")
	m.Prompt = findPrompt("a")
	l := Compute(40, 10, m)
	if l.Prompt != (Rect{0, 8, 40, 1}) || l.Text.H != 8 || l.Gutter.H != 8 || l.Status != (Rect{0, 9, 40, 1}) {
		t.Errorf("find layout = %+v", l)
	}
	m.Prompt.Fields = append(m.Prompt.Fields, FieldView{Label: "Replace"})
	if l = Compute(40, 10, m); l.Prompt != (Rect{0, 7, 40, 2}) || l.Text.H != 7 {
		t.Errorf("replace layout = %+v", l)
	}
	if l = Compute(40, 2, m); l.Prompt != (Rect{0, 0, 40, 1}) || l.Text.H != 0 || l.Status.Y != 1 {
		t.Errorf("two rows = %+v", l)
	}
	if l = Compute(40, 1, m); l.Prompt != (Rect{0, 0, 40, 1}) || l.Text.H != 0 || l.Status.H != 0 {
		t.Errorf("one row = %+v", l)
	}
}

func TestDrawPrompt(t *testing.T) {
	s := newScreen(t, 60, 5)
	m := model("listen here")
	m.Prompt = findPrompt("listen")
	l := Draw(s, m)
	row := lines(s)[l.Prompt.Y]
	if !strings.HasPrefix(row, " Find: listen") {
		t.Errorf("row = %q", row)
	}
	for _, want := range []string{"2 of 5", "[Aa]", "[Word]", "Enter=next  Esc"} {
		if !strings.Contains(row, want) {
			t.Errorf("row %q lacks %q", row, want)
		}
	}
	if !strings.HasSuffix(row, "Esc") || len(row) != 59 {
		t.Errorf("right part not right-aligned with a one-cell margin: %q", row)
	}
	on := strings.Index(row, "[Aa]")
	off := strings.Index(row, "[Word]")
	if got := reversed(s, l.Prompt.Y, on, on+4); got != "RRRR" {
		t.Errorf("on toggle = %s", got)
	}
	if got := reversed(s, l.Prompt.Y, off, off+6); got != "......" {
		t.Errorf("off toggle = %s", got)
	}
	x, y, visible := s.GetCursor()
	if !visible || y != l.Prompt.Y || x != len(" Find: listen") {
		t.Errorf("cursor at %d,%d visible %v", x, y, visible)
	}
}

func TestDrawPromptTwoFields(t *testing.T) {
	s := newScreen(t, 40, 5)
	m := model("x")
	m.Prompt = &PromptView{
		Label: "Replace",
		Fields: []FieldView{
			{Label: "Find", Text: "a"},
			{Label: "Replace", Text: "bb", Cursor: 1},
		},
		Focus: 1,
	}
	l := Draw(s, m)
	rows := lines(s)
	if rows[l.Prompt.Y] != " Find:    a" || rows[l.Prompt.Y+1] != " Replace: bb" {
		t.Errorf("rows = %q / %q", rows[l.Prompt.Y], rows[l.Prompt.Y+1])
	}
	x, y, _ := s.GetCursor()
	if y != l.Prompt.Y+1 || x != len(" Replace: b") {
		t.Errorf("cursor at %d,%d", x, y)
	}
}

func TestDrawPromptDropsRightPartWhenNarrow(t *testing.T) {
	s := newScreen(t, 30, 3)
	m := model("x")
	m.Prompt = findPrompt("abc")
	l := Draw(s, m)
	row := lines(s)[l.Prompt.Y]
	if !strings.Contains(row, "2 of 5") || strings.Contains(row, "Esc") || strings.Contains(row, "[Aa]") {
		t.Errorf("row = %q", row)
	}
	// The info stays while the field keeps a few cells; then it goes too.
	m.Prompt.Info = "Enter a line number"
	s = newScreen(t, 34, 3)
	l = Draw(s, m)
	if row := lines(s)[l.Prompt.Y]; !strings.HasSuffix(row, "Enter a line number") {
		t.Errorf("info dropped too early: %q", row)
	}
	s = newScreen(t, 30, 3)
	l = Draw(s, m)
	if row := lines(s)[l.Prompt.Y]; strings.Contains(row, "Enter") {
		t.Errorf("info kept without room: %q", row)
	}
}

func TestDrawPromptScrollsField(t *testing.T) {
	s := newScreen(t, 20, 3)
	m := model("x")
	text := "0123456789abcdefghij世界"
	m.Prompt = &PromptView{Label: "Find", Fields: []FieldView{{Text: text, Cursor: len(text)}}}
	l := Draw(s, m)
	row := lines(s)[l.Prompt.Y]
	if !strings.HasSuffix(row, "世界") || !strings.HasPrefix(row, " Find: ") {
		t.Errorf("row = %q", row)
	}
	x, _, visible := s.GetCursor()
	if !visible || x >= 20 {
		t.Errorf("cursor x = %d visible %v", x, visible)
	}
	m.Prompt.Fields[0].Cursor = 0
	Draw(s, m)
	if row := lines(s)[l.Prompt.Y]; !strings.HasPrefix(row, " Find: 0123") {
		t.Errorf("row with cursor at start = %q", row)
	}
}

func TestDrawPromptSelectedField(t *testing.T) {
	s := newScreen(t, 30, 3)
	m := model("x")
	m.Prompt = &PromptView{Label: "Find", Fields: []FieldView{{Text: "abc", Cursor: 3, Selected: true}}}
	l := Draw(s, m)
	if got := reversed(s, l.Prompt.Y, 7, 11); got != "RRR." {
		t.Errorf("selected field = %s", got)
	}
}

func TestDrawPromptTinySizes(t *testing.T) {
	for _, sz := range [][2]int{{1, 1}, {5, 1}, {20, 1}, {20, 2}, {3, 3}} {
		s := newScreen(t, sz[0], sz[1])
		m := model("hello")
		m.Prompt = findPrompt("hello")
		m.Prompt.Fields = append(m.Prompt.Fields, FieldView{Label: "Replace", Text: "x"})
		m.Prompt.Focus = 1
		Draw(s, m)
	}
}

func TestHitPrompt(t *testing.T) {
	s := newScreen(t, 60, 5)
	m := model("x")
	m.Prompt = findPrompt("q")
	m.Prompt.Fields = append(m.Prompt.Fields, FieldView{Label: "Replace"})
	l := Draw(s, m)
	row := lines(s)[l.Prompt.Y]
	on, off := strings.Index(row, "[Aa]"), strings.Index(row, "[Word]")
	cases := []struct {
		x, y int
		want Target
	}{
		{on, l.Prompt.Y, Target{Region: InToggle, Index: 0}},
		{on + 3, l.Prompt.Y, Target{Region: InToggle, Index: 0}},
		{off + 5, l.Prompt.Y, Target{Region: InToggle, Index: 1}},
		{on + 4, l.Prompt.Y, Target{Region: InPrompt, Index: 0}},
		{2, l.Prompt.Y + 1, Target{Region: InPrompt, Index: 1}},
	}
	for _, tc := range cases {
		if got := Hit(l, m, tc.x, tc.y); got != tc.want {
			t.Errorf("Hit(%d,%d) = %+v, want %+v", tc.x, tc.y, got, tc.want)
		}
	}
}

// underlined marks each cell of row y from x0 to x1 with U when underlined.
func underlined(s tcell.SimulationScreen, y, x0, x1 int) string {
	cells, w, _ := s.GetContents()
	var sb strings.Builder
	for x := x0; x < x1; x++ {
		if _, _, attr := cells[y*w+x].Style.Decompose(); attr&tcell.AttrUnderline != 0 {
			sb.WriteByte('U')
		} else {
			sb.WriteByte('.')
		}
	}
	return sb.String()
}

func TestDrawMatches(t *testing.T) {
	s := newScreen(t, 20, 4)
	m := model("ab ab\n\tab\nab")
	m.LineNumbers = false
	mt := func(l, c int) search.Match {
		return search.Match{From: buffer.Pos{Line: l, Col: c}, To: buffer.Pos{Line: l, Col: c + 2}}
	}
	m.Matches = []search.Match{mt(0, 0), mt(0, 3), mt(1, 1), mt(2, 0)}
	m.CurrentMatch = 1
	m.Ed.TopLine = 1 // line 0 is scrolled away
	Draw(s, m)
	if got := underlined(s, 0, 0, 7); got != "....UU." {
		t.Errorf("row 0 (line 1) = %s", got)
	}
	if got := underlined(s, 1, 0, 3); got != "UU." {
		t.Errorf("row 1 (line 2) = %s", got)
	}
	m.Ed.TopLine = 0
	Draw(s, m)
	if got := underlined(s, 0, 0, 6); got != "UU...." {
		t.Errorf("current match should not be underlined: %s", got)
	}
}

func saveDialog(focus int) *DialogView {
	return &DialogView{Message: "Save changes to a.txt?", Buttons: []string{"Save", "Don't save", "Cancel"}, Focus: focus}
}

func TestComputeWithDialog(t *testing.T) {
	m := model("x")
	m.Dialog = saveDialog(0)
	if l := Compute(40, 10, m); l.Prompt != (Rect{0, 8, 40, 1}) || l.Text.H != 8 {
		t.Errorf("dialog layout = %+v", l)
	}
	m.Prompt = findPrompt("a") // hidden behind the dialog
	m.Prompt.Fields = append(m.Prompt.Fields, FieldView{Label: "Replace"})
	if l := Compute(40, 10, m); l.Prompt != (Rect{0, 8, 40, 1}) {
		t.Errorf("dialog over a prompt = %+v", l)
	}
}

func TestDrawDialog(t *testing.T) {
	s := newScreen(t, 70, 5)
	m := model("x")
	m.Dialog = saveDialog(1)
	m.Prompt = findPrompt("hidden")
	l := Draw(s, m)
	row := lines(s)[l.Prompt.Y]
	if row != " Save changes to a.txt?  [ Save ]  [ Don't save ]  [ Cancel ]" {
		t.Errorf("row = %q", row)
	}
	x := strings.Index(row, "[ Don't save ]")
	if got := reversed(s, l.Prompt.Y, x-1, x+15); got != "."+strings.Repeat("R", 14)+"." {
		t.Errorf("focused button = %s", got)
	}
	if got := reversed(s, l.Prompt.Y, 0, x-2); strings.Contains(got, "R") {
		t.Errorf("message or Save reversed: %s", got)
	}
	if _, _, visible := s.GetCursor(); visible {
		t.Error("cursor shown with a dialog open")
	}
}

func TestDrawDialogTruncatesMessageFirst(t *testing.T) {
	s := newScreen(t, 50, 5)
	m := model("x")
	m.Dialog = saveDialog(0)
	l := Draw(s, m)
	if row := lines(s)[l.Prompt.Y]; row != " Save chang…  [ Save ]  [ Don't save ]  [ Cancel ]" {
		t.Errorf("row = %q", row)
	}
	s = newScreen(t, 30, 5)
	l = Draw(s, m)
	if row := lines(s)[l.Prompt.Y]; !strings.HasPrefix(row, " [ Save ]  [ Don't save ]") {
		t.Errorf("narrow row = %q", row)
	}
	for _, sz := range [][2]int{{1, 1}, {5, 1}, {20, 2}, {3, 3}} {
		Draw(newScreen(t, sz[0], sz[1]), m)
	}
}

func TestHitDialog(t *testing.T) {
	s := newScreen(t, 70, 5)
	m := model("x")
	m.Dialog = saveDialog(0)
	l := Draw(s, m)
	row := lines(s)[l.Prompt.Y]
	save, dont, cancel := strings.Index(row, "[ Save ]"), strings.Index(row, "[ Don't"), strings.Index(row, "[ Cancel ]")
	cases := []struct {
		x    int
		want Target
	}{
		{save, Target{Region: InButton, Index: 0}},
		{save + 7, Target{Region: InButton, Index: 0}},
		{save + 8, Target{Region: None}},
		{dont + 3, Target{Region: InButton, Index: 1}},
		{cancel + 9, Target{Region: InButton, Index: 2}},
		{cancel + 10, Target{Region: None}},
		{3, Target{Region: None}},
	}
	for _, tc := range cases {
		if got := Hit(l, m, tc.x, l.Prompt.Y); got != tc.want {
			t.Errorf("Hit(%d) = %+v, want %+v", tc.x, got, tc.want)
		}
	}
}
