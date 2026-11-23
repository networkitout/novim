package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/fileio"
)

// Recovery files keep the unsaved text of named, modified tabs on disk, so
// that a crash, a signal or a lost terminal does not lose it. They are
// written on the event loop: every recoveryInterval, on shutdown and after
// a panic.

// recoveryInterval is how often modified tabs are flushed.
const recoveryInterval = 5 * time.Second

// The dialog buttons offering recovered text. The dialog has no Cancel:
// Esc does nothing, one of the two must be chosen.
const (
	btnRecover = "Recover"
	btnDiscard = "Discard"
)

// ErrShutdown is returned by Run after a ShutdownEvent, or when the
// terminal can no longer be read: recovery files have been written and
// nothing was saved.
var ErrShutdown = errors.New("stopped without saving")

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
	stopped  bool            // a shutdown event or a terminal error arrived
	reason   string          // the signal or the error
}

// stop writes recovery files and makes Run return ErrShutdown, naming
// reason, without asking anything.
func (a *App) stop(reason string) {
	a.Shutdown()
	a.rec.stopped, a.rec.reason, a.quit = true, reason, true
}

// recoveryOffer is recovered text for a tab just opened.
type recoveryOffer struct {
	tab  *Tab
	key  string      // the absolute path the recovery file is for
	file fileio.File // the recovered content, classified as a loaded file
}

// tabRecovery is a tab's recovery file state.
type tabRecovery struct {
	key string // the absolute path this session's recovery file was written for, "" for none
	gen uint64 // the editor's Gen when it was written
	// held is the path of a previous session's recovery file that this tab
	// must not touch: one on offer, or one for a read-only file. The hold
	// lasts while the tab's path is that path.
	held string
	// dropped marks changes the user chose not to save, at Gen dropGen.
	// Only the flush of a quit that completes honours it: until then the
	// quit may be abandoned and the edits are still open.
	dropped bool
	dropGen uint64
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
func (a *App) FlushRecovery() { a.flush(false) }

// flush is FlushRecovery. quitting is set for the last flush of a quit
// that completed: a tab whose changes were dropped with Don't save in it
// then has its recovery file removed instead of written.
func (a *App) flush(quitting bool) {
	if a.opts.StateDir == "" {
		return
	}
	for _, t := range a.tabs {
		a.flushTab(t, quitting)
	}
}

func (a *App) flushTab(t *Tab, quitting bool) {
	key := t.recoveryKey()
	switch {
	case key == "":
		return
	case t.rec.held == key:
		return
	case t.rec.held != "": // Save as moved the tab off the held path
		t.rec.held = ""
	}
	if quitting && t.rec.dropped && t.rec.dropGen == t.Ed.Gen() {
		a.dropRecovery(t, t.Ed.Path)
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

// dropRecovery removes the recovery file this session wrote for t and
// those for paths. A file held by t, or belonging to another open tab, is
// kept; a not-UTF-8 tab removes nothing.
func (a *App) dropRecovery(t *Tab, paths ...string) {
	if a.opts.StateDir == "" || t.NotUTF8 {
		return
	}
	keys := paths
	if t.rec.key != "" {
		keys = append([]string{t.rec.key}, paths...)
	}
	for _, p := range keys {
		if p == "" {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil && !a.recoveryOwned(t, abs) {
			fileio.RemoveRecovery(a.opts.StateDir, abs)
		}
	}
	t.rec.key, t.rec.gen = "", 0
}

// recoveryOwned reports whether the recovery file for abs must be kept for
// t's sake: t holds it, or another open tab has that file, under the same
// path or one leading to it.
func (a *App) recoveryOwned(t *Tab, abs string) bool {
	dir := a.opts.StateDir
	rp := fileio.RecoveryPath(dir, abs)
	same := func(k string) bool { return k != "" && fileio.RecoveryPath(dir, k) == rp }
	if same(t.rec.held) {
		return true
	}
	for _, o := range a.tabs {
		if o != t && (same(o.recoveryKey()) || same(o.rec.key) || same(o.rec.held)) {
			return true
		}
	}
	return false
}

// discardRecovery removes t's recovery files after Don't save and marks
// its changes as dropped, for the flush of the quit, if one completes.
func (a *App) discardRecovery(t *Tab) {
	a.dropRecovery(t, t.Ed.Path)
	t.rec.dropped, t.rec.dropGen = true, t.Ed.Gen()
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
// queued to be offered. For a read-only tab, which cannot be edited, the
// file is held for a later session and the status bar says so.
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
		t.rec.held = key
		a.SetStatus("Unsaved changes from a previous session exist for " + t.Name() + ", but it is read-only")
	default:
		t.rec.held = key // until Recover or Discard
		a.rec.offers = append(a.rec.offers, recoveryOffer{tab: t, key: key, file: f})
	}
}

// offerRecovery opens the dialog for the next queued offer whose tab is
// still open, activating that tab, once no dialog, prompt, menu or help is
// in the way. Draw calls it, so offers queued while opening several files
// are shown one after another. Only Recover or Discard closes the dialog;
// Discard, which deletes the recovered text, answers only to Alt+D and a
// click.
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
		a.askKeys("Unsaved changes from a previous session were found for "+t.Name()+".",
			[]string{btnRecover, btnDiscard}, map[string]string{btnDiscard: "Alt+D"}, map[string]func(){
				btnRecover: func() { a.applyRecovery(t, o) },
				btnDiscard: func() {
					fileio.RemoveRecovery(a.opts.StateDir, o.key)
					t.rec = tabRecovery{}
				},
			})
	}
}

// applyRecovery replaces t's text with the offer's as one undoable edit, so
// the tab is modified and undo brings back the file's text, and takes the
// recovered line endings and final newline, so that saving writes the
// recovered content exactly. The recovery file now belongs to this session
// and stays until the next save.
func (a *App) applyRecovery(t *Tab, o recoveryOffer) {
	ed := t.Ed
	cursor := ed.Cursor
	ed.Replace(buffer.Pos{}, ed.Buf.End(), o.file.Text)
	ed.CRLF, ed.FinalNewline, ed.LoneLineEnding = o.file.CRLF, o.file.FinalNewline, o.file.LoneLineEnding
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
