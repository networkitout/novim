// Package search finds the occurrences of a literal query in a buffer and
// picks the next or previous one from a position.
package search

import (
	"sort"
	"unicode"
	"unicode/utf8"

	"novim/internal/buffer"
)

// Options controls how a query matches.
type Options struct{ CaseSensitive, WholeWord bool }

// Match is one occurrence of a query: the text from From up to To, both on
// the same line and on grapheme-cluster boundaries.
type Match struct{ From, To buffer.Pos }

// FindAll returns the non-overlapping matches of query in document order.
// A query never matches across lines (one containing a line break matches
// nothing) and an empty query matches nothing. Without CaseSensitive, runes
// are compared after unicode.ToLower, one rune at a time, so offsets always
// refer to the original line even where lower-casing changes the length in
// bytes. A match must start and end on grapheme-cluster boundaries. With
// WholeWord the characters before and after it must not be word characters
// (letters, digits and underscore).
func FindAll(b *buffer.Buffer, query string, o Options) []Match {
	if query == "" {
		return nil
	}
	q := []rune(query)
	if !o.CaseSensitive {
		for i, r := range q {
			q[i] = unicode.ToLower(r)
		}
	}
	var ms []Match
	for li := 0; li < b.LineCount(); li++ {
		ms = findInLine(ms, li, b.Line(li), q, o)
	}
	return ms
}

// findInLine appends the matches of q in line li to ms.
func findInLine(ms []Match, li int, line string, q []rune, o Options) []Match {
	ascii := isASCII(line)
	next := func(c int) int {
		if ascii {
			return c + 1 // every byte of an ASCII line is a cluster: lines hold no "\r\n"
		}
		return buffer.NextCol(line, c)
	}
	prev := -1 // the cluster boundary before c, -1 at the start of the line
	for c := 0; c < len(line); {
		end, ok := matchAt(line, c, q, !o.CaseSensitive)
		if ok && (ascii || onBoundary(line, c, end)) &&
			(!o.WholeWord || (!wordStartsAt(line, prev) && !wordStartsAt(line, end))) {
			ms = append(ms, Match{From: buffer.Pos{Line: li, Col: c}, To: buffer.Pos{Line: li, Col: end}})
			// The cluster before end starts at or after c; for the whole-word
			// check only whether it is a word character matters, and it is
			// found by stepping from c.
			for p := c; p < end; p = next(p) {
				prev = p
			}
			c = end
			continue
		}
		prev, c = c, next(c)
	}
	return ms
}

// matchAt reports whether q matches line at byte offset c and where the
// match ends. With fold, runes of line are lower-cased before comparing.
func matchAt(line string, c int, q []rune, fold bool) (end int, ok bool) {
	for _, want := range q {
		if c >= len(line) {
			return 0, false
		}
		r, n := utf8.DecodeRuneInString(line[c:])
		if fold {
			r = unicode.ToLower(r)
		}
		if r != want {
			return 0, false
		}
		c += n
	}
	return c, true
}

// onBoundary reports whether end is a grapheme boundary of line, given that
// start is one.
func onBoundary(line string, start, end int) bool {
	c := start
	for c < end {
		c = buffer.NextCol(line, c)
	}
	return c == end
}

// wordStartsAt reports whether the cluster at byte offset c is a word
// character: a letter, digit or underscore (the editor's definition). An
// offset outside the line is not.
func wordStartsAt(line string, c int) bool {
	if c < 0 || c >= len(line) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(line[c:])
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Next returns the index of the first match starting at or after from,
// wrapping to the first match; -1 when there are none.
func Next(ms []Match, from buffer.Pos) int {
	if len(ms) == 0 {
		return -1
	}
	i := sort.Search(len(ms), func(i int) bool { return !ms[i].From.Less(from) })
	if i == len(ms) {
		return 0
	}
	return i
}

// Prev returns the index of the last match starting before from, wrapping to
// the last match; -1 when there are none.
func Prev(ms []Match, from buffer.Pos) int {
	if len(ms) == 0 {
		return -1
	}
	i := sort.Search(len(ms), func(i int) bool { return !ms[i].From.Less(from) })
	if i == 0 {
		return len(ms) - 1
	}
	return i - 1
}
