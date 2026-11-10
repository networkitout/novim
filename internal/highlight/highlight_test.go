package highlight

import (
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2"
)

func TestDetect(t *testing.T) {
	cases := []struct {
		name, first, want string
		enabled           bool
	}{
		{"a.go", "", "Go", true},
		{"x.yaml", "", "YAML", true},
		{"script", "#!/bin/bash", "Bash", true},
		{"tool", "#!/usr/bin/env python3", "Python", true},
		{"run", "#!/usr/bin/env node", "JavaScript", true},
		{"run", "#!/bin/zsh -e", "Bash", true},
		{"notes", "hello", "Plain text", false},
		{"notes.txt", "", "Plain text", false}, // chroma's plaintext lexer counts as none
		{"", "", "Plain text", false},
	}
	for _, tc := range cases {
		h := New(tc.name, tc.first)
		if got := h.Language(); got != tc.want {
			t.Errorf("New(%q, %q).Language() = %q, want %q", tc.name, tc.first, got, tc.want)
		}
		if got := h.Enabled(); got != tc.enabled {
			t.Errorf("New(%q, %q).Enabled() = %v, want %v", tc.name, tc.first, got, tc.enabled)
		}
	}
}

func TestShebangTable(t *testing.T) {
	cases := map[string]string{
		"#!/bin/sh":           "Bash",
		"#!/usr/bin/env dash": "Bash",
		"#!/bin/ksh":          "Bash",
		"#!/usr/bin/python":   "Python",
		"#!/usr/bin/env perl": "Perl",
		"#!/usr/bin/env ruby": "Ruby",
		"#!":                  "Plain text",
		"# not a shebang":     "Plain text",
	}
	for first, want := range cases {
		if got := New("noext", first).Language(); got != want {
			t.Errorf("New(noext, %q).Language() = %q, want %q", first, got, want)
		}
	}
}

// has reports whether spans contains exactly {start, end, kind}.
func has(spans []Span, start, end int, kind Kind) bool {
	for _, s := range spans {
		if s.Start == start && s.End == end && s.Kind == kind {
			return true
		}
	}
	return false
}

func TestGoSpans(t *testing.T) {
	h := New("a.go", "")
	src := "package main // hi\nvar s = \"x\""
	h.Set(h.Tokenise(src))
	l0, l1 := h.Line(0, 18), h.Line(1, 11)
	if !has(l0, 0, 7, Keyword) || !has(l0, 13, 18, Comment) {
		t.Errorf("line 0 spans = %+v", l0)
	}
	if !has(l1, 0, 3, Keyword) || !has(l1, 8, 11, String) {
		t.Errorf("line 1 spans = %+v", l1)
	}
	for i, spans := range [][]Span{l0, l1} {
		prev := 0
		for _, s := range spans {
			if s.Kind == Plain {
				t.Errorf("line %d stores a Plain span %+v", i, s)
			}
			if s.Start < prev || s.End <= s.Start {
				t.Errorf("line %d spans not ordered and non-empty: %+v", i, spans)
			}
			prev = s.End
		}
	}
}

func TestKinds(t *testing.T) {
	h := New("a.go", "")
	src := "func f() int { return 42 + nil }"
	h.Set(h.Tokenise(src))
	spans := h.Line(0, len(src))
	want := []struct {
		find string // the token is the first n bytes of the first match
		n    int
		kind Kind
	}{
		{"func", 4, Keyword}, {"f(", 1, Function}, {"int", 3, Type}, {"42", 2, Number},
		{"+", 1, Operator}, {"nil", 3, Constant}, {"{", 1, Punctuation},
	}
	for _, w := range want {
		i := strings.Index(src, w.find)
		if !has(spans, i, i+w.n, w.kind) {
			t.Errorf("%q: want kind %d at [%d,%d); spans = %+v", w.find, w.kind, i, i+w.n, spans)
		}
	}
	md := New("a.md", "")
	md.Set(md.Tokenise("# Title\nan *em* and **st** x"))
	if s := md.Line(0, 7); !has(s, 0, 7, Heading) {
		t.Errorf("markdown heading spans = %+v", s)
	}
	if s := md.Line(1, 21); !has(s, 3, 7, Emphasis) || !has(s, 12, 18, Emphasis) {
		t.Errorf("markdown emphasis spans = %+v", s)
	}
}

func TestMultiLineTokenSplit(t *testing.T) {
	h := New("a.go", "")
	h.Set(h.Tokenise("/* a\nb */"))
	if s := h.Line(0, 4); !has(s, 0, 4, Comment) {
		t.Errorf("line 0 spans = %+v", s)
	}
	if s := h.Line(1, 4); !has(s, 0, 4, Comment) {
		t.Errorf("line 1 spans = %+v", s)
	}
}

func TestClampStale(t *testing.T) {
	h := New("a.go", "")
	h.Set(h.Tokenise("package main // hi"))
	spans := h.Line(0, 3)
	if len(spans) == 0 {
		t.Fatal("no spans for the clamped line")
	}
	for _, s := range spans {
		if s.End > 3 || s.Start >= s.End {
			t.Errorf("span %+v not clamped to 3", s)
		}
	}
}

func TestOutOfRange(t *testing.T) {
	h := New("a.go", "")
	h.Set(h.Tokenise("package main"))
	if s := h.Line(999, 10); s != nil {
		t.Errorf("Line(999) = %+v, want nil", s)
	}
	if s := h.Line(-1, 10); s != nil {
		t.Errorf("Line(-1) = %+v, want nil", s)
	}
	if s := New("a.go", "").Line(0, 10); s != nil {
		t.Errorf("Line before Set = %+v, want nil", s)
	}
	var nilH *Highlighter
	if nilH.Enabled() || nilH.Language() != "Plain text" || nilH.Line(0, 1) != nil {
		t.Error("a nil Highlighter should act as plain text")
	}
}

func TestPlainTokeniseIsNil(t *testing.T) {
	if got := New("notes", "hello").Tokenise("hello"); got != nil {
		t.Errorf("plain Tokenise = %+v, want nil", got)
	}
}

func TestTokeniseIsPure(t *testing.T) {
	h := New("a.go", "")
	h.Set(h.Tokenise("package main"))
	before := h.Line(0, 12)
	_ = h.Tokenise("var x = 1")
	if after := h.Line(0, 12); len(before) == 0 || len(after) != len(before) || after[0] != before[0] {
		t.Errorf("Tokenise changed the installed spans: %+v -> %+v", before, after)
	}
}

// TestTokeniseSpeed guards against a quadratic split: 1 MB of Go code must
// tokenise well inside the background budget.
func TestTokeniseSpeed(t *testing.T) {
	src := strings.Repeat("func f(a int) string { return \"x\" } // c\n", 1<<20/42)
	h := New("a.go", "")
	start := time.Now()
	lines := h.Tokenise(src)
	d := time.Since(start)
	t.Logf("tokenised %d bytes in %v", len(src), d)
	if len(lines) < strings.Count(src, "\n") {
		t.Fatalf("got %d lines", len(lines))
	}
	if d > 5*time.Second && !raceEnabled {
		t.Errorf("Tokenise of 1 MB took %v", d)
	}
}

// panicLexer is a lexer whose tokeniser panics.
type panicLexer struct{ chroma.Lexer }

func (panicLexer) Tokenise(*chroma.TokeniseOptions, string) (chroma.Iterator, error) {
	return func() chroma.Token { panic("lexer bug") }, nil
}

func TestTokeniseRecoversFromPanic(t *testing.T) {
	h := &Highlighter{lexer: panicLexer{}}
	if got := h.Tokenise("x"); got != nil {
		t.Errorf("Tokenise = %+v, want nil", got)
	}
}
