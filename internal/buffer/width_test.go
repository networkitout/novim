package buffer

import (
	"reflect"
	"testing"

	"github.com/rivo/uniseg"
)

func TestGraphemeStep(t *testing.T) {
	s := "ae\u0301\U0001F44D\U0001F3FDb" // 'e'+combining accent, emoji+skin tone
	if NextCol(s, 1) != 4 || NextCol(s, 4) != 12 || PrevCol(s, 12) != 4 {
		t.Fatal(NextCol(s, 1), NextCol(s, 4), PrevCol(s, 12))
	}
	if NextCol(s, len(s)) != len(s) || PrevCol(s, 0) != 0 {
		t.Fatal("ends")
	}
}

func TestDisplayColumns(t *testing.T) {
	if ColToDisplay("\tab", 1, 4) != 4 {
		t.Fatal()
	}
	if ColToDisplay("日本", 3, 4) != 2 {
		t.Fatal()
	}
	if DisplayToCol("日本", 1, 4) != 0 { // middle of a wide cell
		t.Fatal()
	}
	if DisplayToCol("ab", 99, 4) != 2 {
		t.Fatal()
	}
}

func TestWrapLine(t *testing.T) {
	got := WrapLine("aaa bbb ccc", 5, 4) // breaks after a space
	if !reflect.DeepEqual(got, []int{0, 4, 8}) {
		t.Fatal(got)
	}
	if got := WrapLine("abcdefgh", 3, 4); !reflect.DeepEqual(got, []int{0, 3, 6}) { // no space: hard break
		t.Fatal(got)
	}
	if got := WrapLine("", 10, 4); !reflect.DeepEqual(got, []int{0}) {
		t.Fatal(got)
	}
	if len(WrapLine("abc", 0, 4)) != 1 {
		t.Fatal()
	}
}

func TestIsControl(t *testing.T) {
	for _, r := range []rune{0x00, 0x1b, '\r', 0x1f, 0x7f, 0x80, 0x9f} {
		if !IsControl(r) {
			t.Errorf("IsControl(%U) = false", r)
		}
	}
	for _, r := range []rune{'\t', ' ', 'a', 0xa0, '日'} {
		if IsControl(r) {
			t.Errorf("IsControl(%U) = true", r)
		}
	}
}

func TestControlGlyph(t *testing.T) {
	cases := map[rune]rune{
		0x00: 0x2400, 0x1b: 0x241B, '\r': 0x240D, 0x7f: 0x2421, 0x85: 0xFFFD,
		'a': 'a', '\t': '\t',
	}
	for in, want := range cases {
		if got := ControlGlyph(in); got != want {
			t.Errorf("ControlGlyph(%U) = %U, want %U", in, got, want)
		}
	}
}

func TestControlWidth(t *testing.T) {
	if ColToDisplay("a\x1bb", 3, 4) != 3 { // a, ESC, b: one cell each
		t.Fatal()
	}
	if ColToDisplay("\r", 1, 4) != 1 {
		t.Fatal()
	}
	if ColToDisplay("\u0085", 2, 4) != 1 { // C1 control, 2 bytes, one cell
		t.Fatal()
	}
	if DisplayToCol("a\x1bb", 2, 4) != 2 {
		t.Fatal()
	}
	if !reflect.DeepEqual(WrapLine("\x1b\x1b\x1b\x1b", 2, 4), []int{0, 2}) {
		t.Fatal()
	}
	if ColToDisplay("\ta", 1, 4) != 4 { // tab unchanged
		t.Fatal()
	}
}

func TestEmojiWidthsMatchUniseg(t *testing.T) {
	flag := string([]rune{0x1F1EF, 0x1F1F5}) // regional-indicator pair
	heart := string([]rune{0x2764, 0xFE0F})  // emoji presentation sequence
	family := string([]rune{0x1F468, 0x200D, 0x1F469, 0x200D, 0x1F467})
	for _, s := range []string{flag, heart, family, "a", "é", "日"} {
		if got, want := ColToDisplay(s, len(s), 4), uniseg.StringWidth(s); got != want {
			t.Fatalf("%q: got %d want %d", s, got, want)
		}
	}
	if ColToDisplay(flag, len(flag), 4) != 2 || ColToDisplay(heart, len(heart), 4) != 2 {
		t.Fatal()
	}
	if NextCol(flag+"x", 0) != len(flag) { // the flag is one cluster
		t.Fatal()
	}
}

func TestCellWidth(t *testing.T) {
	cases := []struct {
		cluster     string
		x, tabWidth int
		want        int
	}{
		{"\t", 1, 4, 3},
		{"\x1b", 0, 4, 1},
		{"\U0001F1E9\U0001F1EA", 0, 4, 2},
		{"a", 0, 4, 1},
	}
	for _, c := range cases {
		if got := CellWidth(c.cluster, c.x, c.tabWidth); got != c.want {
			t.Errorf("CellWidth(%q, %d, %d) = %d, want %d", c.cluster, c.x, c.tabWidth, got, c.want)
		}
	}
}
