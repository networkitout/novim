// Package clipboard copies text to the terminal (OSC 52) and the desktop
// clipboard (wl-copy or xclip), always keeping its own copy as a fallback.
package clipboard

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// osc52Limit is the largest text sent to the terminal; many terminals drop
// or truncate longer OSC 52 sequences.
const osc52Limit = 100000

// toolTimeout bounds how long an external clipboard tool may run, and
// toolWaitDelay how long its pipes are waited on after it exits (wl-copy and
// xclip leave a background process that may hold them open).
const (
	toolTimeout   = 2 * time.Second
	toolWaitDelay = 200 * time.Millisecond
)

// Clipboard holds the last copied text and knows how to reach the system
// clipboard. The zero value is an internal-only clipboard: with no TTY and no
// Getenv, LookPath or Run it never leaves the process.
type Clipboard struct {
	TTY      io.Writer                    // where OSC 52 goes; nil disables it
	Getenv   func(string) string          // defaults to os.Getenv
	LookPath func(string) (string, error) // defaults to exec.LookPath
	Run      func(name string, args []string, stdin string) (stdout string, err error)

	text string
}

// New returns a Clipboard writing OSC 52 to tty (nil disables it) and using
// the real environment and external tools.
func New(tty io.Writer) *Clipboard {
	return &Clipboard{TTY: tty, Getenv: os.Getenv, LookPath: exec.LookPath, Run: run}
}

// OSC52 is the terminal sequence that sets the system clipboard to text.
func OSC52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

// Copy stores text, sends it to the terminal when it is small enough, and
// hands it to wl-copy or xclip when a display is available. Errors from the
// terminal or the tools are ignored: the internal copy always works.
func (c *Clipboard) Copy(text string) {
	c.text = text
	if c.TTY != nil && len(text) <= osc52Limit {
		_, _ = io.WriteString(c.TTY, OSC52(text))
	}
	switch {
	case c.available("WAYLAND_DISPLAY", "wl-copy"):
		_, _ = c.Run("wl-copy", nil, text)
	case c.available("DISPLAY", "xclip"):
		_, _ = c.Run("xclip", []string{"-selection", "clipboard"}, text)
	}
}

// Paste returns the desktop clipboard's text, or the last copied text when
// there is no desktop clipboard, it fails or it is empty.
func (c *Clipboard) Paste() string {
	var out string
	var err error
	switch {
	case c.available("WAYLAND_DISPLAY", "wl-paste"):
		out, err = c.Run("wl-paste", []string{"--no-newline"}, "")
	case c.available("DISPLAY", "xclip"):
		out, err = c.Run("xclip", []string{"-selection", "clipboard", "-o"}, "")
	default:
		return c.text
	}
	if err != nil || out == "" {
		return c.text
	}
	return out
}

// available reports whether the environment variable env is set and the
// tool can be found.
func (c *Clipboard) available(env, tool string) bool {
	if c.Getenv == nil || c.LookPath == nil || c.Run == nil || c.Getenv(env) == "" {
		return false
	}
	_, err := c.LookPath(tool)
	return err == nil
}

// run executes name and returns its standard output. With stdin (a copy
// tool) the output is discarded rather than captured, so the call returns
// when the tool exits even if it leaves a background process behind;
// without stdin (a paste tool) the output is captured. Standard error is
// always discarded so nothing reaches the terminal.
func run(name string, args []string, stdin string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), toolTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = toolWaitDelay
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
		return "", cmd.Run()
	}
	out, err := cmd.Output()
	return string(out), err
}
