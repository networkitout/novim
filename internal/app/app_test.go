package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/editor"
	"github.com/networkitout/novim/internal/fileio"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustOpen(t *testing.T, a *App, p string) {
	t.Helper()
	if err := a.Open(p, 0, 0); err != nil {
		t.Fatal(err)
	}
	a.Draw()
}

func TestTypeAndSave(t *testing.T) {
	p := writeFile(t, "a.txt", "hello\n")
	a, s := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	press(a, "End")
	typeText(a, "!")
	if !strings.HasPrefix(statusRow(s), "a.txt ●") {
		t.Errorf("status before save = %q", statusRow(s))
	}
	press(a, "Ctrl+S")
	if got := readFile(t, p); got != "hello!\n" {
		t.Errorf("file = %q", got)
	}
	if a.Active().Ed.Modified() {
		t.Error("buffer still modified after save")
	}
	if !strings.Contains(statusRow(s), "Saved a.txt") {
		t.Errorf("status = %q", statusRow(s))
	}
	l, _ := a.layout()
	if got := screenLines(s)[l.Text.Y]; got != " 1 │ hello!" {
		t.Errorf("first text row = %q", got)
	}
}

func TestZWJSequenceTyped(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	for _, r := range []rune{0x1F468, 0x200D, 0x1F469} {
		a.HandleEvent(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
		a.Draw()
	}
	line := a.Active().Ed.Buf.Line(0)
	if want := string([]rune{0x1F468, 0x200D, 0x1F469}); line != want {
		t.Errorf("line = %q, want %q", line, want)
	}
	if n := buffer.NextCol(line, 0); n != len(line) {
		t.Errorf("first cluster ends at %d, want %d (one cluster)", n, len(line))
	}
}

func TestShiftArrowSelects(t *testing.T) {
	p := writeFile(t, "a.txt", "hello")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	press(a, "Shift+Right", "Shift+Right", "Shift+Right")
	typeText(a, "X")
	if got := a.Active().Ed.Buf.String(); got != "Xlo" {
		t.Errorf("buffer = %q", got)
	}
}

func TestShiftFallbackRunsPlainCommand(t *testing.T) {
	p := writeFile(t, "a.txt", "hello\n")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	typeText(a, "x")
	press(a, "Ctrl+Shift+S") // unbound: falls back to Ctrl+S
	if got := readFile(t, p); got != "xhello\n" {
		t.Errorf("file = %q", got)
	}
}

func TestUnboundKeysIgnored(t *testing.T) {
	p := writeFile(t, "a.txt", "hello")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	for _, ev := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyRune, '.', tcell.ModAlt),
		tcell.NewEventKey(tcell.KeyRune, 's', tcell.ModMeta),
		tcell.NewEventKey(tcell.KeyInsert, 0, tcell.ModNone),
		tcell.NewEventKey(tcell.KeyCtrlSpace, 0, tcell.ModCtrl),
	} {
		if a.HandleEvent(ev) {
			t.Errorf("%s quit", ev.Name())
		}
	}
	press(a, "Ctrl+Alt+K", "Alt+Shift+F11")
	ed := a.Active().Ed
	if ed.Buf.String() != "hello" || ed.Modified() {
		t.Errorf("buffer = %q, modified %v", ed.Buf.String(), ed.Modified())
	}
}

func TestMotionKeys(t *testing.T) {
	p := writeFile(t, "a.txt", "foo bar baz\nsecond")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	ed := a.Active().Ed

	want := editor.New("foo bar baz")
	want.Move(editor.WordRight, false)
	press(a, "Alt+F")
	if ed.Cursor != want.Cursor {
		t.Errorf("Alt+F: cursor %v, want %v", ed.Cursor, want.Cursor)
	}
	want.Move(editor.WordRight, false)
	press(a, "Alt+F")
	want.Move(editor.WordLeft, false)
	press(a, "Alt+B")
	if ed.Cursor != want.Cursor {
		t.Errorf("Alt+B: cursor %v, want %v", ed.Cursor, want.Cursor)
	}
	press(a, "Home", "Ctrl+E")
	if ed.Cursor.Col != len("foo bar baz") || ed.Cursor.Line != 0 {
		t.Errorf("Ctrl+E: cursor %v", ed.Cursor)
	}
	press(a, "Down")
	if ed.Cursor.Line != 1 {
		t.Errorf("Down: cursor %v", ed.Cursor)
	}
	press(a, "Ctrl+Home")
	if ed.Cursor.Line != 0 || ed.Cursor.Col != 0 {
		t.Errorf("Ctrl+Home: cursor %v", ed.Cursor)
	}
}

func TestEditingKeys(t *testing.T) {
	p := writeFile(t, "a.txt", "ab cd")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	ed := a.Active().Ed
	press(a, "End", "Backspace") // "ab c"
	press(a, "Home", "Delete")   // "b c"
	press(a, "End", "Alt+Backspace")
	press(a, "Enter")
	typeText(a, "z")
	if got := ed.Buf.String(); got != "b \nz" {
		t.Errorf("buffer = %q", got)
	}
	press(a, "Up", "Home", "Tab")
	if got := ed.Buf.Line(0); got != "    b " {
		t.Errorf("after Tab line 0 = %q", got)
	}
	press(a, "Shift+Tab")
	if got := ed.Buf.Line(0); got != "b " {
		t.Errorf("after Shift+Tab line 0 = %q", got)
	}
}

func TestQuit(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	if a.HandleEvent(ui.ParseKey("Right")) {
		t.Error("Right quit")
	}
	if !a.HandleEvent(ui.ParseKey("Ctrl+Q")) {
		t.Error("Ctrl+Q did not quit")
	}
}

func TestRunReturnsOnQuit(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	s.InjectKey(tcell.KeyRune, 'x', tcell.ModNone)
	s.InjectKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl)
	s.InjectKey(tcell.KeyRune, 'd', tcell.ModNone) // Don't save
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after Ctrl+Q")
	}
	if got := a.Active().Ed.Buf.String(); got != "x" {
		t.Errorf("buffer = %q", got)
	}
	l, _ := a.layout()
	if got := screenLines(s)[l.Text.Y]; got != " 1 │ x" {
		t.Errorf("first text row = %q", got)
	}
}

func TestResizeEvent(t *testing.T) {
	p := writeFile(t, "a.txt", "hello\n世界\tx\n")
	a, s := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	for _, sz := range [][2]int{{5, 1}, {0, 0}, {1, 1}, {3, 2}, {2, 10}, {40, 6}} {
		s.SetSize(sz[0], sz[1])
		a.HandleEvent(tcell.NewEventResize(sz[0], sz[1]))
		a.Draw()
		press(a, "Down", "End", "Right")
		typeText(a, "y")
	}
	if _, _, vis := s.GetCursor(); !vis {
		t.Error("cursor not visible after resizing back")
	}
	if got := statusRow(s); !strings.HasPrefix(got, "a.txt ●") {
		t.Errorf("status after resizes = %q", got)
	}
}

func TestScrollFollowsCursor(t *testing.T) {
	var sb strings.Builder
	for i := 1; i <= 10; i++ {
		sb.WriteString(strings.Repeat("x", i) + "\n")
	}
	p := writeFile(t, "a.txt", sb.String())
	a, s := newTestApp(t, 12, 5) // the menu bar, 3 text rows, gutter 6, 6 text columns
	a.opts.Config.SoftWrap = false
	mustOpen(t, a, p)
	l, _ := a.layout()
	last := l.Text.Y + 2                             // the last text row
	press(a, "Down", "Down", "Down", "Down", "Down") // line 6
	rows := screenLines(s)
	if rows[last] != "  6 │ xxxxxx" {
		t.Errorf("rows = %q", rows)
	}
	press(a, "Down", "Down", "Down", "Down", "End") // line 10: LeftCol becomes 5
	if got := screenLines(s)[last]; got != " 10 │ xxxxx" {
		t.Errorf("last text row = %q", got)
	}
	if x, y, vis := s.GetCursor(); !vis || x != 11 || y != last {
		t.Errorf("cursor = (%d,%d,%v)", x, y, vis)
	}
}

func TestOpenMissingCreatesNamedBuffer(t *testing.T) {
	p := filepath.Join(t.TempDir(), "new.txt")
	a, s := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	tab := a.Active()
	if tab == nil || tab.Ed.Path != p || tab.Ed.Modified() {
		t.Fatalf("tab = %+v", tab)
	}
	if !strings.HasPrefix(statusRow(s), "new.txt") {
		t.Errorf("status = %q", statusRow(s))
	}
	press(a, "Ctrl+S")
	if _, err := os.Stat(p); err != nil {
		t.Errorf("file not created: %v", err)
	}
}

func TestOpenSameFileTwice(t *testing.T) {
	p := writeFile(t, "a.txt", "hello\n")
	other := writeFile(t, "b.txt", "bye\n")
	a, _ := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	mustOpen(t, a, other)
	if a.Active().Ed.Path != other {
		t.Fatal("second file not active")
	}
	mustOpen(t, a, filepath.Dir(p)+"/./a.txt")
	if len(a.tabs) != 2 {
		t.Errorf("len(tabs) = %d, want 2", len(a.tabs))
	}
	if a.Active().Ed.Path != p {
		t.Errorf("active = %q, want %q", a.Active().Ed.Path, p)
	}
}

func TestOpenLineCol(t *testing.T) {
	p := writeFile(t, "a.txt", "one\ntwo\nthree\n")
	a, _ := newTestApp(t, 40, 6)
	if err := a.Open(p, 2, 3); err != nil {
		t.Fatal(err)
	}
	if c := a.Active().Ed.Cursor; c.Line != 1 || c.Col != 2 {
		t.Errorf("cursor = %v", c)
	}
	q := writeFile(t, "b.txt", "x\n")
	if err := a.Open(q, 99, 99); err != nil {
		t.Fatal(err)
	}
	ed := a.Active().Ed
	if c := ed.Cursor; c != ed.Buf.Clamp(c) {
		t.Errorf("cursor %v out of range", c)
	}
}

func TestOpenErrorReturned(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	if err := a.Open(t.TempDir(), 0, 0); err == nil {
		t.Error("opening a directory should fail")
	}
	if len(a.tabs) != 1 || a.Active().Ed.Path != "" {
		t.Errorf("failed open changed the tabs")
	}
}

func TestReadOnlyNote(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write read-only files")
	}
	p := writeFile(t, "a.txt", "hello\n")
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	a, s := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	if !strings.Contains(statusRow(s), "(read-only)") {
		t.Errorf("status = %q", statusRow(s))
	}
	typeText(a, "x")
	press(a, "Enter", "Backspace")
	if got := a.Active().Ed.Buf.String(); got != "hello" {
		t.Errorf("buffer = %q", got)
	}
	press(a, "Ctrl+S")
	if a.prompt == nil || a.prompt.label != "Save as" {
		t.Error("Ctrl+S on a read-only file did not open Save as")
	}
}

func TestNotUTF8(t *testing.T) {
	p := writeFile(t, "a.bin", "ab\xffcd\n")
	a, s := newTestApp(t, 60, 6)
	mustOpen(t, a, p)
	if !strings.HasPrefix(statusRow(s), "Not UTF-8 — opened read-only") {
		t.Errorf("status = %q", statusRow(s))
	}
	if !a.Active().Ed.ReadOnly || a.Active().StatusNote != "read-only" {
		t.Errorf("tab = %+v", a.Active())
	}
}

func TestUnnamedSave(t *testing.T) {
	a, s := newTestApp(t, 60, 6)
	typeText(a, "x")
	press(a, "Ctrl+S")
	if a.prompt == nil || a.prompt.label != "Save as" {
		t.Error("Ctrl+S on an unnamed buffer did not open Save as")
	}
	if !a.Active().Ed.Modified() {
		t.Error("unnamed buffer should stay modified")
	}
	press(a, "Esc")
	if !strings.HasPrefix(statusRow(s), "untitled ●") {
		t.Errorf("status = %q", statusRow(s))
	}
}

func TestSaveFailureKeepsModified(t *testing.T) {
	p := writeFile(t, "a.txt", "hello\n")
	a, s := newTestApp(t, 60, 6)
	mustOpen(t, a, p)
	a.save = func(string, string) (fileio.Stamp, bool, error) {
		return fileio.Stamp{}, false, errors.New("disk full")
	}
	typeText(a, "x")
	press(a, "Ctrl+S")
	if !a.Active().Ed.Modified() {
		t.Error("buffer should stay modified after a failed save")
	}
	if !strings.HasPrefix(statusRow(s), "Save failed: disk full") {
		t.Errorf("status = %q", statusRow(s))
	}
	if got := readFile(t, p); got != "hello\n" {
		t.Errorf("file = %q", got)
	}
}

func TestSaveFailureRealError(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "a.txt") // parent directory does not exist
	a, s := newTestApp(t, 80, 6)
	mustOpen(t, a, p)
	typeText(a, "x")
	press(a, "Ctrl+S")
	if !a.Active().Ed.Modified() || !strings.HasPrefix(statusRow(s), "Save failed: ") {
		t.Errorf("modified %v, status %q", a.Active().Ed.Modified(), statusRow(s))
	}
}

func TestSaveDamagedMessage(t *testing.T) {
	p := writeFile(t, "a.txt", "hello\n")
	a, s := newTestApp(t, 120, 6)
	mustOpen(t, a, p)
	err := errors.Join(fileio.ErrDamaged, errors.New("boom"))
	a.save = func(string, string) (fileio.Stamp, bool, error) { return fileio.Stamp{}, false, err }
	typeText(a, "x")
	press(a, "Ctrl+S")
	want := "Save failed — a.txt on disk may be incomplete, save again: " + err.Error()
	if a.status != want {
		t.Errorf("status message = %q, want %q", a.status, want)
	}
	if !strings.HasPrefix(statusRow(s), "Save failed — a.txt on disk may be incomplete, save again: ") {
		t.Errorf("status = %q", statusRow(s))
	}
	if !a.Active().Ed.Modified() {
		t.Error("buffer should stay modified")
	}
}

func TestSaveInPlaceMessage(t *testing.T) {
	p := writeFile(t, "a.txt", "hello\n")
	a, s := newTestApp(t, 60, 6)
	mustOpen(t, a, p)
	st := fileio.Stamp{Size: 42}
	a.save = func(path, content string) (fileio.Stamp, bool, error) { return st, true, nil }
	typeText(a, "x")
	press(a, "Ctrl+S")
	if !strings.HasPrefix(statusRow(s), "Saved a.txt (written in place)") {
		t.Errorf("status = %q", statusRow(s))
	}
	if a.Active().Stamp != st || a.Active().Ed.Modified() {
		t.Errorf("stamp %+v, modified %v", a.Active().Stamp, a.Active().Ed.Modified())
	}
}

func TestStatusExpires(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	base := time.Now()
	now := base
	a.now = func() time.Time { return now }
	a.SetStatus("hi there")
	now = base.Add(2 * time.Second)
	a.Draw()
	if !strings.HasPrefix(statusRow(s), "hi there") {
		t.Errorf("at +2s status = %q", statusRow(s))
	}
	now = base.Add(4 * time.Second)
	a.Draw()
	if got := statusRow(s); strings.Contains(got, "hi there") || !strings.HasPrefix(got, "untitled") {
		t.Errorf("at +4s status = %q", got)
	}
}

func TestStatusExpiryPostsWakeup(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	a.statusDelay = 50 * time.Millisecond
	a.SetStatus("short-lived")
	a.Draw()
	if !strings.HasPrefix(statusRow(s), "short-lived") {
		t.Fatalf("status = %q", statusRow(s))
	}
	got := make(chan tcell.Event, 1)
	go func() { got <- s.PollEvent() }()
	select {
	case ev := <-got:
		// Run handles every event and then redraws; do the same.
		if a.HandleEvent(ev) {
			t.Fatal("wake-up event quit")
		}
		a.Draw()
	case <-time.After(5 * time.Second):
		t.Fatal("no event posted when the message expired")
	}
	if row := statusRow(s); !strings.HasPrefix(row, "untitled") {
		t.Errorf("status after expiry = %q", row)
	}
}

func TestTabDetection(t *testing.T) {
	p := writeFile(t, "a.txt", "\tfoo\n")
	a, s := newTestApp(t, 40, 6)
	mustOpen(t, a, p)
	if !strings.Contains(statusRow(s), "Tabs") {
		t.Errorf("status = %q", statusRow(s))
	}
	press(a, "Tab")
	if got := a.Active().Ed.Buf.Line(0); got != "\t\tfoo" {
		t.Errorf("line = %q", got)
	}
	q := writeFile(t, "b.txt", "foo\n")
	mustOpen(t, a, q)
	if !strings.Contains(statusRow(s), "Spaces:4") {
		t.Errorf("status = %q", statusRow(s))
	}
}

func TestExecCoversEveryCommand(t *testing.T) {
	for _, e := range keymap.Defaults().Entries() {
		a, _ := newTestApp(t, 40, 6)
		a.NewTab()
		a.Exec(e.Cmd)
		if strings.HasPrefix(a.status, "Unknown command") || a.status == "Not available yet" {
			t.Errorf("%s: %s", e.Cmd, a.status)
		}
	}
}

func TestWrapStaysOff(t *testing.T) {
	p := writeFile(t, "a.txt", strings.Repeat("x", 100)+"\n")
	a, _ := newTestApp(t, 40, 6)
	a.opts.Config.SoftWrap = false
	mustOpen(t, a, p)
	if a.Active().Ed.WrapWidth != 0 {
		t.Errorf("WrapWidth = %d", a.Active().Ed.WrapWidth)
	}
}
