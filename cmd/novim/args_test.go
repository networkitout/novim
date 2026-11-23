package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/app"
	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/config"
)

func TestParseArgs(t *testing.T) {
	none := func(string) bool { return false }
	cases := []struct {
		args   []string
		exists func(string) bool
		want   cli
	}{
		{[]string{"a.txt:42"}, none, cli{Targets: []target{{Path: "a.txt", Line: 42}}}},
		{[]string{"a.txt:42:7"}, none, cli{Targets: []target{{Path: "a.txt", Line: 42, Col: 7}}}},
		{[]string{"a:b.txt"}, none, cli{Targets: []target{{Path: "a:b.txt"}}}},
		{[]string{"x:9"}, func(p string) bool { return p == "x:9" }, cli{Targets: []target{{Path: "x:9"}}}},
		{[]string{"x:9:3"}, func(p string) bool { return p == "x:9" }, cli{Targets: []target{{Path: "x:9", Line: 3}}}},
		{[]string{"a:1:2:3"}, none, cli{Targets: []target{{Path: "a:1", Line: 2, Col: 3}}}},
		{[]string{"a.txt:"}, none, cli{Targets: []target{{Path: "a.txt:"}}}},
		{[]string{":42"}, none, cli{Targets: []target{{Path: ":42"}}}},
		{[]string{"a.txt:0"}, none, cli{Targets: []target{{Path: "a.txt"}}}},
		{[]string{"-"}, none, cli{Targets: []target{{Stdin: true}}}},
		{[]string{"--", "-weird"}, none, cli{Targets: []target{{Path: "-weird"}}}},
		{[]string{"--", "--version"}, none, cli{Targets: []target{{Path: "--version"}}}},
		{[]string{"a", "b:2"}, none, cli{Targets: []target{{Path: "a"}, {Path: "b", Line: 2}}}},
		{[]string{"--version"}, none, cli{Version: true}},
		{[]string{"--help"}, none, cli{Help: true}},
		{[]string{"-h"}, none, cli{Help: true}},
		{nil, none, cli{}},
	}
	for _, tc := range cases {
		got, err := parseArgs(tc.args, tc.exists)
		if err != nil {
			t.Errorf("%q: %v", tc.args, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q = %+v, want %+v", tc.args, got, tc.want)
		}
	}
	for _, bad := range []string{"--bogus", "-x"} {
		_, err := parseArgs([]string{"a.txt", bad}, none)
		if err == nil || err.Error() != "unknown option: "+bad {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}

func TestUsage(t *testing.T) {
	for _, line := range []string{
		"novim [options] [file[:line[:col]] ...]",
		"novim -            read standard input into an unnamed buffer",
		"novim --version",
		"novim --help",
	} {
		if !strings.Contains(usage, line+"\n") {
			t.Errorf("usage lacks %q", line)
		}
	}
}

func TestFallbackTerm(t *testing.T) {
	notFound := fmt.Errorf("loading: %w", tcell.ErrTermNotFound)
	if term, ok := fallbackTerm("xterm-weird", notFound); !ok || term != "xterm-256color" {
		t.Errorf("xterm-weird = %q, %v", term, ok)
	}
	for _, tc := range []struct {
		term string
		err  error
	}{
		{"", notFound},
		{"dumb", notFound},
		{"xterm-weird", errors.New("no tty")},
		{"xterm-weird", nil},
	} {
		if _, ok := fallbackTerm(tc.term, tc.err); ok {
			t.Errorf("fallbackTerm(%q, %v) = ok", tc.term, tc.err)
		}
	}
}

func TestUnknownTerm(t *testing.T) {
	plain := errors.New("couldn't open terminfo")
	if err := unknownTerm("novim-no-such-term", plain); !errors.Is(err, tcell.ErrTermNotFound) {
		t.Errorf("unknown term: %v", err)
	}
	if err := unknownTerm("xterm-256color", plain); err != plain {
		t.Errorf("known term: %v", err)
	}
	if err := unknownTerm("", plain); err != plain {
		t.Errorf("empty TERM: %v", err)
	}
	if term, ok := fallbackTerm("novim-no-such-term", unknownTerm("novim-no-such-term", plain)); !ok || term != "xterm-256color" {
		t.Errorf("fallback = %q, %v", term, ok)
	}
}

func TestReadInput(t *testing.T) {
	data, err := readInput(strings.NewReader("hello"), 5)
	if err != nil || string(data) != "hello" {
		t.Errorf("at the limit: %q, %v", data, err)
	}
	if _, err := readInput(strings.NewReader("hello!"), 5); !errors.Is(err, errInputTooLarge) {
		t.Errorf("over the limit: err = %v", err)
	}
	if errInputTooLarge.Error() != "standard input is too large" {
		t.Errorf("message = %q", errInputTooLarge)
	}
}

func newApp(t *testing.T) *app.App {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(60, 8)
	return app.New(s, app.Options{Config: config.Default()})
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpenTargets(t *testing.T) {
	a := newApp(t)
	dir := t.TempDir()
	other := t.TempDir()
	p := writeFile(t, "a.txt", "one\ntwo\n")
	q := writeFile(t, "b.txt", "b\n")
	msg := openTargets(a, []target{{Path: dir}, {Path: p, Line: 2, Col: 2}, {Path: other}, {Path: q}}, nil)
	if !strings.HasPrefix(msg, "Cannot open "+dir+": ") {
		t.Errorf("status = %q", msg)
	}
	ed := a.Active().Ed
	if a.ActiveIndex() != 0 || ed.Path != p || ed.Cursor != (buffer.Pos{Line: 1, Col: 1}) {
		t.Errorf("active %d %q cursor %v", a.ActiveIndex(), ed.Path, ed.Cursor)
	}
}

func TestOpenTargetsSameFileTwice(t *testing.T) {
	a := newApp(t)
	p := writeFile(t, "a.txt", "one\ntwo\n")
	link := filepath.Join(t.TempDir(), "link.txt")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if msg := openTargets(a, []target{{Path: p}, {Path: p, Line: 2}, {Path: link}}, nil); msg != "" {
		t.Errorf("status = %q", msg)
	}
	a.Activate(1) // out of range with one tab: nothing happens
	if a.ActiveIndex() != 0 || a.Active().Ed.Path != p {
		t.Errorf("active %d %q: the file opened in more than one tab", a.ActiveIndex(), a.Active().Ed.Path)
	}
}

func TestOpenTargetsNoneOpened(t *testing.T) {
	a := newApp(t)
	msg := openTargets(a, []target{{Path: t.TempDir()}}, nil)
	if !strings.HasPrefix(msg, "Cannot open ") {
		t.Errorf("status = %q", msg)
	}
	if ed := a.Active().Ed; ed.Path != "" || ed.Buf.String() != "" {
		t.Errorf("active = %q %q", ed.Path, ed.Buf.String())
	}
	if msg := openTargets(newApp(t), nil, nil); msg != "" {
		t.Errorf("no targets: %q", msg)
	}
}

func TestOpenTargetsStdin(t *testing.T) {
	a := newApp(t)
	p := writeFile(t, "a.txt", "x\n")
	msg := openTargets(a, []target{{Stdin: true}, {Path: p}}, []byte("hi\n"))
	if msg != "" {
		t.Errorf("status = %q", msg)
	}
	ed := a.Active().Ed
	if a.ActiveIndex() != 0 || ed.Path != "" || ed.Buf.String() != "hi" || !ed.Modified() {
		t.Errorf("active %d %q %q modified %v", a.ActiveIndex(), ed.Path, ed.Buf.String(), ed.Modified())
	}
	a.Activate(1)
	if a.Active().Ed.Path != p {
		t.Errorf("second tab = %q", a.Active().Ed.Path)
	}
}
