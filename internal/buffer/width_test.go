package buffer

import (
	"reflect"
	"testing"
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
