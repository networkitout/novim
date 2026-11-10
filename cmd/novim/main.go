// Command novim is a modeless terminal text editor.
package main

import (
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
	"novim/internal/keymap"
)

func main() { os.Exit(run()) }

// run returns the exit status. Every path that opened the screen closes it
// before returning, so the terminal is restored before the process exits.
func run() int {
	s, err := tcell.NewScreen()
	if err == nil {
		err = s.Init()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "novim: %v\n", err)
		return 1
	}
	if err := session(s, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "novim: %v\n", err)
		return 1
	}
	return 0
}

// session runs the editor on an initialised screen and finalises it, also
// when the editor panics.
func session(s tcell.Screen, args []string) error {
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
	cfg, keys, problems := loadConfig(cfgPath)
	a := app.New(s, app.Options{
		ConfigPath: cfgPath,
		StateDir:   stateDir(),
		Config:     cfg,
		Keys:       keys,
		Clipboard:  clipboard.New(tty),
	})

	// Full argument parsing arrives in Task 11. The app starts with one
	// empty tab, which the file replaces.
	if len(args) > 0 {
		if err := a.Open(args[0], 0, 0); err != nil {
			problems = append(problems, fmt.Sprintf("Cannot open %s: %v", args[0], err))
		}
	}
	if len(problems) > 0 {
		a.SetStatus(strings.Join(problems, "; "))
	}
	return a.Run()
}

// loadConfig reads the config file and applies its [keys] overrides. Each
// problem becomes a startup message; the affected settings keep their
// defaults.
func loadConfig(path string) (config.Config, *keymap.Map, []string) {
	var problems []string
	cfg, err := config.Load(path)
	if err != nil {
		problems = append(problems, "Config error: "+err.Error()+", using defaults")
	}
	keys := keymap.Defaults()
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
	return cfg, keys, problems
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
