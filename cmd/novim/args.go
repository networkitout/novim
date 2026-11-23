package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/app"
)

// version is what --version prints.
var version = "0.1.0"

// usage is what --help prints.
const usage = `novim [options] [file[:line[:col]] ...]
novim -            read standard input into an unnamed buffer
novim --version
novim --help
`

// target is one file to open: a path with an optional 1-based line and
// display column (0 when unset), or standard input.
type target struct {
	Path      string
	Line, Col int
	Stdin     bool
}

// cli is the parsed command line.
type cli struct {
	Targets       []target
	Version, Help bool
}

// parseArgs parses the arguments after the program name. "--version",
// "--help" and "-h" are the options, "-" is standard input and "--" ends
// the options; any other argument starting with "-" is an error. A file
// argument may end in ":line" or ":line:col" unless exists reports that the
// whole argument names a file.
func parseArgs(args []string, exists func(string) bool) (cli, error) {
	var c cli
	options := true
	for _, arg := range args {
		switch {
		case arg == "-":
			c.Targets = append(c.Targets, target{Stdin: true})
		case options && arg == "--":
			options = false
		case options && arg == "--version":
			c.Version = true
		case options && (arg == "--help" || arg == "-h"):
			c.Help = true
		case options && strings.HasPrefix(arg, "-"):
			return cli{}, fmt.Errorf("unknown option: %s", arg)
		default:
			c.Targets = append(c.Targets, fileTarget(arg, exists))
		}
	}
	return c, nil
}

// fileTarget splits up to two trailing ":digits" groups off arg, as line
// and column, unless arg (or, for two groups, arg without the last one)
// names an existing file.
func fileTarget(arg string, exists func(string) bool) target {
	if exists(arg) {
		return target{Path: arg}
	}
	rest, last, ok := cutNumber(arg)
	if !ok {
		return target{Path: arg}
	}
	if head, line, ok := cutNumber(rest); ok && !exists(rest) {
		return target{Path: head, Line: line, Col: last}
	}
	return target{Path: rest, Line: last}
}

// cutNumber splits s as "head:n" with a non-empty head and n made of
// digits.
func cutNumber(s string) (head string, n int, ok bool) {
	i := strings.LastIndexByte(s, ':')
	if i <= 0 || i == len(s)-1 {
		return s, 0, false
	}
	for _, r := range s[i+1:] {
		if r < '0' || r > '9' {
			return s, 0, false
		}
	}
	n, err := strconv.Atoi(s[i+1:])
	if err != nil {
		return s, 0, false
	}
	return s[:i], n, true
}

// errInputTooLarge is returned by readInput for input over the limit.
var errInputTooLarge = errors.New("standard input is too large")

// readInput reads all of r, failing with errInputTooLarge when it holds
// more than limit bytes.
func readInput(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errInputTooLarge
	}
	return data, nil
}

// fallbackTerm reports whether a screen that failed with err should be
// tried again with TERM set to xterm-256color: the terminal type is unknown
// and TERM names one, other than dumb.
func fallbackTerm(term string, err error) (newTerm string, ok bool) {
	if !errors.Is(err, tcell.ErrTermNotFound) || term == "" || term == "dumb" {
		return "", false
	}
	return "xterm-256color", true
}

// openTargets opens each target in a tab; standard input, which can be read
// only once, is opened from input for its first target only. Every target is
// tried; the first that opened is made active. It returns the status
// message for the first failure, or "".
func openTargets(a *app.App, targets []target, input []byte) string {
	msg := ""
	first := -1
	stdinDone := false
	for _, t := range targets {
		var err error
		switch {
		case t.Stdin && stdinDone:
			continue
		case t.Stdin:
			stdinDone = true
			a.OpenStdin(input)
		default:
			err = a.Open(t.Path, t.Line, t.Col)
		}
		if err != nil {
			if msg == "" {
				msg = fmt.Sprintf("Cannot open %s: %v", t.Path, err)
			}
			continue
		}
		if first < 0 {
			first = a.ActiveIndex()
		}
	}
	if first >= 0 {
		a.Activate(first)
	}
	return msg
}
