package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/editor"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/search"
	"github.com/networkitout/novim/internal/ui"
)

// searchState is what Find and Replace remember between prompts.
type searchState struct {
	query, replacement string
	opts               search.Options
}

// finder is the state of an open Find or Replace prompt.
type finder struct {
	replace bool
	origin  buffer.Pos     // cursor or selection start when the prompt opened
	matches []search.Match // the current matches, after scope and done
	scope   *[2]buffer.Pos // Replace: the multi-line selection it is limited to
	done    []search.Match // text inserted by replacements, sorted; never matched again
}

// selectMatch selects m in ed, cursor at its end, and scrolls to it.
func (a *App) selectMatch(ed *editor.Editor, m search.Match) {
	ed.SetCursor(m.From, false)
	ed.SetCursor(m.To, true)
	a.follow = true
}

// stepFrom is the match to go to from ed's selection in direction dir: the
// first starting at or after the selection's end (the cursor without a
// selection) for dir > 0, the last starting before its start otherwise.
// It is -1 when there are no matches.
func stepFrom(ed *editor.Editor, ms []search.Match, dir int) int {
	from, to, ok := ed.Selection()
	if !ok {
		from, to = ed.Cursor, ed.Cursor
	}
	if dir > 0 {
		return search.Next(ms, to)
	}
	return search.Prev(ms, from)
}

// selectedMatch is the index of the match that is exactly ed's selection,
// or -1.
func selectedMatch(ed *editor.Editor, ms []search.Match) int {
	from, to, ok := ed.Selection()
	if !ok {
		return -1
	}
	i := sort.Search(len(ms), func(i int) bool { return !ms[i].From.Less(from) })
	if i < len(ms) && ms[i].From == from && ms[i].To == to {
		return i
	}
	return -1
}

// searchStep runs Find next (dir > 0) or Find previous with no prompt open,
// using the remembered query; without one it opens Find.
func (a *App) searchStep(dir int) {
	if a.search.query == "" {
		a.openSearch(false)
		return
	}
	ed := a.Active().Ed
	ms := search.FindAll(ed.Buf, a.search.query, a.search.opts)
	i := stepFrom(ed, ms, dir)
	if i < 0 {
		a.SetStatus("No matches")
		return
	}
	a.selectMatch(ed, ms[i])
}

// openSearch opens Find, or Replace when replace is set. From the other of
// the two it keeps the query; otherwise the query is the selection when it
// lies on one line, else the remembered query. Replace opened with a
// selection over several lines is limited to that selection.
func (a *App) openSearch(replace bool) {
	ed := a.Active().Ed
	if a.find != nil && a.find.replace == replace {
		a.prompt.focus = 0
		a.prompt.fields[0] = newField(a.prompt.fields[0].text)
		return
	}
	query := a.search.query
	from, to, hasSel := ed.Selection()
	switch {
	case a.find != nil:
		query = a.prompt.fields[0].text
	case hasSel && from.Line == to.Line:
		query = ed.Buf.Text(from, to)
	}
	a.search.query = query
	f := &finder{replace: replace, origin: ed.Cursor}
	if hasSel {
		f.origin = from
		if replace && from.Line != to.Line {
			f.scope = &[2]buffer.Pos{from, to}
		}
	}
	p := &prompt{
		kind:   promptFind,
		label:  "Find",
		fields: []*field{newField(query)},
		hint:   "Enter=next  Esc",
	}
	if replace {
		p.kind, p.label = promptReplace, "Replace"
		p.fields = append(p.fields, newField(a.search.replacement))
		p.hint = "Enter=replace  Alt+A=all  Esc"
	}
	p.toggles = func() []ui.ToggleView {
		return []ui.ToggleView{{Label: "Aa", On: a.search.opts.CaseSensitive}, {Label: "Word", On: a.search.opts.WholeWord}}
	}
	// The replaced ranges excluded from matching belong to the query,
	// options and replacement that produced them: any change forgets them.
	p.onChange = func(i int) {
		f.done = nil
		if i == 0 {
			a.search.query = p.fields[0].text
			a.refreshMatches(true)
		} else {
			a.search.replacement = p.fields[1].text
			f.matches = a.findMatches()
			a.updateFindInfo()
		}
	}
	p.onKey = a.findKey
	p.onToggle = func(i int) {
		f.done = nil
		if i == 0 {
			a.search.opts.CaseSensitive = !a.search.opts.CaseSensitive
		} else {
			a.search.opts.WholeWord = !a.search.opts.WholeWord
		}
		a.refreshMatches(true)
	}
	a.prompt, a.find = p, f
	a.refreshMatches(false)
}

// findMatches returns the matches of the query in the active buffer that lie
// in the scope and outside the text already inserted by replacements.
func (a *App) findMatches() []search.Match {
	f := a.find
	all := search.FindAll(a.Active().Ed.Buf, a.prompt.fields[0].text, a.search.opts)
	ms := all[:0]
	for _, m := range all {
		if f.scope != nil && (m.From.Less(f.scope[0]) || f.scope[1].Less(m.To)) {
			continue
		}
		if f.overlapsDone(m) {
			continue
		}
		ms = append(ms, m)
	}
	return ms
}

// overlapsDone reports whether m overlaps text inserted by a replacement.
func (f *finder) overlapsDone(m search.Match) bool {
	i := sort.Search(len(f.done), func(i int) bool { return m.From.Less(f.done[i].To) })
	return i < len(f.done) && f.done[i].From.Less(m.To)
}

// refreshMatches recomputes the matches after the query or the options
// changed and selects Next(matches, origin). With reset, a query that has no
// match (or is empty) puts the cursor back at the origin with no selection;
// without it (when the prompt opens) the selection is left alone.
func (a *App) refreshMatches(reset bool) {
	f, ed := a.find, a.Active().Ed
	f.matches = a.findMatches()
	if i := search.Next(f.matches, f.origin); i >= 0 {
		a.selectMatch(ed, f.matches[i])
	} else if reset {
		ed.SetCursor(f.origin, false)
		a.follow = true
	}
	a.updateFindInfo()
}

// updateFindInfo sets the prompt's info: "n of m" when a match is selected,
// "No matches", or the number of matches; " in selection" when scoped.
func (a *App) updateFindInfo() {
	f := a.find
	info := ""
	cur := selectedMatch(a.Active().Ed, f.matches)
	switch n := len(f.matches); {
	case a.prompt.fields[0].text == "":
	case n == 0:
		info = "No matches"
	case cur >= 0:
		info = fmt.Sprintf("%d of %d", cur+1, n)
	case n == 1:
		info = "1 match"
	default:
		info = fmt.Sprintf("%d matches", n)
	}
	if f.scope != nil {
		info = strings.TrimSpace(info + " in selection")
	}
	a.prompt.info = info
}

// findKey handles the keys of Find and Replace: Enter and Shift+Enter,
// the search.next and search.prev keys, Alt+C and Alt+W, and in Replace
// Alt+A.
func (a *App) findKey(name string, cmd keymap.Command) bool {
	replace := a.find.replace
	switch {
	case name == "Enter" && replace:
		a.replaceOne()
	case name == "Enter" || cmd == "search.next":
		a.findStep(1)
	case name == "Shift+Enter" || cmd == "search.prev":
		a.findStep(-1)
	case name == "Alt+C":
		a.prompt.onToggle(0)
	case name == "Alt+W":
		a.prompt.onToggle(1)
	case name == "Alt+A" && replace:
		a.replaceAll()
	default:
		return false
	}
	return true
}

// findStep moves to the next (dir > 0) or previous match from the selection.
func (a *App) findStep(dir int) {
	ed := a.Active().Ed
	if i := stepFrom(ed, a.find.matches, dir); i >= 0 {
		a.selectMatch(ed, a.find.matches[i])
	}
	a.updateFindInfo()
}

// replaceOne replaces the selected match and moves to the next match after
// the inserted text. When no match is selected it only moves to the next.
func (a *App) replaceOne() {
	f, ed := a.find, a.Active().Ed
	if ed.ReadOnly {
		a.SetStatus("Read-only")
		return
	}
	i := selectedMatch(ed, f.matches)
	if i < 0 {
		a.findStep(1)
		return
	}
	m, repl := f.matches[i], a.prompt.fields[1].text
	ed.Replace(m.From, m.To, repl)
	f.recordReplaced([]search.Match{m}, repl)
	f.matches = a.findMatches()
	end := buffer.Pos{Line: m.From.Line, Col: m.From.Col + len(repl)}
	if j := search.Next(f.matches, end); j >= 0 {
		a.selectMatch(ed, f.matches[j])
	}
	a.follow = true
	a.updateFindInfo()
}

// replaceAll replaces every current match as one undo step.
func (a *App) replaceAll() {
	f, ed := a.find, a.Active().Ed
	if ed.ReadOnly {
		a.SetStatus("Read-only")
		return
	}
	if len(f.matches) == 0 {
		a.SetStatus("No matches")
		return
	}
	ms, repl := f.matches, a.prompt.fields[1].text
	ranges := make([][2]buffer.Pos, len(ms))
	for i, m := range ms {
		ranges[i] = [2]buffer.Pos{m.From, m.To}
	}
	n := ed.ReplaceAll(ranges, repl)
	f.recordReplaced(ms, repl)
	f.matches = a.findMatches()
	if n == 1 {
		a.SetStatus("Replaced 1 occurrence")
	} else {
		a.SetStatus(fmt.Sprintf("Replaced %d occurrences", n))
	}
	a.updateFindInfo()
}

// recordReplaced updates the scope and the inserted ranges after each of ms
// (sorted, disjoint, each on one line) was replaced by repl, which holds no
// line break, and records the newly inserted text.
func (f *finder) recordReplaced(ms []search.Match, repl string) {
	// prefix[k] is how far the first k replacements moved the text after them.
	prefix := make([]int, len(ms)+1)
	for k, m := range ms {
		prefix[k+1] = prefix[k] + len(repl) - (m.To.Col - m.From.Col)
	}
	// shift moves p by the replacements on its line that end at or before it.
	shift := func(p buffer.Pos) buffer.Pos {
		lineStart := sort.Search(len(ms), func(k int) bool { return ms[k].From.Line >= p.Line })
		k := sort.Search(len(ms), func(k int) bool {
			return ms[k].From.Line > p.Line || (ms[k].From.Line == p.Line && ms[k].To.Col > p.Col)
		})
		p.Col += prefix[k] - prefix[lineStart]
		return p
	}
	if f.scope != nil {
		f.scope[0], f.scope[1] = shift(f.scope[0]), shift(f.scope[1])
	}
	for i := range f.done {
		f.done[i].From, f.done[i].To = shift(f.done[i].From), shift(f.done[i].To)
	}
	if repl == "" {
		return
	}
	added := make([]search.Match, len(ms))
	for k, m := range ms {
		from := shift(m.From)
		added[k] = search.Match{From: from, To: buffer.Pos{Line: from.Line, Col: from.Col + len(repl)}}
	}
	merged := make([]search.Match, 0, len(f.done)+len(added))
	i, j := 0, 0
	for i < len(f.done) || j < len(added) {
		if j == len(added) || (i < len(f.done) && f.done[i].From.Less(added[j].From)) {
			merged = append(merged, f.done[i])
			i++
		} else {
			merged = append(merged, added[j])
			j++
		}
	}
	f.done = merged
}

// openGoto opens Go to line, which accepts "N" or "N:C" (1-based, C a
// display column) and clamps both.
func (a *App) openGoto() {
	a.closePrompt()
	p := &prompt{
		kind:   promptGoto,
		label:  "Go to line",
		fields: []*field{newField("")},
		hint:   "Enter=go  Esc",
	}
	p.onChange = func(int) { p.info = "" }
	p.onKey = func(name string, _ keymap.Command) bool {
		if name != "Enter" {
			return false
		}
		line, col, ok := parseLineCol(p.fields[0].text)
		if !ok {
			p.info = "Enter a line number"
			return true
		}
		a.closePrompt()
		placeCursor(a.Active().Ed, max(line, 1), col)
		a.follow = true
		return true
	}
	a.prompt = p
}

// parseLineCol parses "N" or "N:C", ignoring surrounding spaces.
func parseLineCol(s string) (line, col int, ok bool) {
	ls, cs, hasCol := strings.Cut(strings.TrimSpace(s), ":")
	line, err := strconv.Atoi(ls)
	if err != nil {
		return 0, 0, false
	}
	if hasCol {
		if col, err = strconv.Atoi(cs); err != nil {
			return 0, 0, false
		}
	}
	return line, col, true
}
