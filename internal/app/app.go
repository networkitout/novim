// Package app runs the editor: the event loop, the open tabs and command
// dispatch. Drawing is delegated to package ui.
package app

import (
	"errors"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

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
	Keys                 *keymap.Map // nil means keymap.Defaults()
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

	// Seams for tests.
	now  func() time.Time
	save func(path, content string) (fileio.Stamp, bool, error)
}

// New returns an App drawing on s. It has no tabs until Open or NewTab.
func New(s tcell.Screen, o Options) *App {
	if o.Keys == nil {
		o.Keys = keymap.Defaults()
	}
	return &App{
		screen:      s,
		opts:        o,
		statusDelay: statusDuration,
		now:         time.Now,
		save:        fileio.Save,
	}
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
	return ui.Model{
		Ed:          t.Ed,
		Name:        t.Name(),
		LineNumbers: a.opts.Config.LineNumbers,
		Status:      a.currentStatus(),
		Note:        t.StatusNote,
	}
}

// Draw scrolls the active buffer so the cursor is visible and redraws the
// screen.
func (a *App) Draw() {
	m := a.model()
	w, h := a.screen.Size()
	l := ui.Compute(w, h, m)
	m.Ed.PageRows = l.Text.H
	m.Ed.EnsureVisible(l.Text.H, l.Text.W)
	ui.Draw(a.screen, m)
}

// Run draws and handles events until the user quits or the screen is
// finalised.
func (a *App) Run() error {
	for !a.quit {
		a.Draw()
		ev := a.screen.PollEvent()
		if ev == nil {
			return nil
		}
		a.HandleEvent(ev)
	}
	return nil
}

// HandleEvent processes one event and reports whether the editor should
// quit.
func (a *App) HandleEvent(ev tcell.Event) (quit bool) {
	switch ev := ev.(type) {
	case *tcell.EventKey:
		a.handleKey(ev)
	case *tcell.EventResize:
		a.screen.Sync()
		a.Draw()
	}
	return a.quit
}

// handleKey types plain runes and runs bound commands. An unbound key with
// Shift falls back to the key without Shift: a motion then extends the
// selection, anything else runs normally. Other unbound keys are ignored.
func (a *App) handleKey(ev *tcell.EventKey) {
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
	case "file.save":
		a.saveActive()
	case "file.quit":
		a.quit = true // Task 10 adds the unsaved-changes dialog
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
	case "file.new", "file.open", "file.saveas", "file.close",
		"edit.undo", "edit.redo", "edit.cut", "edit.copy", "edit.paste", "edit.selectall",
		"search.find", "search.next", "search.prev", "search.replace", "search.goto",
		"view.linenumbers", "view.softwrap", "view.whitespace",
		"help.keys", "help.about", "menu.open",
		"tab.next", "tab.prev", "tab.1", "tab.2", "tab.3", "tab.4", "tab.5",
		"tab.6", "tab.7", "tab.8", "tab.9":
		a.SetStatus("Not available yet")
	default:
		a.SetStatus("Unknown command: " + string(cmd))
	}
}

// saveActive writes the active tab to its path.
func (a *App) saveActive() {
	t := a.Active()
	ed := t.Ed
	if ed.Path == "" || ed.ReadOnly {
		a.SetStatus("No file name — use Save as (Alt+S)") // Task 10 wires the prompt
		return
	}
	name := t.Name()
	st, inPlace, err := a.save(ed.Path, ed.Text())
	switch {
	case errors.Is(err, fileio.ErrDamaged):
		a.SetStatus("Save failed — " + name + " on disk may be incomplete, save again: " + err.Error())
		return
	case err != nil:
		a.SetStatus("Save failed: " + err.Error())
		return
	}
	t.Stamp = st
	ed.MarkSaved()
	if inPlace {
		a.SetStatus("Saved " + name + " (written in place)")
	} else {
		a.SetStatus("Saved " + name)
	}
}
