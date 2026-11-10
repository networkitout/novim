package editor

import (
	"strings"
	"testing"
	"time"
)

// TestLongLineMotionIsFast: with wrap on, moving down through a 1 MB line
// and scrolling to it stays quick.
func TestLongLineMotionIsFast(t *testing.T) {
	ed := New(strings.Repeat("ab ", 1<<20/3))
	ed.WrapWidth = 74
	start := time.Now()
	for range 20 {
		ed.Move(Down, false)
	}
	ed.EnsureVisible(23, 74)
	d := time.Since(start)
	t.Logf("20 Move(Down) + EnsureVisible: %v", d)
	if d > 2*time.Second {
		t.Errorf("20 Move(Down) + EnsureVisible took %v", d)
	}
	if ed.Cursor.Col == 0 {
		t.Error("the cursor did not move")
	}
}
