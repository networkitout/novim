package buffer

import (
	"sync"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// NextCol returns the next grapheme boundary after col; len(line) at the end.
func NextCol(line string, col int) int {
	if col >= len(line) {
		return len(line)
	}
	if col < 0 {
		col = 0
	}
	cluster, _, _, _ := uniseg.FirstGraphemeClusterInString(line[col:], -1)
	return col + len(cluster)
}

// PrevCol returns the previous grapheme boundary before col; 0 at the start.
func PrevCol(line string, col int) int {
	if col > len(line) {
		col = len(line)
	}
	prev := 0
	for c := 0; c < col; c = NextCol(line, c) {
		prev = c
	}
	return prev
}

// floorBoundary returns the largest grapheme boundary <= col.
func floorBoundary(line string, col int) int {
	b := 0
	for c := 0; c <= col && c < len(line); c = NextCol(line, c) {
		b = c
	}
	return b
}

// CellWidth is the display width of one cluster starting at display column x:
// a tab reaches the next tab stop (width 1 when tabWidth <= 0), a control
// character is 1, anything else is its uniseg width.
func CellWidth(cluster string, x, tabWidth int) int {
	if cluster == "\t" {
		if tabWidth <= 0 {
			return 1
		}
		return tabWidth - x%tabWidth
	}
	if r, _ := utf8.DecodeRuneInString(cluster); IsControl(r) {
		return 1
	}
	return uniseg.StringWidth(cluster)
}

// IsControl reports whether r is a control character that is displayed as a
// substitute glyph: C0 controls except tab (r < 0x20 && r != '\t'), DEL (0x7f),
// and C1 controls (0x80..0x9f).
func IsControl(r rune) bool {
	return (r < 0x20 && r != '\t') || r == 0x7f || (r >= 0x80 && r <= 0x9f)
}

// ControlGlyph returns the glyph drawn in place of a control character:
// r < 0x20 -> rune(0x2400 + r); 0x7f -> 0x2421; 0x80..0x9f -> 0xFFFD.
// Any rune for which IsControl is false is returned unchanged.
func ControlGlyph(r rune) rune {
	switch {
	case !IsControl(r):
		return r
	case r < 0x20:
		return 0x2400 + r
	case r == 0x7f:
		return 0x2421
	}
	return 0xFFFD
}

// ColToDisplay returns the display column of byte offset col in line.
func ColToDisplay(line string, col, tabWidth int) int {
	x := 0
	for c := 0; c < col && c < len(line); {
		n := NextCol(line, c)
		x += CellWidth(line[c:n], x, tabWidth)
		c = n
	}
	return x
}

// DisplayToCol returns the nearest grapheme boundary at or before display
// column x.
func DisplayToCol(line string, x, tabWidth int) int {
	cur := 0
	for c := 0; c < len(line); {
		n := NextCol(line, c)
		cur += CellWidth(line[c:n], cur, tabWidth)
		if cur > x {
			return c
		}
		c = n
	}
	return len(line)
}

// WrapLine returns the byte column at which each visual row of line starts,
// for a display width; the first entry is always 0. Rows break after a space
// when possible, otherwise at the cluster that would overflow. Trailing
// spaces and tabs may hang past the width. A line longer than LongLine bytes
// is hard-wrapped instead: every row breaks at the cluster that would
// overflow, blanks included, with no search for a space. A width <= 0
// disables wrapping. Tab stops are measured from the start of each visual
// row. Results for long lines are cached, so callers must not modify the
// returned slice.
func WrapLine(line string, width, tabWidth int) []int {
	if width <= 0 {
		return []int{0}
	}
	if len(line) < wrapCacheMin {
		return wrapLine(line, width, tabWidth)
	}
	if rows, ok := wrapCache.get(line, width, tabWidth); ok {
		return rows
	}
	rows := wrapLine(line, width, tabWidth)
	wrapCache.put(line, width, tabWidth, rows)
	return rows
}

func wrapLine(line string, width, tabWidth int) []int {
	rows := []int{0}
	hard := len(line) > LongLine
	start, x, lastBreak := 0, 0, -1
	for c := 0; c < len(line); {
		n := NextCol(line, c)
		cluster := line[c:n]
		blank := !hard && (cluster == " " || cluster == "\t")
		w := CellWidth(cluster, x, tabWidth)
		if !blank && x+w > width && c > start {
			if lastBreak > start {
				start = lastBreak
				x = ColToDisplayFrom(line, start, c, tabWidth)
			} else {
				start, x = c, 0
			}
			rows = append(rows, start)
			lastBreak = -1
			w = CellWidth(cluster, x, tabWidth)
		}
		x += w
		if blank {
			lastBreak = n
		}
		c = n
	}
	return rows
}

// ColToDisplayFrom measures the display width of line[from:to], with tab
// stops counted from from.
func ColToDisplayFrom(line string, from, to, tabWidth int) int {
	return ColToDisplay(line[from:to], to-from, tabWidth)
}

// LongLine is the length in bytes above which WrapLine hard-wraps.
const LongLine = 100000

// wrapCacheMin is the shortest line whose WrapLine result is cached; shorter
// lines are cheap to wrap again.
const wrapCacheMin = 4096

// wrapCacheSize is how many long-line results are kept.
const wrapCacheSize = 8

type wrapEntry struct {
	line            string
	width, tabWidth int
	rows            []int
}

// rowCache holds recent WrapLine results for long lines. An entry is keyed
// on the whole line text, the width and the tab width, so a changed line or
// width can never be served a stale result.
type rowCache struct {
	mu      sync.Mutex
	entries [wrapCacheSize]wrapEntry
	next    int
}

var wrapCache rowCache

func (c *rowCache) get(line string, width, tabWidth int) ([]int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		if e.rows != nil && e.width == width && e.tabWidth == tabWidth && e.line == line {
			return e.rows, true
		}
	}
	return nil, false
}

func (c *rowCache) put(line string, width, tabWidth int, rows []int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[c.next] = wrapEntry{line, width, tabWidth, rows}
	c.next = (c.next + 1) % wrapCacheSize
}
