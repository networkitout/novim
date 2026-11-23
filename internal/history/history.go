// Package history provides undo/redo over a buffer.Buffer. Every text
// mutation goes through History.Apply so that it can be reverted in steps.
package history

import (
	"strings"

	"github.com/networkitout/novim/internal/buffer"
)

// Edit replaces Removed (starting at Pos) with Inserted.
type Edit struct {
	Pos                       buffer.Pos
	Removed, Inserted         string
	CursorBefore, CursorAfter buffer.Pos
}

// History records edits to a buffer as undoable steps. A step is a group of
// edits that undo and redo together.
type History struct {
	b     *buffer.Buffer
	undo  [][]Edit
	redo  [][]Edit
	open  bool // the last step in undo still accepts edits
	saved int  // len(undo) at the last save; -1 when unreachable
}

// New returns a History for b with the current state as the save point.
func New(b *buffer.Buffer) *History { return &History{b: b} }

// endOf returns the position reached by spanning text from start.
func endOf(start buffer.Pos, text string) buffer.Pos {
	n := strings.Count(text, "\n")
	if n == 0 {
		return buffer.Pos{Line: start.Line, Col: start.Col + len(text)}
	}
	return buffer.Pos{Line: start.Line + n, Col: len(text) - strings.LastIndexByte(text, '\n') - 1}
}

// Apply performs e on the buffer and records it in the open step, starting
// one if none is open. It discards the redo stack.
func (h *History) Apply(e Edit) {
	h.b.Delete(e.Pos, endOf(e.Pos, e.Removed))
	h.b.Insert(e.Pos, e.Inserted)
	if h.open {
		last := len(h.undo) - 1
		h.undo[last] = append(h.undo[last], e)
		return
	}
	if len(h.redo) > 0 {
		h.redo = nil
		if h.saved > len(h.undo) {
			h.saved = -1
		}
	}
	h.undo = append(h.undo, []Edit{e})
	h.open = true
}

// Seal closes the open step so the next Apply starts a new one.
func (h *History) Seal() { h.open = false }

// Undo reverts the most recent step and returns the cursor from before its
// first edit.
func (h *History) Undo() (buffer.Pos, bool) {
	h.Seal()
	if len(h.undo) == 0 {
		return buffer.Pos{}, false
	}
	step := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	for i := len(step) - 1; i >= 0; i-- {
		e := step[i]
		h.b.Delete(e.Pos, endOf(e.Pos, e.Inserted))
		h.b.Insert(e.Pos, e.Removed)
	}
	h.redo = append(h.redo, step)
	return step[0].CursorBefore, true
}

// Redo reapplies the most recently undone step and returns the cursor from
// after its last edit.
func (h *History) Redo() (buffer.Pos, bool) {
	h.Seal()
	if len(h.redo) == 0 {
		return buffer.Pos{}, false
	}
	step := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	for _, e := range step {
		h.b.Delete(e.Pos, endOf(e.Pos, e.Removed))
		h.b.Insert(e.Pos, e.Inserted)
	}
	h.undo = append(h.undo, step)
	return step[len(step)-1].CursorAfter, true
}

// MarkSaved records the current state as the save point.
func (h *History) MarkSaved() {
	h.Seal()
	h.saved = len(h.undo)
}

// Modified reports whether the buffer differs from the save point.
func (h *History) Modified() bool { return h.saved != len(h.undo) }

// MarkUnsaved makes the current state differ from the save point and no
// undo or redo reach it again, so the buffer counts as modified until the
// next MarkSaved.
func (h *History) MarkUnsaved() {
	h.Seal()
	h.saved = -1
}
