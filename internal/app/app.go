// Package app runs the editor: the event loop, the open tabs and command
// dispatch. Drawing is delegated to package ui.
package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/clipboard"
	"github.com/networkitout/novim/internal/config"
	"github.com/networkitout/novim/internal/editor"
	"github.com/networkitout/novim/internal/fileio"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

// statusDuration is how long a SetStatus message stays visible.
const statusDuration = 3 * time.Second

// Options configures an App.
type Options struct {
	ConfigPath, StateDir string
	Config               config.Config
	Keys                 *keymap.Map          // nil means keymap.Defaults()
	Clipboard            *clipboard.Clipboard // nil means an internal-only clipboard
	Version              string               // shown by About
	ConfigReadOnly       bool                 // the config file failed to load: never write it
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

	prompt *prompt      // the open prompt, nil when none
	dialog *dialog      // the open dialog, nil when none; it hides the prompt
	find   *finder      // Find or Replace state while that prompt is open
	search searchState  // the remembered query and options, shared by all tabs
	menu   menuState    // the open menu, if any
	help   *ui.HelpView // the help screen, nil when closed; it hides everything
	hl     hlScheduler  // background syntax highlighting
	rec    recoveryState

	// Seams for tests.
	now   func() time.Time
	save  func(path, content string) (fileio.Stamp, bool, error)
	every func(d time.Duration, f func()) (stop func()) // the recovery ticker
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
		menu:        menuState{open: -1},
		statusDelay: statusDuration,
		now:         time.Now,
		save:        fileio.Save,
		every:       every,
		hl:          newScheduler(),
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
		Ed:             t.Ed,
		Name:           t.Name(),
		LineNumbers:    a.opts.Config.LineNumbers,
		Status:         a.currentStatus(),
		Note:           t.StatusNote,
		Language:       t.hl.h.Language(),
		CurrentMatch:   -1,
		Tabs:           a.tabViews(),
		ActiveTab:      a.active,
		Menu:           a.menuView(),
		Help:           a.help,
		ShowWhitespace: a.opts.Config.ShowWhitespace,
		SoftWrap:       a.opts.Config.SoftWrap,
	}
	if t.hl.h.Enabled() {
		m.Spans = t.hl.h.Line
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

// Draw redraws the screen. It brings a small buffer's syntax spans up to
// date and sets the wrap width from the layout. Unless the view was scrolled
// by the wheel or the scrollbar since the last key or click, it first
// scrolls the active buffer so the cursor is visible. A queued offer of
// recovered text opens its dialog first.
func (a *App) Draw() {
	a.offerRecovery()
	a.refreshHighlight(a.Active())
	l, m := a.layout()
	m.Ed.PageRows = l.Text.H
	m.Ed.WrapWidth = 0
	if m.SoftWrap {
		m.Ed.WrapWidth, m.Ed.LeftCol = l.Text.W, 0
	}
	if a.follow {
		m.Ed.EnsureVisible(l.Text.H, l.Text.W)
	}
	ui.Draw(a.screen, m)
}

// Run draws and handles events until the user quits or the screen is
// finalised, flushing recovery files before it returns and every
// recoveryInterval. After a
// ShutdownEvent, or an error event saying the terminal cannot be read, it
// returns ErrShutdown; when handling an event or drawing
// panics, it flushes recovery files and returns a *PanicError.
func (a *App) Run() error {
	stop := a.startFlushing()
	defer stop()
	for !a.quit {
		var ev tcell.Event
		p, stack := a.guarded(func() {
			if !a.paste.active { // a paste arrives as one key event per character
				a.Draw()
			}
			if ev = a.screen.PollEvent(); ev != nil {
				a.HandleEvent(ev)
			}
		})
		if p != nil {
			return &PanicError{Value: p, Stack: stack}
		}
		if ev == nil {
			break
		}
	}
	if a.rec.stopped { // Shutdown has flushed
		return fmt.Errorf("%w (%s)", ErrShutdown, a.rec.reason)
	}
	// No stale file for a tab undone to its saved text, nor for changes
	// dropped with Don't save by the quit that completed.
	a.flush(a.quit)
	return nil
}

// HandleEvent processes one event and reports whether the editor should
// quit. Keys between the start and end of a bracketed paste are pasted text,
// never commands. Interrupts carry the highlighter's idle checks and
// results, the recovery ticker and shutdown requests; an error event (the
// terminal cannot be read) shuts down like a shutdown request.
func (a *App) HandleEvent(ev tcell.Event) (quit bool) {
	if _, isKey := ev.(*tcell.EventKey); isKey && a.paste.stale(a.now()) {
		a.endPaste()
	}
	if _, ok := ev.(*tcell.EventInterrupt); !ok {
		a.hl.lastInput = a.now()
	}
	switch ev := ev.(type) {
	case *tcell.EventInterrupt:
		switch d := ev.Data().(type) {
		case idleEvent:
			a.onIdle()
		case *tokenised:
			a.onTokenised(d)
		case flushEvent:
			a.FlushRecovery()
		case shutdownEvent:
			a.stop(fmt.Sprint(d.sig))
		}
	case *tcell.EventError:
		// Reading the terminal failed and tcell reads no more: the
		// terminal is gone, as after SIGHUP.
		a.stop("terminal: " + ev.Error())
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
		a.closeMenu() // the bar may have collapsed or expanded
		a.screen.Sync()
		a.Draw()
	}
	return a.quit
}

// handleKey types plain runes and runs bound commands. An unbound key with
// Shift falls back to the key without Shift: a motion then extends the
// selection, anything else runs normally. Other unbound keys are ignored.
// While a dialog, the help, a menu or a prompt is open every key goes to it
// instead.
func (a *App) handleKey(ev *tcell.EventKey) {
	if a.dialog != nil {
		a.dialogKey(ev)
		return
	}
	if a.help != nil {
		a.helpKey(ev)
		return
	}
	if a.menu.open >= 0 {
		a.menuKey(ev)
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
	case "tab.next", "tab.prev", "tab.1", "tab.2", "tab.3", "tab.4", "tab.5",
		"tab.6", "tab.7", "tab.8", "tab.9":
		a.switchTab(cmd)
	case "view.linenumbers", "view.softwrap", "view.whitespace":
		a.toggleView(cmd)
	case "help.keys":
		a.openHelp()
	case "help.about":
		a.SetStatus("novim " + a.opts.Version + " — a modeless terminal text editor")
	case "menu.open":
		if a.menu.open >= 0 {
			a.closeMenu()
		} else {
			a.openMenu(0)
		}
	default:
		a.SetStatus("Unknown command: " + string(cmd))
	}
}
