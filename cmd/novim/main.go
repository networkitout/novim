// Command novim is a modeless terminal text editor.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/app"
	"github.com/networkitout/novim/internal/clipboard"
	"github.com/networkitout/novim/internal/config"
	"github.com/networkitout/novim/internal/fileio"
	"github.com/networkitout/novim/internal/keymap"
)

func main() { os.Exit(run()) }

// run returns the exit status. --version and --help, and reading standard
// input, happen before the screen is created. Every path that opened the
// screen closes it before returning, so the terminal is restored before
// the process exits.
func run() int {
	c, err := parseArgs(os.Args[1:], exists)
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "novim: %v\nTry 'novim --help'.\n", err)
		return 2
	case c.Help:
		fmt.Print(usage)
		return 0
	case c.Version:
		fmt.Printf("novim %s\n", version)
		return 0
	}
	input, err := stdinInput(c.Targets)
	if err != nil {
		fmt.Fprintf(os.Stderr, "novim: %v\n", err)
		return 1
	}
	// Signals are caught from before the terminal is put in raw mode until
	// after it has been restored (session's deferred Fini runs first).
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	defer signal.Stop(sigs)
	s, note, err := newScreen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "novim: %v\n", err)
		return 1
	}
	return exitStatus(session(s, sigs, c.Targets, input, note), os.Stderr)
}

// exitStatus reports how a session ended, on w, once the terminal has been
// restored. A crash is 2 with its stack; a signal or the loss of the
// terminal is 1, silently, since recovery files hold the unsaved text; any
// other error is 1.
func exitStatus(err error, w io.Writer) int {
	var crash *app.PanicError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &crash):
		fmt.Fprintf(w, "novim crashed: %v\n%s", crash.Value, crash.Stack)
		return 2
	case errors.Is(err, app.ErrShutdown):
		return 1
	}
	fmt.Fprintf(w, "novim: %v\n", err)
	return 1
}

// exists reports whether path names something on disk.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// stdinInput reads standard input when a target asks for it and something
// is piped in. Nothing is read, and nil returned, when no target is "-" or
// standard input is a terminal.
func stdinInput(targets []target) ([]byte, error) {
	wanted := false
	for _, t := range targets {
		wanted = wanted || t.Stdin
	}
	if !wanted {
		return nil, nil
	}
	if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		return nil, nil
	}
	return readInput(os.Stdin, fileio.MaxSize)
}

// newScreen creates and initialises the screen. When the terminal type is
// unknown it tries once more as xterm-256color and returns a note saying
// so; if that fails too, the original error is returned.
func newScreen() (tcell.Screen, string, error) {
	s, err := initScreen()
	if err == nil {
		return s, "", nil
	}
	term := os.Getenv("TERM")
	newTerm, ok := fallbackTerm(term, unknownTerm(term, err))
	if !ok || os.Setenv("TERM", newTerm) != nil {
		return nil, "", err
	}
	s, retryErr := initScreen()
	if retryErr != nil {
		return nil, "", err
	}
	return s, fmt.Sprintf("Unknown terminal type %q; using %s", term, newTerm), nil
}

// unknownTerm returns err wrapped in tcell.ErrTermNotFound when term has no
// terminal description. tcell reports that itself only when TERM is empty
// or infocmp is missing: where infocmp exists, its failure for an unknown
// name comes back as a plain error.
func unknownTerm(term string, err error) error {
	if err == nil || term == "" || errors.Is(err, tcell.ErrTermNotFound) {
		return err
	}
	if _, lerr := tcell.LookupTerminfo(term); lerr != nil {
		return fmt.Errorf("%w: %v", tcell.ErrTermNotFound, err)
	}
	return err
}

func initScreen() (tcell.Screen, error) {
	s, err := tcell.NewScreen()
	if err == nil {
		err = s.Init()
	}
	return s, err
}

// session runs the editor on an initialised screen and finalises it, also
// when the editor panics. note, when not empty, is shown at startup.
// Each signal on sigs, also one that arrived before the event loop
// started, makes the editor write its recovery files and stop without
// asking anything.
func session(s tcell.Screen, sigs <-chan os.Signal, targets []target, input []byte, note string) error {
	defer s.Fini()
	done := make(chan struct{})
	go forwardSignals(s.PostEvent, sigs, done)
	defer close(done)
	s.EnableMouse(tcell.MouseDragEvents)
	s.EnablePaste()

	// novim writes OSC 52 itself: tcell's SetClipboard only does so for
	// terminals named xterm*, which excludes tmux and screen.
	var tty io.Writer
	if t, ok := s.Tty(); ok && t != nil {
		tty = t
	}

	cfgPath := config.Path()
	cfg, keys, problems, readOnly := loadConfig(cfgPath)
	a := app.New(s, app.Options{
		ConfigPath: cfgPath,
		StateDir:   fileio.StateDir(),
		Config:     cfg,
		Keys:       keys,
		Clipboard:  clipboard.New(tty),
		Version:    version,
		// a file that failed to load is never overwritten
		ConfigReadOnly: readOnly,
	})

	if msg := openTargets(a, targets, input); msg != "" {
		problems = append([]string{msg}, problems...)
	}
	if note != "" {
		problems = append([]string{note}, problems...)
	}
	if len(problems) > 0 {
		a.SetStatus(strings.Join(problems, "; "))
	}
	return a.Run()
}

// loadConfig reads the config file and applies its [keys] overrides. Each
// problem becomes a startup message; the affected settings keep their
// defaults. readOnly reports that the file failed to load, so the session
// must never write settings over it.
func loadConfig(path string) (cfg config.Config, keys *keymap.Map, problems []string, readOnly bool) {
	cfg, err := config.Load(path)
	readOnly = err != nil
	if err != nil {
		problems = append(problems, "Config error: "+err.Error()+", using defaults")
	}
	keys = keymap.Defaults()
	cmds := make([]string, 0, len(cfg.Keys))
	for c := range cfg.Keys {
		cmds = append(cmds, c)
	}
	sort.Strings(cmds)
	for _, c := range cmds {
		if err := keys.Override(keymap.Command(c), cfg.Keys[c]); err != nil {
			problems = append(problems, "Config error: "+err.Error()+", using defaults")
		}
	}
	return cfg, keys, problems, readOnly
}

// signalRetryDelay is the pause between posts while the event queue is full.
const signalRetryDelay = 20 * time.Millisecond

// forwardSignals posts a shutdown event for each signal on sigs until done
// is closed, retrying while the event queue is full. It never touches the
// editor's state: the event loop does the work.
func forwardSignals(post func(tcell.Event) error, sigs <-chan os.Signal, done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case sig := <-sigs:
			for post(app.ShutdownEvent(sig)) != nil {
				select {
				case <-done:
					return
				case <-time.After(signalRetryDelay):
				}
			}
		}
	}
}
