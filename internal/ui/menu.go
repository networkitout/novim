package ui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/networkitout/novim/internal/buffer"
)

// MenuItemView is one item of the open menu. An item with an empty Title is
// a separator line.
type MenuItemView struct {
	Title, Keys        string // Keys is the first key bound to the item's command, "" for none
	Checked, Checkable bool
}

// MenuView is the menu bar as Draw shows it. The bar is drawn only when
// Titles is not empty.
type MenuView struct {
	Titles []string       // "File", "Edit", "Search", "View", "Help", or just MenuCollapsed
	Open   int            // index in Titles of the open menu, -1 when closed
	Items  []MenuItemView // items of the open menu
	Focus  int            // index in Items of the focused item
}

// HelpView is the full-screen keyboard shortcut help. Scroll is the first
// screen row shown, counted after wrapping the lines to the screen width.
type HelpView struct {
	Lines  []string
	Scroll int
}

const (
	// MenuCollapseWidth is the narrowest screen that shows every menu
	// title; a narrower one shows only MenuCollapsed.
	MenuCollapseWidth = 40
	// MenuCollapsed is the single title of the collapsed menu bar.
	MenuCollapsed = "≡"

	minMenuRows = 4       // a shorter screen has no menu bar
	menuGap     = 2       // cells between titles, and at least between an item's title and keys
	menuBrand   = "novim" // right-aligned on the bar when there is room
)

// glyphMenuSep fills a separator item.
const glyphMenuSep = "─"

var (
	styleMenuBar   = tcell.StyleDefault.Reverse(true)
	styleMenuOpen  = tcell.StyleDefault // the open menu's title
	styleMenuItem  = tcell.StyleDefault.Reverse(true)
	styleMenuFocus = tcell.StyleDefault.Bold(true)
)

// menuTitleXs returns the screen column of each title on the bar r:
// " File  Edit  Search…".
func menuTitleXs(r Rect, titles []string) []int {
	xs := make([]int, len(titles))
	x := r.X + 1
	for i, t := range titles {
		xs[i] = x
		x += uniseg.StringWidth(t) + menuGap
	}
	return xs
}

// drawMenuBar draws the bar in r: the titles, the open one in normal video
// with a cell either side, and the name at the right when the screen is
// wide enough not to collapse and there is room.
func drawMenuBar(s tcell.Screen, r Rect, mv MenuView) {
	if r.H == 0 || r.W == 0 {
		return
	}
	right := r.X + r.W
	for x := r.X; x < right; x++ {
		s.Put(x, r.Y, " ", styleMenuBar)
	}
	end := r.X
	for i, x := range menuTitleXs(r, mv.Titles) {
		tw := uniseg.StringWidth(mv.Titles[i])
		st := styleMenuBar
		if i == mv.Open {
			st = styleMenuOpen
			for cx := x - 1; cx < x+tw+1 && cx < right; cx++ {
				s.Put(cx, r.Y, " ", st)
			}
		}
		if x < right {
			putText(s, x, r.Y, right-x, mv.Titles[i], st)
		}
		end = x + tw
	}
	bw := uniseg.StringWidth(menuBrand)
	if r.W >= MenuCollapseWidth && end+menuGap+bw+1 <= right {
		putText(s, right-1-bw, r.Y, bw, menuBrand, styleMenuBar)
	}
}

// menuHit reports the title at column x of the bar r: a title and the cell
// either side of it count. Elsewhere on the bar Index is -1.
func menuHit(r Rect, mv MenuView, x int) Target {
	for i, tx := range menuTitleXs(r, mv.Titles) {
		if x >= tx-1 && x < tx+uniseg.StringWidth(mv.Titles[i])+1 {
			return Target{Region: InMenu, Index: i}
		}
	}
	return Target{Region: InMenu, Index: -1}
}

// itemLabel is an item's title as drawn: a checkable item starts with "✓ "
// when on and two spaces when off, so the titles line up.
func itemLabel(it MenuItemView) string {
	switch {
	case !it.Checkable:
		return it.Title
	case it.Checked:
		return "✓ " + it.Title
	}
	return "  " + it.Title
}

// dropdownRect places the open menu's items directly under its title: one
// row per item, a cell of padding either side, the titles left and the keys
// right-aligned at least menuGap cells after the widest title. The box is
// clamped to the screen and to the rows between the menu bar and the status
// bar; when it is too short it shows only some of the items.
func dropdownRect(l Layout, h int, mv MenuView) Rect {
	if l.Menu.H == 0 || mv.Open < 0 || mv.Open >= len(mv.Titles) || len(mv.Items) == 0 {
		return Rect{}
	}
	titleW, keysW := 0, 0
	for _, it := range mv.Items {
		titleW = max(titleW, uniseg.StringWidth(itemLabel(it)))
		keysW = max(keysW, uniseg.StringWidth(it.Keys))
	}
	inner := titleW
	if keysW > 0 {
		inner += menuGap + keysW
	}
	w := min(inner+2, l.Menu.W)
	x := menuTitleXs(l.Menu, mv.Titles)[mv.Open] - 1
	x = max(min(x, l.Menu.X+l.Menu.W-w), l.Menu.X)
	y := l.Menu.Y + 1
	bottom := h
	if l.Status.H > 0 {
		bottom = l.Status.Y
	}
	rows := min(len(mv.Items), bottom-y)
	if rows <= 0 || w <= 0 {
		return Rect{}
	}
	return Rect{x, y, w, rows}
}

// dropdownOffset is the index of the first item shown in a dropdown of
// rows rows: the focused item is kept visible.
func dropdownOffset(mv MenuView, rows int) int {
	off := max(0, mv.Focus-rows+1)
	return max(0, min(off, len(mv.Items)-rows))
}

// drawDropdown draws the items of the open menu in r, in reverse video with
// the focused item in normal video and bold.
func drawDropdown(s tcell.Screen, r Rect, mv MenuView) {
	if r.W == 0 || r.H == 0 {
		return
	}
	off := dropdownOffset(mv, r.H)
	inner := r.W - 2
	for row := 0; row < r.H; row++ {
		i := off + row
		it, y := mv.Items[i], r.Y+row
		st := styleMenuItem
		if i == mv.Focus && it.Title != "" {
			st = styleMenuFocus
		}
		for x := r.X; x < r.X+r.W; x++ {
			s.Put(x, y, " ", st)
		}
		if it.Title == "" {
			for x := 0; x < inner; x++ {
				s.Put(r.X+1+x, y, glyphMenuSep, st)
			}
			continue
		}
		used := putText(s, r.X+1, y, inner, itemLabel(it), st)
		if kw := uniseg.StringWidth(it.Keys); kw > 0 && used+menuGap+kw <= inner {
			putText(s, r.X+1+inner-kw, y, kw, it.Keys, st)
		}
	}
}

// dropdownHit reports the item at screen row y of the dropdown r.
func dropdownHit(r Rect, mv MenuView, y int) Target {
	return Target{Region: InMenuItem, Index: dropdownOffset(mv, r.H) + y - r.Y}
}

// helpRows wraps the help lines to w cells at word boundaries.
func helpRows(w int, lines []string) []string {
	var rows []string
	for _, line := range lines {
		starts := buffer.WrapLine(line, w, 1)
		for i, st := range starts {
			end := len(line)
			if i+1 < len(starts) {
				end = starts[i+1]
			}
			rows = append(rows, strings.TrimRight(line[st:end], " "))
		}
	}
	return rows
}

// HelpMaxScroll is the largest useful HelpView.Scroll on a w x h screen:
// it shows the last row at the bottom.
func HelpMaxScroll(w, h int, hv *HelpView) int {
	if w <= 0 || h <= 0 {
		return 0
	}
	return max(0, len(helpRows(w, hv.Lines))-h)
}

// drawHelp fills the w x h screen with the help, from row hv.Scroll
// (clamped).
func drawHelp(s tcell.Screen, w, h int, hv *HelpView) {
	if w <= 0 || h <= 0 {
		return
	}
	rows := helpRows(w, hv.Lines)
	top := min(max(hv.Scroll, 0), max(0, len(rows)-h))
	for y := 0; y < h && top+y < len(rows); y++ {
		putText(s, 0, y, w, rows[top+y], styleText)
	}
}
