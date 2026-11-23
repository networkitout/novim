package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/networkitout/novim/internal/clipboard"
	"github.com/networkitout/novim/internal/config"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

// newTestApp returns an App on a w x h simulation screen with default
// settings, config and state paths inside a temporary directory. Its
// clipboard writes OSC 52 to a buffer (see ttyOutput) and never runs
// external tools.
func newTestApp(t *testing.T, w, h int) (*App, tcell.SimulationScreen) {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(w, h)
	dir := t.TempDir()
	a := New(s, Options{
		ConfigPath: filepath.Join(dir, "config.toml"),
		StateDir:   filepath.Join(dir, "state"),
		Config:     config.Default(),
		Keys:       keymap.Defaults(),
		Clipboard: &clipboard.Clipboard{
			TTY:    &bytes.Buffer{},
			Getenv: func(string) string { return "" },
		},
	})
	return a, s
}

// press sends each named key as the terminal would and redraws, as Run does.
func press(a *App, names ...string) {
	for _, n := range names {
		ev := ui.ParseKey(n)
		if ev == nil {
			panic("press: invalid key name " + n)
		}
		a.HandleEvent(ev)
		a.Draw()
	}
}

// typeText sends s one rune at a time as plain key events and redraws.
func typeText(a *App, s string) {
	for _, r := range s {
		a.HandleEvent(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
		a.Draw()
	}
}

// screenLines returns each row's text with trailing spaces trimmed.
func screenLines(s tcell.SimulationScreen) []string {
	cells, w, h := s.GetContents()
	out := make([]string, h)
	for y := 0; y < h; y++ {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			str := string(cells[y*w+x].Runes)
			sb.WriteString(str)
			if uniseg.StringWidth(str) == 2 {
				x++
			}
		}
		out[y] = strings.TrimRight(sb.String(), " ")
	}
	return out
}

// statusRow returns the last screen row.
func statusRow(s tcell.SimulationScreen) string {
	l := screenLines(s)
	return l[len(l)-1]
}

// writeFile creates name with content in a temporary directory and returns
// its path.
func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// ttyOutput returns what the app's clipboard has written to the terminal.
func ttyOutput(a *App) string {
	return a.opts.Clipboard.TTY.(*bytes.Buffer).String()
}
