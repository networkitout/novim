package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"novim/internal/buffer"
)

// PromptView is the open prompt as Draw shows it: one row per field above
// the status bar. The first row also carries the info text, the toggles and
// the hint, right-aligned. The hint and then the toggles are dropped when
// the field would otherwise be narrower than minFieldWidth; the info, which
// may be an error the user must see, is dropped only below minInfoField.
type PromptView struct {
	Label   string      // "Find", "Replace", "Go to line", "Open", "Save as"
	Fields  []FieldView // one or two
	Focus   int         // index of the field holding the cursor
	Info    string      // e.g. "2 of 5", "No matches"
	Toggles []ToggleView
	Hint    string // e.g. "Enter=next  Esc"
}

// FieldView is one single-line input field. A field without a label uses
// the prompt's label.
type FieldView struct {
	Label, Text string
	Cursor      int  // byte offset in Text, on a cluster boundary
	Selected    bool // the whole text is selected
}

// ToggleView is an option drawn as "[Label]", in reverse video when on.
type ToggleView struct {
	Label string
	On    bool
}

const (
	promptGap     = 4  // cells between the info, the toggles and the hint
	minFieldWidth = 10 // the toggles and hint go before the field gets narrower
	minInfoField  = 4  // the info goes before the field gets narrower
)

var (
	stylePromptLabel = tcell.StyleDefault.Bold(true)
	stylePromptInfo  = tcell.StyleDefault
	stylePromptHint  = tcell.StyleDefault.Foreground(tcell.ColorGray)
	styleToggleOn    = tcell.StyleDefault.Reverse(true)
	styleToggleOff   = tcell.StyleDefault.Foreground(tcell.ColorGray)
)

// promptItem is one piece of text in the right part of the first row.
type promptItem struct {
	x, w   int
	text   string
	style  tcell.Style
	toggle int // index in PromptView.Toggles, -1 for the info and the hint
}

// promptGeom is where the parts of a prompt go.
type promptGeom struct {
	fieldX int          // first screen column of every field
	fieldW []int        // width of each row's field, 0 when there is no room
	items  []promptItem // the right part of the first row
}

func fieldLabel(pv *PromptView, i int) string {
	if l := pv.Fields[i].Label; l != "" {
		return l
	}
	return pv.Label
}

// layoutPrompt places the labels, fields and right part of pv in r. Every
// row is " Label: field", the labels padded so the fields line up, with a
// one-cell margin at the right edge.
func layoutPrompt(r Rect, pv *PromptView) promptGeom {
	labelW := 0
	for i := range pv.Fields {
		labelW = max(labelW, uniseg.StringWidth(fieldLabel(pv, i)))
	}
	lead := 1 + labelW + 2 // " " + label + ": "
	g := promptGeom{fieldX: r.X + lead}
	full := r.W - lead - 1

	var groups [][]promptItem // info, toggles, hint: dropped from the end
	if pv.Info != "" {
		groups = append(groups, []promptItem{{text: pv.Info, style: stylePromptInfo, toggle: -1}})
	}
	if len(pv.Toggles) > 0 {
		var ts []promptItem
		for i, t := range pv.Toggles {
			st := styleToggleOff
			if t.On {
				st = styleToggleOn
			}
			ts = append(ts, promptItem{text: "[" + t.Label + "]", style: st, toggle: i})
		}
		groups = append(groups, ts)
	}
	if pv.Hint != "" {
		groups = append(groups, []promptItem{{text: pv.Hint, style: stylePromptHint, toggle: -1}})
	}
	for i := range groups {
		for j := range groups[i] {
			groups[i][j].w = uniseg.StringWidth(groups[i][j].text)
		}
	}

	first := max(full, 0)
	for n := len(groups); n > 0; n-- {
		w := groupsWidth(groups[:n])
		need := minFieldWidth
		if n == 1 && pv.Info != "" {
			need = minInfoField
		}
		if fw := full - w - 2; fw >= need {
			first = fw
			x := r.X + r.W - 1 - w
			for gi, grp := range groups[:n] {
				if gi > 0 {
					x += promptGap
				}
				for ti, it := range grp {
					if ti > 0 {
						x++ // one space between toggles
					}
					it.x = x
					g.items = append(g.items, it)
					x += it.w
				}
			}
			break
		}
	}
	g.fieldW = make([]int, len(pv.Fields))
	for i := range g.fieldW {
		g.fieldW[i] = max(full, 0)
	}
	if len(g.fieldW) > 0 {
		g.fieldW[0] = first
	}
	return g
}

// groupsWidth is the width of the groups drawn side by side.
func groupsWidth(groups [][]promptItem) int {
	w := 0
	for gi, grp := range groups {
		if gi > 0 {
			w += promptGap
		}
		for ti, it := range grp {
			if ti > 0 {
				w++
			}
			w += it.w
		}
	}
	return w
}

// fieldLeft is the display column of text shown first in a field width
// cells wide, so that the cursor (and the cell after the text) is visible.
func fieldLeft(f FieldView, width int) int {
	cx := buffer.ColToDisplay(f.Text, f.Cursor, 1)
	if cx < width {
		return 0
	}
	return cx - width + 1
}

// drawPrompt draws the prompt rows in r and, for the focused field, the
// cursor. It reports whether it placed the cursor.
func drawPrompt(s tcell.Screen, r Rect, pv *PromptView) bool {
	if pv == nil || r.H == 0 || r.W == 0 {
		return false
	}
	g := layoutPrompt(r, pv)
	placed := false
	for row := 0; row < r.H && row < len(pv.Fields); row++ {
		y := r.Y + row
		putText(s, r.X+1, y, r.W-1, fieldLabel(pv, row)+":", stylePromptLabel)
		f, w := pv.Fields[row], g.fieldW[row]
		if w <= 0 {
			continue
		}
		left := fieldLeft(f, w)
		sel := span{}
		if f.Selected {
			sel = span{0, len(f.Text)}
		}
		drawLine(s, g.fieldX, y, w, f.Text, left, 1, sel, nil)
		if row == pv.Focus {
			s.ShowCursor(g.fieldX+buffer.ColToDisplay(f.Text, f.Cursor, 1)-left, y)
			placed = true
		}
	}
	for _, it := range g.items {
		putText(s, it.x, r.Y, it.w, it.text, it.style)
	}
	return placed
}

// promptHit reports what is at (x, y) inside the prompt rect r: a toggle,
// or else the row (which is the field index).
func promptHit(r Rect, pv *PromptView, x, y int) Target {
	if pv != nil && y == r.Y {
		for _, it := range layoutPrompt(r, pv).items {
			if it.toggle >= 0 && x >= it.x && x < it.x+it.w {
				return Target{Region: InToggle, Index: it.toggle}
			}
		}
	}
	return Target{Region: InPrompt, Index: y - r.Y}
}
