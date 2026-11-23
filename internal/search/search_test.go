package search

import (
	"reflect"
	"testing"

	"github.com/networkitout/novim/internal/buffer"
)

func m(line, from, to int) Match {
	return Match{From: buffer.Pos{Line: line, Col: from}, To: buffer.Pos{Line: line, Col: to}}
}

func find(text, query string, o Options) []Match {
	return FindAll(buffer.FromString(text), query, o)
}

func TestFindAllBasic(t *testing.T) {
	got := find("foo Foo foo", "foo", Options{})
	if want := []Match{m(0, 0, 3), m(0, 4, 7), m(0, 8, 11)}; !reflect.DeepEqual(got, want) {
		t.Errorf("insensitive = %v, want %v", got, want)
	}
	got = find("foo Foo foo", "Foo", Options{CaseSensitive: true})
	if want := []Match{m(0, 4, 7)}; !reflect.DeepEqual(got, want) {
		t.Errorf("sensitive = %v, want %v", got, want)
	}
}

func TestFindAllMultiLine(t *testing.T) {
	got := find("ab\nxab\n\nab", "ab", Options{})
	want := []Match{m(0, 0, 2), m(1, 1, 3), m(3, 0, 2)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := find("ab\ncd", "b\nc", Options{}); got != nil {
		t.Errorf("a query matched across lines: %v", got)
	}
}

func TestFindWholeWord(t *testing.T) {
	got := find("cat concat cat_x cat", "cat", Options{WholeWord: true})
	if want := []Match{m(0, 0, 3), m(0, 17, 20)}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// Punctuation and line edges are not word characters; letters beyond ASCII are.
	got = find("(cat) écat caté", "cat", Options{WholeWord: true})
	if want := []Match{m(0, 1, 4)}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindNonOverlapping(t *testing.T) {
	got := find("aaaa", "aa", Options{})
	if want := []Match{m(0, 0, 2), m(0, 2, 4)}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	got = find("aaa", "aa", Options{})
	if want := []Match{m(0, 0, 2)}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindEmptyQuery(t *testing.T) {
	if got := find("abc", "", Options{}); got != nil {
		t.Errorf("got %v, want nil", got)
	}
	if got := find("abc", "x", Options{}); got != nil {
		t.Errorf("no match: got %v, want nil", got)
	}
}

// isBoundary reports whether col is a grapheme boundary of line.
func isBoundary(line string, col int) bool {
	c := 0
	for c < col {
		c = buffer.NextCol(line, c)
	}
	return c == col
}

func TestFindUnicodeFold(t *testing.T) {
	text := "İstanbul istanbul"
	b := buffer.FromString(text)
	for _, q := range []string{"istanbul", "İSTANBUL", "ISTANBUL"} {
		got := FindAll(b, q, Options{})
		if len(got) != 2 {
			t.Fatalf("%q: got %v, want 2 matches", q, got)
		}
		for _, mt := range got {
			if !isBoundary(text, mt.From.Col) || !isBoundary(text, mt.To.Col) {
				t.Errorf("%q: match %v is not on grapheme boundaries", q, mt)
			}
		}
		if want := []Match{m(0, 0, len("İstanbul")), m(0, len("İstanbul "), len(text))}; !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", q, got, want)
		}
	}
	if got := FindAll(b, "istanbul", Options{CaseSensitive: true}); !reflect.DeepEqual(got, []Match{m(0, 10, 18)}) {
		t.Errorf("sensitive: got %v", got)
	}
}

func TestFindRespectsClusters(t *testing.T) {
	// "e" followed by a combining acute accent is one cluster: "e" alone
	// does not match inside it, but the whole cluster does.
	text := "é e"
	if got := find(text, "e", Options{}); !reflect.DeepEqual(got, []Match{m(0, 4, 5)}) {
		t.Errorf("got %v", got)
	}
	if got := find(text, "é", Options{}); !reflect.DeepEqual(got, []Match{m(0, 0, 3)}) {
		t.Errorf("got %v", got)
	}
}

func TestNextPrevWrap(t *testing.T) {
	ms := []Match{m(0, 2, 3), m(1, 0, 1), m(1, 5, 6)}
	p := func(l, c int) buffer.Pos { return buffer.Pos{Line: l, Col: c} }
	for _, tc := range []struct {
		from       buffer.Pos
		next, prev int
	}{
		{p(0, 0), 0, 2},
		{p(0, 2), 0, 2},
		{p(0, 3), 1, 0},
		{p(1, 0), 1, 0},
		{p(1, 1), 2, 1},
		{p(1, 5), 2, 1},
		{p(1, 6), 0, 2},
		{p(5, 0), 0, 2},
	} {
		if got := Next(ms, tc.from); got != tc.next {
			t.Errorf("Next(%v) = %d, want %d", tc.from, got, tc.next)
		}
		if got := Prev(ms, tc.from); got != tc.prev {
			t.Errorf("Prev(%v) = %d, want %d", tc.from, got, tc.prev)
		}
	}
	if Next(nil, p(0, 0)) != -1 || Prev(nil, p(0, 0)) != -1 {
		t.Error("empty list should give -1")
	}
}
