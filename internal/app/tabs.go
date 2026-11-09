package app

import (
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

// Active returns the active tab, creating an empty one if there is none.
func (a *App) Active() *Tab {
	if len(a.tabs) == 0 {
		a.NewTab()
	}
	return a.tabs[a.active]
}

// Open loads path into a new tab and activates it; a path that is already
// open activates its tab instead. line and col are 1-based (col counts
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
	f, err := fileio.Load(path)
	if err != nil {
		return err
	}
	ed := a.newEditor(f.Text)
	ed.Path = path
	ed.ReadOnly = f.ReadOnly
	ed.CRLF = f.CRLF
	ed.FinalNewline = f.FinalNewline
	if indentedWithTabs(ed.Buf) {
		ed.UseSpaces = false
	}
	t := &Tab{Ed: ed, Stamp: f.Stamp}
	if ed.ReadOnly {
		t.StatusNote = "read-only"
	}
	a.addTab(t)
	placeCursor(ed, line, col)
	if f.NotUTF8 {
		a.SetStatus("Not UTF-8 — opened read-only")
	}
	return nil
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
