// Package editor is the document model: a buffer with its history, cursor,
// selection and scroll state. Motions and selection live in move.go.
package editor

import (
	"time"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/history"
)

// Motion is a cursor movement command.
type Motion int

// The cursor motions understood by Editor.Move.
const (
	Left Motion = iota
	Right
	Up
	Down
	WordLeft
	WordRight
	LineStart
	LineEnd
	FileStart
	FileEnd
	PageUp
	PageDown
)

// Editor is one open document together with its view state.
type Editor struct {
	Buf    *buffer.Buffer
	Hist   *history.History
	Cursor buffer.Pos
	Anchor buffer.Pos // meaningful only when HasSel
	HasSel bool
	Path   string // "" for an unnamed buffer

	ReadOnly     bool
	CRLF         bool
	FinalNewline bool
	// LoneLineEnding is set for a document loaded from a file that was
	// exactly one line ending: an empty buffer then saves as that one line
	// ending instead of as nothing.
	LoneLineEnding bool

	TabWidth  int  // display width of a tab stop
	UseSpaces bool // indent with spaces rather than tabs
	WrapWidth int  // text columns when soft wrap is on, 0 when off
	PageRows  int  // text rows, set by the app

	// Scroll state: first visible buffer line, visual sub-row within it, and
	// horizontal display offset.
	TopLine, TopSub, LeftCol int

	Now func() time.Time // injectable clock

	desired int // remembered display column for vertical moves; -1 when unset

	lastTyped time.Time // when InsertText last ran, for undo grouping

	gen uint64 // counts changes to the buffer's text
}

// Gen is a counter that every change to the buffer's text, undo and redo
// included, increments. Equal values mean unchanged text.
func (e *Editor) Gen() uint64 { return e.gen }

// New returns an editor holding text, which uses "\n" line endings.
func New(text string) *Editor {
	b := buffer.FromString(text)
	return &Editor{
		Buf:          b,
		Hist:         history.New(b),
		FinalNewline: true,
		TabWidth:     4,
		UseSpaces:    true,
		Now:          time.Now,
		desired:      -1,
	}
}
