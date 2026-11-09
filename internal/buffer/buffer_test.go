package buffer

import "testing"

func TestInsertMultiLine(t *testing.T) {
	b := FromString("hello")
	end := b.Insert(Pos{0, 2}, "X\nY")
	if b.String() != "heX\nYllo" || end != (Pos{1, 1}) {
		t.Fatal(b.String(), end)
	}
}

func TestDeleteAcrossLines(t *testing.T) {
	b := FromString("ab\ncd\nef")
	got := b.Delete(Pos{0, 1}, Pos{2, 1})
	if got != "b\ncd\ne" || b.String() != "af" {
		t.Fatal(got, b.String())
	}
}

func TestInsertDeleteRoundTrip(t *testing.T) {
	orig := "one\ntwo\nthree"
	b := FromString(orig)
	p := Pos{1, 1}
	text := "A\nBB\nC"
	end := b.Insert(p, text)
	if got := b.Delete(p, end); got != text || b.String() != orig {
		t.Fatalf("got %q, buffer %q", got, b.String())
	}
}

func TestEmpty(t *testing.T) {
	b := New()
	if b.LineCount() != 1 || b.Line(0) != "" || b.End() != (Pos{0, 0}) {
		t.Fatal(b.LineCount(), b.Line(0), b.End())
	}
	if FromString("").LineCount() != 1 {
		t.Fatal("FromString(\"\") should have one line")
	}
}

func TestClamp(t *testing.T) {
	b := FromString("e\u0301") // 'e' + combining accent, 3 bytes
	if b.Clamp(Pos{99, 99}) != b.End() {
		t.Fatal(b.Clamp(Pos{99, 99}), b.End())
	}
	if got := b.Clamp(Pos{0, 1}); got != (Pos{0, 0}) {
		t.Fatal(got)
	}
	if got := b.Clamp(Pos{0, 3}); got != (Pos{0, 3}) {
		t.Fatal(got)
	}
}

func TestPosLess(t *testing.T) {
	if !(Pos{0, 5}).Less(Pos{1, 0}) || (Pos{1, 0}).Less(Pos{1, 0}) || !(Pos{1, 0}).Less(Pos{1, 1}) {
		t.Fatal()
	}
}

func TestTextAndReversedRange(t *testing.T) {
	b := FromString("ab\ncd")
	if got := b.Text(Pos{1, 1}, Pos{0, 1}); got != "b\nc" {
		t.Fatal(got)
	}
	if b.String() != "ab\ncd" {
		t.Fatal("Text must not modify")
	}
}
