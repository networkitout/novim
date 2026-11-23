package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/app"
)

func TestExitStatus(t *testing.T) {
	cases := []struct {
		err    error
		status int
		out    string
	}{
		{nil, 0, ""},
		{fmt.Errorf("%w (terminated)", app.ErrShutdown), 1, ""},
		{fmt.Errorf("%w (terminal: EOF)", app.ErrShutdown), 1, ""}, // as for SIGHUP
		{&app.PanicError{Value: "boom", Stack: []byte("goroutine 1 [running]:\n")}, 2,
			"novim crashed: boom\ngoroutine 1 [running]:\n"},
		{errors.New("no tty"), 1, "novim: no tty\n"},
	}
	for _, c := range cases {
		var w bytes.Buffer
		if got := exitStatus(c.err, &w); got != c.status || w.String() != c.out {
			t.Errorf("exitStatus(%v) = %d, %q; want %d, %q", c.err, got, w.String(), c.status, c.out)
		}
	}
}

// A signal becomes one shutdown event, posted again while the queue is full.
func TestForwardSignalsRetries(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	done := make(chan struct{})
	posted := make(chan tcell.Event, 1)
	calls := 0
	post := func(ev tcell.Event) error {
		calls++
		if calls < 3 {
			return errors.New("event queue full")
		}
		posted <- ev
		return nil
	}
	finished := make(chan struct{})
	go func() {
		forwardSignals(post, sigs, done)
		close(finished)
	}()
	sigs <- syscall.SIGTERM
	select {
	case ev := <-posted:
		want := app.ShutdownEvent(syscall.SIGTERM).Data()
		if got := ev.(*tcell.EventInterrupt).Data(); got != want {
			t.Errorf("posted %#v, want %#v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing posted")
	}
	close(done)
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("forwardSignals did not return after done was closed")
	}
	if calls != 3 {
		t.Errorf("post called %d times, want 3", calls)
	}
}

// While the queue stays full the post is retried until the session ends.
func TestForwardSignalsKeepsRetrying(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	done := make(chan struct{})
	calls := make(chan struct{}, 1000)
	post := func(tcell.Event) error {
		calls <- struct{}{}
		return errors.New("event queue full")
	}
	finished := make(chan struct{})
	go func() {
		forwardSignals(post, sigs, done)
		close(finished)
	}()
	sigs <- syscall.SIGHUP
	deadline := time.After(5 * time.Second)
	for n := 0; n < 30; n++ {
		select {
		case <-calls:
		case <-deadline:
			t.Fatalf("gave up after %d posts", n)
		}
	}
	close(done)
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("forwardSignals did not return after done was closed")
	}
}
