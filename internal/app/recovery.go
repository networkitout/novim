package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/gdamore/tcell/v2"

	"novim/internal/buffer"
	"novim/internal/fileio"
)

// Recovery files keep the unsaved text of named, modified tabs on disk, so
// that a crash, a signal or a lost terminal does not lose it. They are
// written on the event loop: every recoveryInterval, on shutdown and after
// a panic.

// recoveryInterval is how often modified tabs are flushed.
const recoveryInterval = 5 * time.Second

// The dialog buttons offering recovered text. Esc closes the dialog choosing
// neither, and keeps the recovery file for next time.
const (
	btnRecover = "Recover"
	btnDiscard = "Discard"
)

// ErrShutdown is returned by Run after a ShutdownEvent: recovery files have
// been written and nothing was saved.
var ErrShutdown = errors.New("stopped by a signal")

// PanicError is returned by Run when handling an event or drawing
// panicked. Recovery files were flushed before Run returned.
type PanicError struct {
	Value any
	Stack []byte // the panicking goroutine's stack
}

func (e *PanicError) Error() string { return fmt.Sprintf("panic: %v", e.Value) }

// flushEvent is the data of the interrupt the periodic ticker posts.
type flushEvent struct{}

// shutdownEvent is the data of the interrupt ShutdownEvent returns.
type shutdownEvent struct{ sig os.Signal }

// ShutdownEvent returns the event that makes Run flush recovery files and
// return ErrShutdown, without asking about unsaved changes. It may be
// posted from any goroutine.
func ShutdownEvent(sig os.Signal) *tcell.EventInterrupt {
	return tcell.NewEventInterrupt(shutdownEvent{sig})
}

// recoveryState is the app's recovery bookkeeping.
type recoveryState struct {
	disabled bool            // writing failed once; reported, then never retried
	offers   []recoveryOffer // recovered text waiting to be offered, in order
	stopped  bool            // a shutdown event arrived
	signal   os.Signal       // the signal it was for
}

// recoveryOffer is recovered text for a tab just opened.
type recoveryOffer struct {
	tab  *Tab
	key  string // the absolute path the recovery file is for
	text string // the recovered text, with "\n" line endings
}

// tabRecovery is a tab's recovery file state.
type tabRecovery struct {
	key string // the absolute path this session's recovery file was written for, "" for none
	gen uint64 // the editor's Gen when it was written
	// held marks a recovery file from a previous session that is on offer
	// or was kept with Esc: nothing but Recover or Discard touches it.
	held bool
}

// every calls f every d until stop is called.
func every(d time.Duration, f func()) (stop func()) {
	t := time.NewTicker(d)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-t.C:
				f()
			case <-done:
				return
			}
		}
	}()
	return func() {
		t.Stop()
		close(done)
	}
}

// startFlushing posts a flush event every recoveryInterval until the
// returned stop is called.
func (a *App) startFlushing() (stop func()) {
	s := a.screen
	return a.every(recoveryInterval, func() {
		_ = s.PostEvent(tcell.NewEventInterrupt(flushEvent{}))
	})
}

// recoveryKey is the absolute path t's recovery file is keyed by, or ""
// when t never has one: unnamed and not-UTF-8 tabs.
func (t *Tab) recoveryKey() string {
	if t.Ed.Path == "" || t.NotUTF8 {
		return ""
	}
	abs, err := filepath.Abs(t.Ed.Path)
	if err != nil {
		return ""
	}
	return abs
}

// FlushRecovery writes a recovery file for every named, modified tab whose
// text changed since its last flush, and removes this session's recovery
// file of a tab that is unmodified again. It never touches the user's files
// and never fails: when the state directory cannot be written, recovery is
// disabled for the session and the status bar says so once.
func (a *App) FlushRecovery() {
	if a.opts.StateDir == "" {
		return
	}
	for _, t := range a.tabs {
		a.flushTab(t)
	}
}

func (a *App) flushTab(t *Tab) {
	key := t.recoveryKey()
	if t.rec.held || key == "" {
		return
	}
	if !t.Ed.Modified() {
		a.dropRecovery(t)
		return
	}
	if a.rec.disabled || (t.rec.key == key && t.rec.gen == t.Ed.Gen()) {
		return
	}
	if t.rec.key != "" && t.rec.key != key {
		fileio.RemoveRecovery(a.opts.StateDir, t.rec.key)
	}
	if err := fileio.WriteRecovery(a.opts.StateDir, key, t.Ed.Text()); err != nil {
		a.rec.disabled = true
		a.SetStatus("Recovery files disabled: " + err.Error())
		return
	}
	t.rec.key, t.rec.gen = key, t.Ed.Gen()
}

// dropRecovery removes t's recovery files: the one this session wrote and
// those for paths, unless t holds a previous session's file.
func (a *App) dropRecovery(t *Tab, paths ...string) {
	if a.opts.StateDir == "" || t.rec.held {
		return
	}
	if t.rec.key != "" {
		fileio.RemoveRecovery(a.opts.StateDir, t.rec.key)
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil {
			fileio.RemoveRecovery(a.opts.StateDir, abs)
		}
	}
	t.rec = tabRecovery{}
}

// Shutdown writes recovery files for every unsaved tab. The caller restores
// the terminal.
func (a *App) Shutdown() { a.FlushRecovery() }

// guarded runs fn. When fn panics it flushes recovery files and returns the
// panic value with the stack where it happened.
func (a *App) guarded(fn func()) (panicked any, stack []byte) {
	defer func() {
		if r := recover(); r != nil {
			panicked, stack = r, debug.Stack()
			a.FlushRecovery()
		}
	}()
	fn()
	return nil, nil
}

// checkRecovery looks for a recovery file for t, just opened. Text equal
// to what t would save, or that is not UTF-8, is removed; anything else is
// queued to be offered. A tab that cannot be edited leaves the file alone
// for a later session.
func (a *App) checkRecovery(t *Tab) {
	key := t.recoveryKey()
	if a.opts.StateDir == "" || key == "" {
		return
	}
	content, ok := fileio.ReadRecovery(a.opts.StateDir, key)
	if !ok {
		return
	}
	f := fileio.FromBytes([]byte(content))
	switch {
	case f.NotUTF8, content == t.Ed.Text():
		fileio.RemoveRecovery(a.opts.StateDir, key)
	case t.Ed.ReadOnly:
		t.rec.held = true // kept, unoffered, until the file can be edited
	default:
		t.rec.held = true
		a.rec.offers = append(a.rec.offers, recoveryOffer{tab: t, key: key, text: f.Text})
	}
}

// offerRecovery opens the dialog for the next queued offer whose tab is
// still open, activating that tab, once no dialog, prompt, menu or help is
// in the way. Draw calls it, so offers queued while opening several files
// are shown one after another.
func (a *App) offerRecovery() {
	for len(a.rec.offers) > 0 && a.dialog == nil && a.prompt == nil && a.help == nil && a.menu.open < 0 {
		o := a.rec.offers[0]
		a.rec.offers = a.rec.offers[1:]
		i := a.tabIndex(o.tab)
		if i < 0 {
			continue
		}
		a.Activate(i)
		t := o.tab
		a.ask("Unsaved changes from a previous session were found for "+t.Name()+".",
			[]string{btnRecover, btnDiscard}, map[string]func(){
				btnRecover: func() { a.applyRecovery(t, o) },
				btnDiscard: func() {
					fileio.RemoveRecovery(a.opts.StateDir, o.key)
					t.rec = tabRecovery{}
				},
			})
	}
}

// applyRecovery replaces t's text with the offer's as one undoable edit, so the
// tab is modified and undo brings back the file's text. The recovery file
// now belongs to this session and stays until the next save.
func (a *App) applyRecovery(t *Tab, o recoveryOffer) {
	ed := t.Ed
	cursor := ed.Cursor
	ed.Replace(buffer.Pos{}, ed.Buf.End(), o.text)
	ed.SetCursor(cursor, false) // clamped, as after a reload
	t.rec = tabRecovery{key: o.key, gen: ed.Gen()}
	a.follow = true
}

// tabIndex is the index of t among the open tabs, or -1.
func (a *App) tabIndex(t *Tab) int {
	for i, o := range a.tabs {
		if o == t {
			return i
		}
	}
	return -1
}
