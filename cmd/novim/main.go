// Command novim is a modeless terminal text editor.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"

	"novim/internal/app"
	"novim/internal/clipboard"
	"novim/internal/config"
	"novim/internal/fileio"
	"novim/internal/keymap"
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
	s, note, err := newScreen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "novim: %v\n", err)
		return 1
	}
	if err := session(s, c.Targets, input, note); err != nil {
		fmt.Fprintf(os.Stderr, "novim: %v\n", err)
		return 1
	}
	return 0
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
func session(s tcell.Screen, targets []target, input []byte, note string) error {
	defer s.Fini()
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
		StateDir:   stateDir(),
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

// stateDir is $XDG_STATE_HOME/novim, else ~/.local/state/novim.
func stateDir() string {
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "novim")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "state", "novim")
}
