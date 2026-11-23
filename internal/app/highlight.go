package app

import (
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/highlight"
)

// Highlighting never delays typing. Draw tokenises a small buffer whose
// spans are out of date before drawing it; a larger one is tokenised on a
// background goroutine once no input has arrived for idleDelay, and until
// the result comes back the old spans are drawn, clamped to each line.
const (
	idleDelay = 150 * time.Millisecond
	// syncLimit is the largest text Draw tokenises itself.
	syncLimit = 16 << 10
	// openSyncLimit is the largest text tokenised while opening a file, so
	// that its first frame is coloured.
	openSyncLimit = 64 << 10
	// highlightLimit is the largest text that is highlighted at all.
	highlightLimit = 5 << 20
)

// hlScheduler runs background tokenising. run and after are seams: tests
// replace them with synchronous versions.
type hlScheduler struct {
	run   func(job func())                // starts a tokenise job
	after func(d time.Duration, f func()) // calls f once d has passed

	lastInput time.Time // when the last key, mouse, paste or resize event arrived
	waiting   bool      // an idle check is scheduled
}

func newScheduler() hlScheduler {
	return hlScheduler{
		run:   func(job func()) { go job() },
		after: func(d time.Duration, f func()) { time.AfterFunc(d, f) },
	}
}

// tabHighlight is a tab's highlighting state.
type tabHighlight struct {
	h    *highlight.Highlighter // nil when highlighting is off
	gen  uint64                 // the editor's Gen when the installed spans were computed
	have bool                   // spans have been installed
	busy bool                   // a background job for this tab is running
}

// idleEvent is the data of the interrupt the idle timer posts.
type idleEvent struct{}

// tokenised is the data of the interrupt a finished job posts.
type tokenised struct {
	tab   *Tab
	h     *highlight.Highlighter
	gen   uint64
	lines [][]highlight.Span
}

// attachHighlighter gives t a highlighter for its path and first line, or
// none when the text is over highlightLimit, which the status bar reports.
// Text up to openSyncLimit is tokenised at once. A running job keeps the
// tab busy; its result is dropped because it is for the old highlighter.
func (a *App) attachHighlighter(t *Tab) {
	t.hl = tabHighlight{busy: t.hl.busy}
	if t.tooBig() {
		a.SetStatus("Highlighting off (file over 5 MB)")
		return
	}
	t.hl.h = highlight.New(t.Ed.Path, t.Ed.Buf.Line(0))
	if t.hl.h.Enabled() && textSize(t.Ed.Buf, openSyncLimit) <= openSyncLimit {
		t.install(t.hl.h.Tokenise(t.Ed.Buf.String()), t.Ed.Gen())
	}
}

// tooBig reports whether t's text is over highlightLimit. Nothing is then
// tokenised; spans already installed stay, clamped to each line.
func (t *Tab) tooBig() bool { return textSize(t.Ed.Buf, highlightLimit) > highlightLimit }

func (t *Tab) install(lines [][]highlight.Span, gen uint64) {
	t.hl.h.Set(lines)
	t.hl.gen, t.hl.have = gen, true
}

// stale reports whether t is highlighted and its spans are out of date.
func (t *Tab) stale() bool {
	return t.hl.h.Enabled() && (!t.hl.have || t.hl.gen != t.Ed.Gen())
}

// refreshHighlight brings t's spans up to date before a draw when its text
// is small, and otherwise makes sure an idle check is scheduled. Text over
// highlightLimit is never tokenised.
func (a *App) refreshHighlight(t *Tab) {
	if !t.stale() || t.tooBig() {
		return
	}
	if textSize(t.Ed.Buf, syncLimit) <= syncLimit {
		t.install(t.hl.h.Tokenise(t.Ed.Buf.String()), t.Ed.Gen())
		return
	}
	if !t.hl.busy {
		a.scheduleIdle(idleDelay)
	}
}

// textSize is the length of b's text, counted only until it passes limit.
func textSize(b *buffer.Buffer, limit int) int {
	n := b.LineCount() - 1
	for i := 0; i < b.LineCount() && n <= limit; i++ {
		n += len(b.Line(i))
	}
	return n
}

// scheduleIdle posts an idle event after d unless one is already due.
func (a *App) scheduleIdle(d time.Duration) {
	if a.hl.waiting {
		return
	}
	a.hl.waiting = true
	s := a.screen
	a.hl.after(d, func() { post(s, tcell.NewEventInterrupt(idleEvent{})) })
}

// onIdle starts a job for the active tab once no input has arrived for
// idleDelay, or waits for the rest of the delay.
func (a *App) onIdle() {
	a.hl.waiting = false
	t := a.Active()
	if !t.stale() || t.hl.busy || t.tooBig() {
		return
	}
	if wait := idleDelay - a.now().Sub(a.hl.lastInput); wait > 0 {
		a.scheduleIdle(wait)
		return
	}
	t.hl.busy = true
	job := tokenised{tab: t, h: t.hl.h, gen: t.Ed.Gen()}
	text := t.Ed.Buf.String() // an immutable snapshot
	s := a.screen
	a.hl.run(func() {
		job.lines = job.h.Tokenise(text)
		post(s, tcell.NewEventInterrupt(&job))
	})
}

// onTokenised installs a job's result unless the tab has a new highlighter
// or newer spans since. The next Draw schedules another job if the text
// changed meanwhile.
func (a *App) onTokenised(r *tokenised) {
	t := r.tab
	t.hl.busy = false
	if t.hl.h != r.h || (t.hl.have && r.gen < t.hl.gen) {
		return
	}
	t.install(r.lines, r.gen)
}

// post delivers ev to the event loop, retrying while the queue is full. In
// the editor it runs on timer and job goroutines, never on the event loop
// itself (tests that run jobs inline post into a queue that is never full).
func post(s tcell.Screen, ev tcell.Event) {
	for s.PostEvent(ev) != nil {
		time.Sleep(10 * time.Millisecond)
	}
}
