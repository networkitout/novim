package editor

import (
	"testing"

	"github.com/networkitout/novim/internal/buffer"
)

func TestGenCountsTextChanges(t *testing.T) {
	e := New("one two\nthree")
	steps := []struct {
		name string
		do   func()
	}{
		{"type", func() { e.InsertText("x") }},
		{"backspace", func() { e.Backspace() }},
		{"paste", func() { e.Paste("p") }},
		{"replace all", func() {
			e.ReplaceAll([][2]buffer.Pos{{pos(0, 0), pos(0, 1)}}, "Q")
		}},
		{"indent", func() { e.Indent() }},
		{"undo", func() { e.Undo() }},
		{"redo", func() { e.Redo() }},
	}
	for _, s := range steps {
		before := e.Gen()
		s.do()
		if e.Gen() == before {
			t.Errorf("%s did not change Gen (still %d)", s.name, before)
		}
	}
	before := e.Gen()
	e.Move(Down, false)
	e.Move(Right, true)
	e.SetCursor(pos(0, 2), false)
	e.SelectAll()
	if e.Gen() != before {
		t.Errorf("cursor moves changed Gen: %d -> %d", before, e.Gen())
	}
	e.ClearSelection()
	e.Undo()
	e.Undo()
	e.Undo()
	e.Undo()
	e.Undo()
	e.Undo()
	before = e.Gen()
	if e.Undo() {
		t.Fatal("expected the undo stack to be empty")
	}
	if e.Gen() != before {
		t.Error("an empty Undo changed Gen")
	}
}
