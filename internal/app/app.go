// Package app runs the editor: the event loop, the open tabs and command
// dispatch. Drawing is delegated to package ui.
package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"novim/internal/clipboard"
	"novim/internal/config"
	"novim/internal/editor"
	"novim/internal/fileio"
	"novim/internal/keymap"
	"novim/internal/ui"
)

// statusDuration is how long a SetStatus message stays visible.
const statusDuration = 3 * time.Second

// Options configures an App.
type Options struct {
	ConfigPath, StateDir string
	Config               config.Config
	Keys                 *keymap.Map          // nil means keymap.Defaults()
	Clipboard            *clipboard.Clipboard // nil means an internal-only clipboard
}

// App is the running editor.
type App struct {
	screen tcell.Screen
	tabs   []*Tab
	active int
	opts   Options

	status      string
	statusUntil time.Time
	statusDelay time.Duration
	statusTimer *time.Timer

	quit bool

	// follow is set by key events and clicks, cleared by wheel and scrollbar
	// scrolling: Draw keeps the cursor visible only while it is set.
	follow bool
	mouse  mouseState
	paste  pasteState

	prompt *prompt     // the open prompt, nil when none
	dialog *dialog     // the open dialog, nil when none; it hides the prompt
	find   *finder     // Find or Replace state while that prompt is open
	search searchState // the remembered query and options, shared by all tabs

	// Seams for tests.
	now  func() time.Time
	save func(path, content string) (fileio.Stamp, bool, error)
}

// New returns an App drawing on s, holding one empty, unnamed tab. There is
// always at least one tab.
func New(s tcell.Screen, o Options) *App {
	if o.Keys == nil {
		o.Keys = keymap.Defaults()
	}
	if o.Clipboard == nil {
		o.Clipboard = &clipboard.Clipboard{}
	}
	a := &App{
		screen:      s,
		opts:        o,
		follow:      true,
		statusDelay: statusDuration,
		now:         time.Now,
		save:        fileio.Save,
	}
	a.NewTab()
	return a
}

// SetStatus shows msg in the status bar for three seconds. When it expires
// an event is posted so that Run redraws without waiting for a key.
func (a *App) SetStatus(msg string) {
	a.status = msg
	a.statusUntil = a.now().Add(a.statusDelay)
	if a.statusTimer != nil {
		a.statusTimer.Stop()
	}
	s := a.screen
	a.statusTimer = time.AfterFunc(a.statusDelay, func() {
		_ = s.PostEvent(tcell.NewEventInterrupt(nil))
	})
}

// currentStatus is the status message if it has not expired.
func (a *App) currentStatus() string {
	if a.status != "" && a.now().Before(a.statusUntil) {
		return a.status
	}
	return ""
}

func (a *App) model() ui.Model {
	t := a.Active()
	m := ui.Model{
		Ed:           t.Ed,
		Name:         t.Name(),
		LineNumbers:  a.opts.Config.LineNumbers,
		Status:       a.currentStatus(),
		Note:         t.StatusNote,
		CurrentMatch: -1,
	}
	switch {
	case a.dialog != nil:
		m.Dialog = a.dialog.view()
	case a.prompt != nil:
		m.Prompt = a.prompt.view()
	}
	if a.find != nil {
		m.Matches = a.find.matches
		m.CurrentMatch = selectedMatch(t.Ed, a.find.matches)
	}
	return m
}

// layout returns the screen layout for the active tab and its model.
func (a *App) layout() (ui.Layout, ui.Model) {
	m := a.model()
	w, h := a.screen.Size()
	return ui.Compute(w, h, m), m
}

// Draw redraws the screen. Unless the view was scrolled by the wheel or the
// scrollbar since the last key or click, it first scrolls the active buffer
// so the cursor is visible.
func (a *App) Draw() {
	l, m := a.layout()
	m.Ed.PageRows = l.Text.H
	if a.follow {
		m.Ed.EnsureVisible(l.Text.H, l.Text.W)
	}
	ui.Draw(a.screen, m)
}

// Run draws and handles events until the user quits or the screen is
// finalised.
func (a *App) Run() error {
	for !a.quit {
		if !a.paste.active { // a paste arrives as one key event per character
			a.Draw()
		}
		ev := a.screen.PollEvent()
		if ev == nil {
			return nil
		}
		a.HandleEvent(ev)
	}
	return nil
}

// HandleEvent processes one event and reports whether the editor should
// quit. Keys between the start and end of a bracketed paste are pasted text,
// never commands.
func (a *App) HandleEvent(ev tcell.Event) (quit bool) {
	if _, isKey := ev.(*tcell.EventKey); isKey && a.paste.stale(a.now()) {
		a.endPaste()
	}
	switch ev := ev.(type) {
	case *tcell.EventPaste:
		a.handlePaste(ev)
	case *tcell.EventKey:
		if a.paste.active {
			a.paste.addKey(ev, a.now())
			break
		}
		a.follow = true
		a.handleKey(ev)
	case *tcell.EventMouse:
		a.handleMouse(ev)
	case *tcell.EventResize:
		a.screen.Sync()
		a.Draw()
	}
	return a.quit
}

// handleKey types plain runes and runs bound commands. An unbound key with
// Shift falls back to the key without Shift: a motion then extends the
// selection, anything else runs normally. Other unbound keys are ignored.
// While a dialog or a prompt is open every key goes to it instead.
func (a *App) handleKey(ev *tcell.EventKey) {
	if a.dialog != nil {
		a.dialogKey(ev)
		return
	}
	if a.prompt != nil {
		a.promptKey(ev)
		return
	}
	name := ui.KeyName(ev)
	if name == "" {
		a.Active().Ed.InsertText(string(ev.Rune()))
		return
	}
	keys := a.opts.Keys
	if cmd, ok := keys.Lookup(name); ok {
		a.Exec(cmd)
		return
	}
	if !strings.Contains(name, "Shift+") {
		return
	}
	cmd, ok := keys.Lookup(strings.Replace(name, "Shift+", "", 1))
	if !ok {
		return
	}
	if m, isMove := motions[cmd]; isMove {
		a.Active().Ed.Move(m, true)
		return
	}
	a.Exec(cmd)
}

var motions = map[keymap.Command]editor.Motion{
	"move.left":      editor.Left,
	"move.right":     editor.Right,
	"move.up":        editor.Up,
	"move.down":      editor.Down,
	"move.wordleft":  editor.WordLeft,
	"move.wordright": editor.WordRight,
	"move.linestart": editor.LineStart,
	"move.lineend":   editor.LineEnd,
	"move.filestart": editor.FileStart,
	"move.fileend":   editor.FileEnd,
	"move.pageup":    editor.PageUp,
	"move.pagedown":  editor.PageDown,
}

// Exec runs a named command on the active tab.
func (a *App) Exec(cmd keymap.Command) {
	ed := a.Active().Ed
	if m, ok := motions[cmd]; ok {
		ed.Move(m, false)
		return
	}
	switch cmd {
	case "file.new":
		a.NewTab()
	case "file.open":
		a.openFile()
	case "file.save":
		a.saveActive(nil)
	case "file.saveas":
		a.saveAs(nil)
	case "file.close":
		a.closeActive()
	case "file.quit":
		a.quitFrom(0)
	case "edit.backspace":
		ed.Backspace()
	case "edit.delete":
		ed.Delete()
	case "edit.deletewordback":
		ed.DeleteWordBack()
	case "edit.newline":
		ed.Newline()
	case "edit.indent":
		ed.Indent()
	case "edit.outdent":
		ed.Outdent()
	case "cancel":
		ed.ClearSelection()
	case "edit.undo":
		ed.Undo()
	case "edit.redo":
		ed.Redo()
	case "edit.cut":
		if text := ed.Cut(); text != "" {
			a.opts.Clipboard.Copy(text)
		}
	case "edit.copy":
		a.opts.Clipboard.Copy(ed.Copy())
	case "edit.paste":
		if text := a.opts.Clipboard.Paste(); text != "" { // an empty clipboard keeps the selection
			ed.Paste(text)
		}
	case "edit.selectall":
		ed.SelectAll()
	case "search.find":
		a.openSearch(false)
	case "search.replace":
		a.openSearch(true)
	case "search.goto":
		a.openGoto()
	case "search.next":
		a.searchStep(1)
	case "search.prev":
		a.searchStep(-1)
	case "view.linenumbers", "view.softwrap", "view.whitespace",
		"help.keys", "help.about", "menu.open",
		"tab.next", "tab.prev", "tab.1", "tab.2", "tab.3", "tab.4", "tab.5",
		"tab.6", "tab.7", "tab.8", "tab.9":
		a.SetStatus("Not available yet")
	default:
		a.SetStatus("Unknown command: " + string(cmd))
	}
}

// saveActive saves the active tab to its file, then runs done when not nil.
// An unnamed or read-only tab opens Save as instead; a tab that is not
// UTF-8 is never saved. When the file changed on disk since it was loaded or
// saved, the user is asked first.
func (a *App) saveActive(done func()) {
	t := a.Active()
	switch {
	case t.NotUTF8:
		a.SetStatus(notUTF8Status(t))
		return
	case t.Ed.Path == "" || t.Ed.ReadOnly:
		a.saveAs(done)
		return
	}
	a.checkDisk(t, func() {
		if a.write(t, t.Ed.Path) && done != nil {
			done()
		}
	}, nil)
}

// checkDisk runs write unless t's file exists and changed on disk since it
// was loaded or saved. Then it asks whether to overwrite the file (write),
// reload it (which also closes any prompt) or cancel (running cancel when
// not nil). A file that no longer exists is simply written again.
func (a *App) checkDisk(t *Tab, write, cancel func()) {
	path := t.Ed.Path
	if _, err := os.Stat(path); err != nil || !fileio.Changed(path, t.Stamp) {
		write()
		return
	}
	a.ask(t.Name()+" changed on disk.", []string{btnOverwrite, btnReload, btnCancel}, map[string]func(){
		btnOverwrite: write,
		btnReload: func() {
			a.closePrompt()
			a.reload(t)
		},
		btnCancel: cancel,
	})
}

// write saves t's text to path and reports whether it succeeded, showing
// the outcome in the status bar. On success path becomes t's file: its
// stamp is updated, the buffer is unmodified and, after a Save as or for a
// read-only tab, the read-only state is checked again.
func (a *App) write(t *Tab, path string) bool {
	ed := t.Ed
	name := filepath.Base(path)
	st, inPlace, err := a.save(path, ed.Text())
	switch {
	case errors.Is(err, fileio.ErrDamaged):
		a.SetStatus("Save failed — " + name + " on disk may be incomplete, save again: " + err.Error())
		return false
	case err != nil:
		a.SetStatus("Save failed: " + err.Error())
		return false
	}
	if path != ed.Path || ed.ReadOnly {
		ed.Path = path
		ed.ReadOnly = !writable(path)
		t.StatusNote = ""
		if ed.ReadOnly {
			t.StatusNote = "read-only"
		}
		// Task 13 re-detects the language here.
	}
	t.Stamp = st
	ed.MarkSaved()
	if inPlace {
		a.SetStatus("Saved " + name + " (written in place)")
	} else {
		a.SetStatus("Saved " + name)
	}
	return true
}
