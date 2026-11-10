// Package highlight turns text into per-line syntax spans using chroma. It
// knows nothing about the screen: package ui maps a Kind to a colour.
package highlight

import (
	"path/filepath"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Kind is the syntax category of a span.
type Kind int

// The syntax categories.
const (
	Plain Kind = iota
	Keyword
	String
	Comment
	Number
	Type
	Function
	Operator
	Punctuation
	Constant
	Heading
	Emphasis
)

// Span is a byte range [Start, End) of one line and its kind. A line's spans
// are ordered and do not overlap.
type Span struct {
	Start, End int
	Kind       Kind
}

// plainName is the language reported when no lexer applies.
const plainName = "Plain text"

// plainLexer is the name of chroma's plain-text lexer (matched for *.txt),
// which counts as no lexer.
const plainLexer = "plaintext"

// Highlighter holds a language's lexer and the spans last installed for a
// document. A nil *Highlighter, or one without a lexer, is plain text.
type Highlighter struct {
	lexer chroma.Lexer
	lines [][]Span
}

// shebangLexers maps an interpreter's base name in a "#!" line to a lexer
// name, for when chroma's own analysis does not recognise the line.
var shebangLexers = map[string]string{
	"sh": "Bash", "bash": "Bash", "dash": "Bash", "zsh": "Bash", "ksh": "Bash",
	"python": "Python", "python3": "Python",
	"node": "JavaScript",
	"perl": "Perl",
	"ruby": "Ruby",
}

// New picks a lexer by file name, else by chroma's analysis of the first
// line, else by the interpreter named in a "#!" first line. Without one, or
// with chroma's plaintext lexer, the highlighter is plain text.
func New(filename, firstLine string) *Highlighter {
	var l chroma.Lexer
	if filename != "" {
		l = lexers.Match(filename)
	}
	if l == nil && firstLine != "" {
		l = lexers.Analyse(firstLine)
	}
	if l == nil {
		if name, ok := shebangLexers[interpreter(firstLine)]; ok {
			l = lexers.Get(name)
		}
	}
	if l == nil || l.Config().Name == plainLexer {
		return &Highlighter{}
	}
	return &Highlighter{lexer: chroma.Coalesce(l)}
}

// interpreter returns the base name of the program a "#!" line runs, looking
// past "/usr/bin/env"; "" when line is not a shebang.
func interpreter(line string) string {
	rest, ok := strings.CutPrefix(line, "#!")
	if !ok {
		return ""
	}
	words := strings.Fields(rest)
	if len(words) == 0 {
		return ""
	}
	prog := filepath.Base(words[0])
	if prog == "env" {
		if len(words) < 2 {
			return ""
		}
		prog = filepath.Base(words[1])
	}
	return prog
}

// Language is the lexer's name, or "Plain text".
func (h *Highlighter) Language() string {
	if !h.Enabled() {
		return plainName
	}
	return h.lexer.Config().Name
}

// Enabled reports whether a lexer applies.
func (h *Highlighter) Enabled() bool { return h != nil && h.lexer != nil }

// tokeniseOptions keeps the text unchanged so byte offsets line up.
var tokeniseOptions = &chroma.TokeniseOptions{State: "root"}

// Tokenise splits text into per-line spans; only non-Plain spans are kept.
// It is pure: it reads only text and the lexer, never the installed spans,
// so it may run on another goroutine. It returns nil when disabled, on a
// lexer error, or when the lexer panics.
func (h *Highlighter) Tokenise(text string) (lines [][]Span) {
	if !h.Enabled() {
		return nil
	}
	defer func() {
		if recover() != nil {
			lines = nil
		}
	}()
	it, err := h.lexer.Tokenise(tokeniseOptions, text)
	if err != nil {
		return nil
	}
	lines = make([][]Span, strings.Count(text, "\n")+1)
	li, col := 0, 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		kind := kindOf(tok.Type)
		v := tok.Value
		for v != "" && li < len(lines) {
			seg, rest, nl := strings.Cut(v, "\n")
			if kind != Plain && seg != "" {
				lines[li] = addSpan(lines[li], Span{col, col + len(seg), kind})
			}
			col += len(seg)
			if !nl {
				break
			}
			li, col, v = li+1, 0, rest
		}
	}
	return lines
}

// addSpan appends s, merging it into the last span when they touch and share
// a kind.
func addSpan(spans []Span, s Span) []Span {
	if n := len(spans); n > 0 && spans[n-1].End == s.Start && spans[n-1].Kind == s.Kind {
		spans[n-1].End = s.End
		return spans
	}
	return append(spans, s)
}

// kindOf maps a chroma token type to a Kind.
func kindOf(t chroma.TokenType) Kind {
	switch {
	case t == chroma.KeywordType:
		return Type
	case t == chroma.KeywordConstant, t == chroma.NameBuiltin, t == chroma.NameConstant:
		return Constant
	case t.InCategory(chroma.Keyword):
		return Keyword
	case t.InSubCategory(chroma.LiteralString):
		return String
	case t.InCategory(chroma.Comment):
		return Comment
	case t.InSubCategory(chroma.LiteralNumber):
		return Number
	case t.InSubCategory(chroma.NameFunction), t == chroma.NameClass, t == chroma.NameTag:
		return Function
	case t.InCategory(chroma.Operator):
		return Operator
	case t.InCategory(chroma.Punctuation):
		return Punctuation
	case t == chroma.GenericHeading, t == chroma.GenericSubheading:
		return Heading
	case t == chroma.GenericEmph, t == chroma.GenericStrong:
		return Emphasis
	}
	return Plain
}

// Set installs lines as the current spans. It is for the event-loop
// goroutine only.
func (h *Highlighter) Set(lines [][]Span) {
	if h != nil {
		h.lines = lines
	}
}

// Line returns line i's spans clamped to lineLen, so stale spans never reach
// past the line. It is nil when i is out of range or nothing is installed.
func (h *Highlighter) Line(i int, lineLen int) []Span {
	if h == nil || i < 0 || i >= len(h.lines) {
		return nil
	}
	spans := h.lines[i]
	n := len(spans)
	for n > 0 && spans[n-1].Start >= lineLen {
		n--
	}
	if n == 0 {
		return nil
	}
	if spans[n-1].End <= lineLen {
		return spans[:n]
	}
	out := make([]Span, n)
	copy(out, spans[:n])
	out[n-1].End = lineLen
	return out
}
