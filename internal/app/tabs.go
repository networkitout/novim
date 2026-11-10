package app

import (
	"io/fs"
	"path/filepath"
	"strings"

	"novim/internal/buffer"
	"novim/internal/editor"
	"novim/internal/fileio"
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
}

// Name is the base name of the tab's path, or "untitled".
func (t *Tab) Name() string {
	if t.Ed.Path == "" {
		return "untitled"
	}
	return filepath.Base(t.Ed.Path)
}

// newEditor returns an editor for text with the configured indentation.
// Soft wrap stays off until Task 13 regardless of the config.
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

// NewTab adds an empty, unnamed tab and activates it.
func (a *App) NewTab() {
	a.addTab(&Tab{Ed: a.newEditor("")})
}

// Active returns the active tab. There is always one.
func (a *App) Active() *Tab { return a.tabs[a.active] }

// pristine reports whether t is an unnamed, unmodified, empty tab, which
// Open replaces rather than keeping beside the file.
func (t *Tab) pristine() bool {
	ed := t.Ed
	return ed.Path == "" && !ed.Modified() && ed.Buf.LineCount() == 1 && ed.Buf.Line(0) == ""
}

// Open loads path into a new tab and activates it; a path that is already
// open activates its tab instead, and an active pristine tab is replaced. line and col are 1-based (col counts
// display columns); 0 leaves the cursor at the start. A load error is
// returned for the caller to report.
func (a *App) Open(path string, line, col int) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for i, t := range a.tabs {
		if t.Ed.Path == "" {
			continue
		}
		if other, err := filepath.Abs(t.Ed.Path); err == nil && other == abs {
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
	if a.Active().pristine() {
		a.tabs[a.active] = t
	} else {
		a.addTab(t)
	}
	placeCursor(ed, line, col)
	return nil
}

// load reads path into a new editor set up for the file.
func (a *App) load(path string) (*editor.Editor, fileio.File, error) {
	f, err := fileio.Load(path)
	if err != nil {
		return nil, f, err
	}
	ed := a.newEditor(f.Text)
	ed.Path = path
	ed.ReadOnly = f.ReadOnly
	ed.CRLF = f.CRLF
	ed.FinalNewline = f.FinalNewline
	if indentedWithTabs(ed.Buf) {
		ed.UseSpaces = false
	}
	return ed, f, nil
}

// loaded records on t the state of the file f it was just loaded from.
func (a *App) loaded(t *Tab, f fileio.File) {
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

// reload replaces t's buffer with its file's current content, discarding
// the undo history and keeping the cursor and scroll position as far as
// they still fit. When the file cannot be read the buffer is kept.
func (a *App) reload(t *Tab) {
	path := t.Ed.Path
	ed, f, err := a.load(path)
	if err == nil && f.New {
		err = fs.ErrNotExist
	}
	if err != nil {
		a.SetStatus("Cannot open " + path + ": " + err.Error())
		return
	}
	old := t.Ed
	ed.SetCursor(old.Cursor, false)
	ed.TopLine = min(old.TopLine, ed.Buf.LineCount()-1)
	ed.LeftCol = old.LeftCol
	t.Ed = ed
	a.loaded(t, f)
	a.follow = true
}

// closeActive closes the active tab, asking first when it has unsaved
// changes. Closing the last tab leaves one empty, unnamed tab.
func (a *App) closeActive() {
	a.confirmUnsaved(func() {
		a.closePrompt()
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
// Otherwise it asks: Save runs then once the save succeeded, Don't save runs
// it straight away, Cancel drops it.
func (a *App) confirmUnsaved(then func()) {
	t := a.Active()
	if !t.Ed.Modified() {
		then()
		return
	}
	a.ask("Save changes to "+t.Name()+"?", []string{btnSave, btnDontSave, btnCancel}, map[string]func(){
		btnSave:     func() { a.saveActive(then) },
		btnDontSave: then,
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
