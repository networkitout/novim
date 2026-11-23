package history

import (
	"testing"

	"github.com/networkitout/novim/internal/buffer"
)

func ins(at buffer.Pos, s string, before, after buffer.Pos) Edit {
	return Edit{Pos: at, Inserted: s, CursorBefore: before, CursorAfter: after}
}

func TestUndoRedoStep(t *testing.T) {
	b := buffer.FromString("hello")
	h := New(b)
	h.Apply(ins(P(0, 5), " a", P(0, 5), P(0, 7)))
	h.Apply(ins(P(0, 7), "b\nc", P(0, 7), P(1, 1)))
	if got := b.String(); got != "hello ab\nc" {
		t.Fatalf("after apply: %q", got)
	}
	pos, ok := h.Undo()
	if !ok || pos != (P(0, 5)) {
		t.Fatalf("Undo = %v, %v", pos, ok)
	}
	if got := b.String(); got != "hello" {
		t.Fatalf("after undo: %q", got)
	}
	pos, ok = h.Redo()
	if !ok || pos != (P(1, 1)) {
		t.Fatalf("Redo = %v, %v", pos, ok)
	}
	if got := b.String(); got != "hello ab\nc" {
		t.Fatalf("after redo: %q", got)
	}
	if _, ok := h.Redo(); ok {
		t.Fatal("second Redo should fail")
	}
}

func TestSealSplitsSteps(t *testing.T) {
	b := buffer.New()
	h := New(b)
	h.Apply(ins(P(0, 0), "a", P(0, 0), P(0, 1)))
	h.Seal()
	h.Apply(ins(P(0, 1), "b", P(0, 1), P(0, 2)))
	h.Undo()
	if got := b.String(); got != "a" {
		t.Fatalf("got %q", got)
	}
	h.Undo()
	if got := b.String(); got != "" {
		t.Fatalf("got %q", got)
	}
	if _, ok := h.Undo(); ok {
		t.Fatal("Undo on empty history should fail")
	}
}

func TestApplyClearsRedo(t *testing.T) {
	b := buffer.New()
	h := New(b)
	h.Apply(ins(P(0, 0), "a", P(0, 0), P(0, 1)))
	h.Undo()
	h.Apply(ins(P(0, 0), "b", P(0, 0), P(0, 1)))
	if _, ok := h.Redo(); ok {
		t.Fatal("Redo should fail after Apply")
	}
}

func TestModifiedTracksSavePoint(t *testing.T) {
	b := buffer.New()
	h := New(b)
	step := func(s string) {
		h.Apply(ins(P(0, 0), s, P(0, 0), P(0, len(s))))
	}
	check := func(want bool) {
		t.Helper()
		if h.Modified() != want {
			t.Fatalf("Modified = %v, want %v", !want, want)
		}
	}
	check(false)
	step("a")
	check(true)
	h.MarkSaved()
	check(false)
	step("b")
	check(true)
	h.Undo()
	check(false)
	h.Undo()
	check(true)
}

func TestSavePointLostAfterDivergence(t *testing.T) {
	b := buffer.New()
	h := New(b)
	h.Apply(ins(P(0, 0), "a", P(0, 0), P(0, 1)))
	h.MarkSaved()
	h.Undo()
	h.Apply(ins(P(0, 0), "z", P(0, 0), P(0, 1)))
	if !h.Modified() {
		t.Fatal("should be modified after divergence")
	}
	h.Undo()
	if !h.Modified() {
		t.Fatal("should stay modified after undoing divergent step")
	}
	h.Redo()
	if !h.Modified() {
		t.Fatal("should stay modified after redo")
	}
}

func TestReplaceEdit(t *testing.T) {
	b := buffer.FromString("one\ntwo\nthree\nfour")
	h := New(b)
	h.Apply(Edit{
		Pos:          P(0, 1),
		Removed:      "ne\ntwo\nth",
		Inserted:     "X\nY",
		CursorBefore: P(0, 1),
		CursorAfter:  P(1, 1),
	})
	if got := b.String(); got != "oX\nYree\nfour" {
		t.Fatalf("after apply: %q", got)
	}
	h.Undo()
	if got := b.String(); got != "one\ntwo\nthree\nfour" {
		t.Fatalf("after undo: %q", got)
	}
	h.Redo()
	if got := b.String(); got != "oX\nYree\nfour" {
		t.Fatalf("after redo: %q", got)
	}
}

// P builds a buffer.Pos.
func P(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }

func TestMarkUnsaved(t *testing.T) {
	b := buffer.FromString("text")
	h := New(b)
	h.MarkUnsaved()
	if !h.Modified() {
		t.Fatal("MarkUnsaved: not modified")
	}
	h.Undo()
	if !h.Modified() {
		t.Error("undo reached the save point")
	}
	h.MarkSaved()
	if h.Modified() {
		t.Error("MarkSaved: still modified")
	}
}
