package app

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// fakeJobs replaces the highlight scheduler's hooks: jobs run inline and
// delays wait until idle is called.
type fakeJobs struct {
	runs   int      // jobs started
	timers []func() // pending delayed calls
}

func syncHooks(a *App) *fakeJobs {
	f := &fakeJobs{}
	a.hl.run = func(job func()) { f.runs++; job() }
	a.hl.after = func(_ time.Duration, fn func()) { f.timers = append(f.timers, fn) }
	return f
}

// idle fires the pending delayed calls, then handles and draws every event
// they (and the jobs they start) post.
func (f *fakeJobs) idle(a *App, s tcell.SimulationScreen) {
	timers := f.timers
	f.timers = nil
	for _, fn := range timers {
		fn()
	}
	drain(a, s)
}

// drain handles every pending event and redraws after each, as Run does.
func drain(a *App, s tcell.SimulationScreen) {
	for s.HasPendingEvent() {
		a.HandleEvent(s.PollEvent())
		a.Draw()
	}
}

// cellFg is the foreground colour at column x of text row y.
func cellFg(a *App, s tcell.SimulationScreen, x, y int) tcell.Color {
	l, _ := a.layout()
	cells, w, _ := s.GetContents()
	fg, _, _ := cells[(l.Text.Y+y)*w+l.Text.X+x].Style.Decompose()
	return fg
}

func TestHighlightAfterEdit(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	f := syncHooks(a)
	mustOpen(t, a, writeFile(t, "a.go", "x := abc\"\n"))
	if fg := cellFg(a, s, 5, 0); fg == tcell.ColorGreen {
		t.Fatalf("before the edit 'a' is already string-coloured")
	}
	press(a, "Right", "Right", "Right", "Right", "Right")
	typeText(a, `"`)
	for x := 5; x <= 9; x++ {
		if fg := cellFg(a, s, x, 0); fg != tcell.ColorGreen {
			t.Errorf("cell %d colour = %v, want green", x, fg)
		}
	}
	if f.runs != 0 || len(f.timers) != 0 {
		t.Errorf("a small buffer used the background: %d jobs, %d timers", f.runs, len(f.timers))
	}
}

// bigGo is a Go source of about 100 KB whose first line is "var s = 1".
func bigGo() string {
	return "var s = 1\n" + strings.Repeat("var x = 1\n", 10*1024)
}

func TestBackgroundHighlight(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	f := syncHooks(a)
	now := fakeClock(a)
	mustOpen(t, a, writeFile(t, "big.go", bigGo()))
	// over 64 KB: the first frame is drawn plain and nothing is tokenised
	if fg := cellFg(a, s, 0, 0); fg == tcell.ColorPurple {
		t.Error("a file over 64 KB was tokenised while opening")
	}
	if f.runs != 0 {
		t.Fatalf("jobs before the idle delay: %d", f.runs)
	}
	*now = now.Add(idleDelay)
	f.idle(a, s)
	if f.runs != 1 || cellFg(a, s, 0, 0) != tcell.ColorPurple {
		t.Fatalf("after the idle delay: %d jobs, 'v' colour %v", f.runs, cellFg(a, s, 0, 0))
	}

	press(a, "Home")
	typeText(a, "//")
	if f.runs != 1 {
		t.Errorf("HandleEvent tokenised: %d jobs", f.runs)
	}
	if fg := cellFg(a, s, 2, 0); fg == tcell.ColorGray {
		t.Error("the edit was coloured before the idle delay")
	}
	if fg := cellFg(a, s, 0, 0); fg != tcell.ColorPurple {
		t.Errorf("old spans not drawn meanwhile: '/' colour %v", fg)
	}
	*now = now.Add(idleDelay / 2)
	f.idle(a, s) // too soon after the last key: waits again
	if f.runs != 1 || len(f.timers) != 1 {
		t.Errorf("idle too soon: %d jobs, %d timers", f.runs, len(f.timers))
	}
	*now = now.Add(idleDelay / 2)
	f.idle(a, s)
	if f.runs != 2 {
		t.Errorf("after the idle delay: %d jobs", f.runs)
	}
	for x := 0; x < 5; x++ {
		if fg := cellFg(a, s, x, 0); fg != tcell.ColorGray {
			t.Errorf("after the delay cell %d colour = %v, want the comment colour", x, fg)
		}
	}
	if len(f.timers) != 0 {
		t.Errorf("up-to-date spans left %d timers", len(f.timers))
	}
}

func TestBackgroundEditDuringJob(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	f := syncHooks(a)
	now := fakeClock(a)
	mustOpen(t, a, writeFile(t, "big.go", bigGo()))
	// run the job but hold back its result while the buffer changes
	var held []tcell.Event
	a.hl.run = func(job func()) {
		f.runs++
		job()
		for s.HasPendingEvent() {
			held = append(held, s.PollEvent())
		}
	}
	*now = now.Add(idleDelay)
	f.idle(a, s)
	if f.runs != 1 || len(held) != 1 {
		t.Fatalf("jobs %d, held results %d", f.runs, len(held))
	}
	press(a, "Home")
	typeText(a, "//")
	*now = now.Add(idleDelay)
	f.idle(a, s)
	if f.runs != 1 {
		t.Errorf("a second job started while one was running: %d", f.runs)
	}
	deliver := func() {
		for _, ev := range held {
			a.HandleEvent(ev)
			a.Draw()
		}
		held = nil
	}
	deliver()
	if fg := cellFg(a, s, 2, 0); fg != tcell.ColorPurple {
		t.Errorf("the stale result was not installed: 'v' colour %v", fg)
	}
	*now = now.Add(idleDelay)
	f.idle(a, s)
	if f.runs != 2 {
		t.Fatalf("no job rescheduled for the newer text: %d", f.runs)
	}
	deliver()
	if fg := cellFg(a, s, 2, 0); fg != tcell.ColorGray {
		t.Errorf("the newer result: 'v' colour %v, want the comment colour", fg)
	}
}

func TestFirstFrameColouredUnder64K(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	f := syncHooks(a)
	src := "var s = 1\n" + strings.Repeat("var x = 1\n", 6000) // 60 KB
	mustOpen(t, a, writeFile(t, "mid.go", src))
	if fg := cellFg(a, s, 0, 0); fg != tcell.ColorPurple {
		t.Errorf("first frame 'v' colour = %v, want purple", fg)
	}
	if f.runs != 0 {
		t.Errorf("jobs = %d", f.runs)
	}
}

func TestReloadKeepsHighlighting(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	syncHooks(a)
	path := writeFile(t, "a.go", "var s = 1\n")
	mustOpen(t, a, path)
	a.reload(a.Active())
	a.Draw()
	if fg := cellFg(a, s, 0, 0); fg != tcell.ColorPurple {
		t.Errorf("after reload 'v' colour = %v", fg)
	}
}

// TestBackgroundHighlightGoroutine uses the real timer and goroutine once,
// for the race detector.
func TestBackgroundHighlightGoroutine(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	mustOpen(t, a, writeFile(t, "big.go", bigGo()))
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
			if s.HasPendingEvent() {
				a.HandleEvent(s.PollEvent())
				a.Draw()
				continue
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitFor("the first colours", func() bool { return cellFg(a, s, 0, 0) == tcell.ColorPurple })
	press(a, "Home")
	typeText(a, "//")
	waitFor("the comment colour", func() bool { return cellFg(a, s, 2, 0) == tcell.ColorGray })
}

func TestNoHighlightOnceOver5MB(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	f := syncHooks(a)
	now := fakeClock(a)
	mustOpen(t, a, writeFile(t, "a.go", "var s = 1\n"))
	a.Active().Ed.SetCursor(a.Active().Ed.Buf.End(), false)
	a.Active().Ed.Paste(strings.Repeat("var x = 1\n", highlightLimit/10+1))
	a.Draw()
	*now = now.Add(idleDelay)
	f.idle(a, s)
	if f.runs != 0 || len(f.timers) != 0 {
		t.Errorf("over 5 MB: %d jobs, %d timers", f.runs, len(f.timers))
	}
	a.Active().Ed.SetCursor(a.Active().Ed.Buf.End(), false)
	a.Exec("move.filestart")
	a.Draw()
	if fg := cellFg(a, s, 0, 0); fg != tcell.ColorPurple {
		t.Errorf("installed spans dropped: 'v' colour %v", fg)
	}
}
