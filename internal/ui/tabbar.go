package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/networkitout/novim/internal/buffer"
)

// TabView is one tab as the tab bar shows it.
type TabView struct {
	Name     string
	Modified bool
}

// Tab bar glyphs.
const (
	glyphTabSep   = "│"
	glyphTabsLeft = "‹" // tabs are hidden to the left
	glyphTabsRite = "›" // tabs are hidden to the right
)

var (
	styleTab       = tcell.StyleDefault
	styleTabActive = tcell.StyleDefault.Reverse(true)
	styleTabSep    = tcell.StyleDefault.Foreground(tcell.ColorGray)
	styleTabMore   = tcell.StyleDefault.Foreground(tcell.ColorGray)
)

// barCell is one cell of the whole tab strip, which may be wider than the
// screen. A cluster wider than one cell is followed by continuation cells
// with an empty glyph.
type barCell struct {
	glyph string
	width int // cells the glyph takes; 0 for a continuation cell
	style tcell.Style
	tab   int // index of the tab, -1 for a separator
}

// tabStrip lays out every tab as " name " or " name ● ", the tabs separated
// by a bar, the active one in reverse video.
func tabStrip(tabs []TabView, active int) []barCell {
	var cells []barCell
	for i, tv := range tabs {
		if i > 0 {
			cells = append(cells, barCell{glyphTabSep, 1, styleTabSep, -1})
		}
		label := " " + tv.Name + " "
		if tv.Modified {
			label += "● "
		}
		st := styleTab
		if i == active {
			st = styleTabActive
		}
		col := 0
		for rest := label; rest != ""; {
			var cluster string
			cluster, rest, _, _ = uniseg.FirstGraphemeClusterInString(rest, -1)
			g, _ := glyph(cluster)
			if cluster == "\t" {
				g = " "
			}
			cw := buffer.CellWidth(cluster, col, 1)
			if cw == 0 {
				continue
			}
			col += cw
			cells = append(cells, barCell{g, cw, st, i})
			for k := 1; k < cw; k++ {
				cells = append(cells, barCell{"", 0, st, i})
			}
		}
	}
	return cells
}

// tabWindow is the part of the strip shown in a bar w cells wide.
type tabWindow struct {
	cells       []barCell
	off         int  // index in cells of the first cell shown
	left, right bool // the first / last cell is a scroll indicator
}

// layoutTabs scrolls the strip so the active tab is fully visible beside
// the indicators, as far as it fits.
func layoutTabs(w int, tabs []TabView, active int) tabWindow {
	cells := tabStrip(tabs, active)
	win := tabWindow{cells: cells}
	total := len(cells)
	if total <= w || w <= 0 {
		return win
	}
	start, end := -1, 0
	for i, c := range cells {
		if c.tab == active {
			if start < 0 {
				start = i
			}
			end = i + 1
		}
	}
	off := 0
	if end > w-1 { // keep the last cell for "›"
		off = end - (w - 1)
	}
	if off+w >= total { // nothing hidden to the right: no "›"
		off = total - w
	}
	if off > 0 && start < off+1 { // keep the first cell for "‹"
		off = start - 1
	}
	win.off = min(max(off, 0), total-w)
	win.left = win.off > 0
	win.right = win.off+w < total
	return win
}

// drawTabs draws the tab bar in r.
func drawTabs(s tcell.Screen, r Rect, m Model) {
	if r.W == 0 || r.H == 0 {
		return
	}
	win := layoutTabs(r.W, m.Tabs, m.ActiveTab)
	last := r.W
	if win.right {
		last--
	}
	first := 0
	if win.left {
		first = 1
	}
	for x := first; x < last; x++ {
		v := win.off + x
		if v >= len(win.cells) {
			break
		}
		c := win.cells[v]
		switch {
		case c.width == 0 && x == first: // the rest of a glyph cut by the left edge
			s.Put(r.X+x, r.Y, " ", c.style)
		case c.width == 0:
		case x+c.width > last: // cut by the right edge
			s.Put(r.X+x, r.Y, " ", c.style)
		default:
			s.Put(r.X+x, r.Y, c.glyph, c.style)
		}
	}
	if win.left {
		s.Put(r.X, r.Y, glyphTabsLeft, styleTabMore)
	}
	if win.right {
		s.Put(r.X+r.W-1, r.Y, glyphTabsRite, styleTabMore)
	}
}

// tabHit reports the tab at column x of the tab bar r.
func tabHit(r Rect, m Model, x int) Target {
	win := layoutTabs(r.W, m.Tabs, m.ActiveTab)
	i := x - r.X
	if (win.left && i == 0) || (win.right && i == r.W-1) {
		return Target{Region: None}
	}
	if v := win.off + i; v >= 0 && v < len(win.cells) && win.cells[v].tab >= 0 {
		return Target{Region: InTab, Index: win.cells[v].tab}
	}
	return Target{Region: None}
}
