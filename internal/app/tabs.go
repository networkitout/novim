package app

import (
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/editor"
	"github.com/networkitout/novim/internal/fileio"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

// indentScanLines is how many leading lines are checked for tab indentation.
const indentScanLines = 200

// Tab is one open document.
type Tab struct {
	Ed         *editor.Editor
	Stamp      fileio.Stamp // file state at load or last save
	StatusNote string       // shown in parentheses after the name, e.g. "read-only"
	// NotUTF8 marks a file that is not UTF-8: its text has replacement
	// characters where the original bytes were, so it is never saved.
	NotUTF8 bool
	// untitled numbers an unnamed tab: 1 is "untitled", n is "untitled n".
	untitled int
	hl       tabHighlight // syntax highlighting; the zero value is plain text
	rec      tabRecovery  // its recovery file
}

// Name is the base name of the tab's path or, for an unnamed tab,
// "untitled" or "untitled n".
func (t *Tab) Name() string {
	switch {
	case t.Ed.Path != "":
		return filepath.Base(t.Ed.Path)
	case t.untitled <= 1:
		return "untitled"
	}
	return "untitled " + strconv.Itoa(t.untitled)
}

// newEditor returns an editor for text with the configured indentation.
// Draw sets its wrap width.
func (a *App) newEditor(text string) *editor.Editor {
	ed := editor.New(text)
	ed.TabWidth = a.opts.Config.TabWidth
	ed.UseSpaces = a.opts.Config.UseSpaces
	return ed
}

func (a *App) addTab(t *Tab) {
	a.tabs = append(a.tabs, t)
	a.active = len(a.tabs) - 1
}

// placeTab activates t in place of the active tab when that one is
// pristine, else as a new tab. An unnamed t is numbered once placed.
func (a *App) placeTab(t *Tab) {
	if a.Active().pristine() {
		a.tabs[a.active] = t
	} else {
		a.addTab(t)
	}
	if t.Ed.Path == "" {
		t.untitled = a.nextUntitled(t)
	}
}

// nextUntitled is the lowest number, from 1, that no unnamed tab other than
// self uses.
func (a *App) nextUntitled(self *Tab) int {
	used := map[int]bool{}
	for _, t := range a.tabs {
		if t != self && t.Ed.Path == "" {
			used[t.untitled] = true
		}
	}
	n := 1
	for used[n] {
		n++
	}
	return n
}

// NewTab adds an empty, unnamed tab and activates it.
func (a *App) NewTab() {
	t := &Tab{Ed: a.newEditor("")}
	t.untitled = a.nextUntitled(nil)
	a.addTab(t)
}

// OpenStdin opens data, read from standard input, in an unnamed tab, which
// replaces an active pristine tab. The data is classified like a loaded
// file; the tab counts as modified unless data is empty.
func (a *App) OpenStdin(data []byte) {
	f := fileio.FromBytes(data)
	ed := a.editorFor(f)
	if len(data) > 0 {
		ed.Hist.MarkUnsaved()
	}
	t := &Tab{Ed: ed}
	a.loaded(t, f)
	a.placeTab(t)
}

// ActiveIndex is the index of the active tab.
func (a *App) ActiveIndex() int { return a.active }

// Activate makes tab i active; an index out of range does nothing. The
// tab's cursor, selection, scroll position and history are its own, so
// they come back as they were.
func (a *App) Activate(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.active = i
	a.follow = true
}

// switchTab runs tab.next, tab.prev (both wrap around) and tab.1 to tab.9
// (beyond the last tab they do nothing).
func (a *App) switchTab(cmd keymap.Command) {
	n := len(a.tabs)
	switch cmd {
	case "tab.next":
		a.Activate((a.active + 1) % n)
	case "tab.prev":
		a.Activate((a.active + n - 1) % n)
	default:
		if d, err := strconv.Atoi(strings.TrimPrefix(string(cmd), "tab.")); err == nil {
			a.Activate(d - 1)
		}
	}
}

// tabViews describes the tabs for the tab bar. A tab is shown by its name,
// or as parentdir/name when another open file has the same base name.
func (a *App) tabViews() []ui.TabView {
	count := map[string]int{}
	for _, t := range a.tabs {
		if t.Ed.Path != "" {
			count[t.Name()]++
		}
	}
	views := make([]ui.TabView, len(a.tabs))
	for i, t := range a.tabs {
		name := t.Name()
		if t.Ed.Path != "" && count[name] > 1 {
			dir := filepath.Dir(t.Ed.Path)
			if abs, err := filepath.Abs(dir); err == nil {
				dir = abs
			}
			name = filepath.Join(filepath.Base(dir), name)
		}
		views[i] = ui.TabView{Name: name, Modified: t.Ed.Modified()}
	}
	return views
}

// Active returns the active tab. There is always one.
func (a *App) Active() *Tab { return a.tabs[a.active] }

// pristine reports whether t is an unnamed, unmodified, empty tab, which
// Open replaces rather than keeping beside the file.
func (t *Tab) pristine() bool {
	ed := t.Ed
	return ed.Path == "" && !ed.Modified() && ed.Buf.LineCount() == 1 && ed.Buf.Line(0) == ""
}

// Open loads path into a new tab and activates it; a file that is already
// open, under this path or through a symbolic or hard link, activates its
// tab instead, and an active pristine tab is replaced.
// line and col are 1-based (col counts display columns); 0 leaves the
// cursor at the start. A load error is returned for the caller to report.
// Unsaved text from a previous session, found in a recovery file, is
// offered before the next key is handled.
func (a *App) Open(path string, line, col int) error {
	for i, t := range a.tabs {
		if t.Ed.Path != "" && samePath(t.Ed.Path, path) {
			a.active = i
			placeCursor(t.Ed, line, col)
			return nil
		}
	}
	ed, f, err := a.load(path)
	if err != nil {
		return err
	}
	t := &Tab{Ed: ed}
	a.loaded(t, f)
	a.placeTab(t)
	placeCursor(ed, line, col)
	a.checkRecovery(t)
	return nil
}

// load reads path into a new editor set up for the file.
func (a *App) load(path string) (*editor.Editor, fileio.File, error) {
	f, err := fileio.Load(path)
	if err != nil {
		return nil, f, err
	}
	ed := a.editorFor(f)
	ed.Path = path
	return ed, f, nil
}

// editorFor returns an unnamed editor holding f's text, set up for its line
// endings, read-only state and indentation.
func (a *App) editorFor(f fileio.File) *editor.Editor {
	ed := a.newEditor(f.Text)
	ed.ReadOnly = f.ReadOnly
	ed.CRLF = f.CRLF
	ed.FinalNewline = f.FinalNewline
	ed.LoneLineEnding = f.LoneLineEnding
	if indentedWithTabs(ed.Buf) {
		ed.UseSpaces = false
	}
	return ed
}

// loaded records on t the state of the file f it was just loaded from and
// gives it a highlighter.
func (a *App) loaded(t *Tab, f fileio.File) {
	a.attachHighlighter(t)
	t.Stamp = f.Stamp
	t.NotUTF8 = f.NotUTF8
	t.StatusNote = ""
	if f.ReadOnly {
		t.StatusNote = "read-only"
	}
	if f.NotUTF8 {
		a.SetStatus("Not UTF-8 — opened read-only")
	}
}

// reload replaces t's text with its file's current content as one undoable
// edit, as applyRecovery does, so undo brings the replaced text back; the
// reloaded state counts as saved. The cursor and scroll position are kept as
// far as they still fit, and the line endings, read-only state and disk
// stamp become the file's. The recovery file stays: the replaced edits are
// still reachable. When the file cannot be read the buffer is kept.
func (a *App) reload(t *Tab) {
	path := t.Ed.Path
	f, err := fileio.Load(path)
	if err == nil && f.New {
		err = fs.ErrNotExist
	}
	if err != nil {
		a.SetStatus("Cannot open " + path + ": " + err.Error())
		return
	}
	ed := t.Ed
	cursor := ed.Cursor
	ed.ReadOnly = false // a read-only buffer refuses the edit
	ed.Replace(buffer.Pos{}, ed.Buf.End(), f.Text)
	ed.MarkSaved()
	ed.ReadOnly = f.ReadOnly
	ed.CRLF, ed.FinalNewline, ed.LoneLineEnding = f.CRLF, f.FinalNewline, f.LoneLineEnding
	ed.UseSpaces = a.opts.Config.UseSpaces && !indentedWithTabs(ed.Buf)
	ed.SetCursor(cursor, false)
	ed.TopLine, ed.TopSub = min(ed.TopLine, ed.Buf.LineCount()-1), 0
	a.loaded(t, f)
	a.follow = true
}

// closeTab runs the close flow for tab i. An unmodified tab that is not
// active closes at once, leaving the active tab active; otherwise tab i is
// activated and closed as by closeActive.
func (a *App) closeTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	if i == a.active || a.tabs[i].Ed.Modified() {
		a.Activate(i)
		a.closeActive()
		return
	}
	a.dropRecovery(a.tabs[i], a.tabs[i].Ed.Path)
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	if i < a.active {
		a.active--
	}
}

// closeActive closes the active tab, asking first when it has unsaved
// changes, and removes its recovery file. Closing the last tab leaves one
// empty, unnamed tab.
func (a *App) closeActive() {
	a.confirmUnsaved(func() {
		a.closePrompt()
		a.dropRecovery(a.Active(), a.Active().Ed.Path) // saved, or its changes dropped
		a.tabs = append(a.tabs[:a.active], a.tabs[a.active+1:]...)
		if len(a.tabs) == 0 {
			a.NewTab()
		}
		a.active = min(a.active, len(a.tabs)-1)
	})
}

// quitFrom quits once no tab from index i on has unsaved changes, asking
// about each modified tab in turn, activated. Cancelling at any point,
// including a Save as that Save leads to, keeps the editor running.
func (a *App) quitFrom(i int) {
	for ; i < len(a.tabs); i++ {
		if a.tabs[i].Ed.Modified() {
			a.active = i
			next := i + 1
			a.confirmUnsaved(func() { a.quitFrom(next) })
			return
		}
	}
	a.quit = true
}

// confirmUnsaved runs then at once when the active tab is unmodified.
// Otherwise it asks: Save runs then once the save succeeded, Don't save
// removes the tab's recovery file and runs it straight away, Cancel drops
// it.
func (a *App) confirmUnsaved(then func()) {
	t := a.Active()
	if !t.Ed.Modified() {
		then()
		return
	}
	a.ask("Save changes to "+t.Name()+"?", []string{btnSave, btnDontSave, btnCancel}, map[string]func(){
		btnSave: func() { a.saveActive(then) },
		btnDontSave: func() {
			a.discardRecovery(t)
			then()
		},
	})
}

// indentedWithTabs reports whether any of the first lines begins with a tab.
func indentedWithTabs(b *buffer.Buffer) bool {
	for i := 0; i < b.LineCount() && i < indentScanLines; i++ {
		if strings.HasPrefix(b.Line(i), "\t") {
			return true
		}
	}
	return false
}

// placeCursor moves the cursor to the 1-based line and display column,
// clamped to the buffer; a line of 0 leaves the cursor alone.
func placeCursor(ed *editor.Editor, line, col int) {
	if line <= 0 {
		return
	}
	l := min(line-1, ed.Buf.LineCount()-1)
	c := 0
	if col > 0 {
		c = buffer.DisplayToCol(ed.Buf.Line(l), col-1, ed.TabWidth)
	}
	ed.SetCursor(buffer.Pos{Line: l, Col: c}, false)
}
