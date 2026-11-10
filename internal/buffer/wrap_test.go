package buffer

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWrapLongLineHardWraps(t *testing.T) {
	short := strings.Repeat("ab ", 10)
	if got := WrapLine(short, 10, 4); !reflect.DeepEqual(got[:3], []int{0, 9, 18}) {
		t.Errorf("short line rows = %v, want breaks after spaces", got)
	}
	long := strings.Repeat("ab ", LongLine/3+1)
	got := WrapLine(long, 10, 4)
	if len(got) != (len(long)+9)/10 {
		t.Fatalf("long line: %d rows, want %d", len(got), (len(long)+9)/10)
	}
	for i, s := range got {
		if s != i*10 {
			t.Fatalf("long line row %d starts at %d, want %d", i, s, i*10)
		}
	}
	wide := strings.Repeat("日", LongLine/3+1) // width 2 each: 5 per row of 10
	if got := WrapLine(wide, 10, 4); got[1] != 15 || got[2] != 30 {
		t.Errorf("long wide line rows start %v", got[:3])
	}
}

func TestWrapLineCacheNeverStale(t *testing.T) {
	a := strings.Repeat("ab ", LongLine/3+10)
	WrapLine(a, 10, 4)
	b := "日" + a[3:] // same length, different content
	if r := WrapLine(b, 10, 4); r[1] != 11 {
		t.Errorf("changed line: row 1 starts at %d, want 11", r[1])
	}
	if r := WrapLine(a, 12, 4); r[1] != 12 {
		t.Errorf("width 12 after width 10: row 1 starts at %d", r[1])
	}
	if r := WrapLine(a[:len(a)-3], 10, 4); len(r) != (len(a)-3+9)/10 {
		t.Errorf("shorter line served %d rows", len(r))
	}
	tabbed := strings.Repeat("\t", LongLine+1)
	if r := WrapLine(tabbed, 10, 4); r[1] != 2 {
		t.Errorf("tab width 4: row 1 starts at %d", r[1])
	}
	if r := WrapLine(tabbed, 10, 2); r[1] != 5 {
		t.Errorf("tab width 2 after 4: row 1 starts at %d", r[1])
	}
}

func TestWrapLongLineIsFast(t *testing.T) {
	long := strings.Repeat("ab ", 1<<20/3)
	start := time.Now()
	WrapLine(long, 74, 4)
	first := time.Since(start)
	start = time.Now()
	for range 100 {
		WrapLine(long, 74, 4)
	}
	again := time.Since(start)
	t.Logf("WrapLine of 1 MB: first %v, 100 more %v", first, again)
	if again > 200*time.Millisecond {
		t.Errorf("100 repeated WrapLine calls took %v", again)
	}
}
