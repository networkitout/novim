package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
)

// tabY is the screen row of the tab bar (below the menu bar when shown).
func tabY(a *App) int {
	l, _ := a.layout()
	return l.Tabs.Y
}

// tabRow returns the tab bar row untrimmed. Every glyph in these tests is
// one cell wide, so rune i is cell i.
func tabRow(a *App, s tcell.SimulationScreen) []rune {
	cells, w, _ := s.GetContents()
	y := tabY(a)
	row := make([]rune, w)
	for x := 0; x < w; x++ {
		row[x] = ' '
		if r := cells[y*w+x].Runes; len(r) > 0 {
			row[x] = r[0]
		}
	}
	return row
}

// tabX returns the screen column where name starts on the tab bar, or -1.
func tabX(a *App, s tcell.SimulationScreen, name string) int {
	row, want := tabRow(a, s), []rune(name)
	for x := 0; x+len(want) <= len(row); x++ {
		if string(row[x:x+len(want)]) == name {
			return x
		}
	}
	return -1
}

// openFiles opens a new file for each name, each in its own directory.
func openFiles(t *testing.T, a *App, names ...string) []string {
	t.Helper()
	var paths []string
	for _, n := range names {
		p := writeFile(t, n, n+"\n")
		mustOpen(t, a, p)
		paths = append(paths, p)
	}
	a.Draw()
	return paths
}

func wantActive(t *testing.T, a *App, i int) {
	t.Helper()
	if a.active != i {
		t.Fatalf("active = %d, want %d", a.active, i)
	}
}

func TestTabBarHiddenWithOneTab(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt")
	l, _ := a.layout()
	if l.Tabs.H != 0 || l.Text.Y != l.Menu.Y+l.Menu.H {
		t.Fatalf("layout with one tab = %+v", l)
	}
	if got := screenLines(s)[l.Text.Y]; !strings.HasPrefix(got, " 1 │ a.txt") {
		t.Errorf("first text row = %q", got)
	}
}

func TestTabBarShowsNamesAndMarker(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt", "b.txt")
	typeText(a, "x")
	if got := string(tabRow(a, s)); !strings.HasPrefix(got, " a.txt │ b.txt ● ") {
		t.Errorf("tab row = %q", got)
	}
	l, _ := a.layout()
	if l.Tabs.H != 1 || l.Text.Y != l.Tabs.Y+1 {
		t.Errorf("layout = %+v", l)
	}
	if got := screenLines(s)[l.Text.Y]; !strings.HasPrefix(got, " 1 │ xb.txt") {
		t.Errorf("first text row = %q", got)
	}
}

func TestAltNumberSwitches(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt", "b.txt")
	press(a, "Alt+1")
	wantActive(t, a, 0)
	if got := statusRow(s); !strings.HasPrefix(got, "a.txt") {
		t.Errorf("status = %q", got)
	}
	press(a, "Alt+2")
	wantActive(t, a, 1)
	press(a, "Alt+9")
	wantActive(t, a, 1)
	if a.currentStatus() != "" {
		t.Errorf("Alt+9 set status %q", a.currentStatus())
	}
}

func TestNextPrevWrap(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt", "b.txt", "c.txt")
	press(a, "Alt+PageDown")
	wantActive(t, a, 0)
	press(a, "Alt+PageDown")
	wantActive(t, a, 1)
	press(a, "Alt+PageUp", "Alt+PageUp")
	wantActive(t, a, 2)
	press(a, "Alt+PageUp")
	wantActive(t, a, 1)
}

func TestTabsKeepTheirState(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt", "b.txt")
	press(a, "Alt+1")
	a.Active().Ed.Paste(numbered(30))
	press(a, "Shift+Up")
	first := a.Active().Ed
	cursor, anchor, top := first.Cursor, first.Anchor, first.TopLine
	press(a, "Alt+2")
	typeText(a, "zz")
	press(a, "Alt+1")
	if first.Cursor != cursor || first.Anchor != anchor || !first.HasSel || first.TopLine != top {
		t.Errorf("state changed: cursor %v anchor %v top %d", first.Cursor, first.Anchor, first.TopLine)
	}
	press(a, "Alt+2", "Ctrl+Z")
	if got := a.Active().Ed.Buf.String(); got != "b.txt" {
		t.Errorf("undo in b = %q", got)
	}
	press(a, "Alt+1")
	if got := first.Buf.String(); got != numbered(30)+"a.txt" {
		t.Errorf("a changed: %q", got)
	}
}

func TestTabBarAppearingKeepsCursorVisible(t *testing.T) {
	a, s := newTestApp(t, 40, 6) // 4 text rows with one tab, 3 with two
	openFiles(t, a, "a.txt")
	ed := a.Active().Ed
	ed.Paste(numbered(20))
	a.Draw()
	press(a, "Ctrl+N", "Alt+1")
	l, _ := a.layout()
	if y := ed.Cursor.Line - ed.TopLine; y < 0 || y >= l.Text.H {
		t.Errorf("cursor line %d, top %d, rows %d", ed.Cursor.Line, ed.TopLine, l.Text.H)
	}
	if x, y, visible := s.GetCursor(); !visible || y < l.Text.Y {
		t.Errorf("screen cursor (%d,%d) visible %v", x, y, visible)
	}
}

func TestClickTab(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt", "b.txt")
	l, _ := a.layout()
	click(a, tabX(a, s, "a.txt")+2, l.Tabs.Y)
	wantActive(t, a, 0)
	if a.Active().Ed.HasSel {
		t.Error("click on the tab bar selected text")
	}
	// a press on the bar followed by a drag into the text selects nothing
	x := tabX(a, s, "b.txt")
	mouse(a, x, l.Tabs.Y, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, x+3, l.Tabs.Y+2, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, x+3, l.Tabs.Y+2, tcell.ButtonNone, tcell.ModNone)
	wantActive(t, a, 1)
	if ed := a.Active().Ed; ed.HasSel || ed.Cursor != (buffer.Pos{}) {
		t.Errorf("drag from the tab bar: sel %v cursor %v", ed.HasSel, ed.Cursor)
	}
}

func TestClickTabClosesPrompt(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt", "b.txt")
	press(a, "Ctrl+F")
	wantPrompt(t, a, "Find")
	click(a, tabX(a, s, "a.txt"), tabY(a))
	wantActive(t, a, 0)
	if a.prompt != nil || a.find != nil {
		t.Error("prompt still open")
	}
}

func TestClickTabIgnoredWithDialog(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt")
	modifiedFile(t, a, "b.txt")
	press(a, "Ctrl+W")
	wantDialog(t, a, "Save changes to b.txt?")
	click(a, tabX(a, s, "a.txt"), tabY(a))
	mouse(a, tabX(a, s, "a.txt"), tabY(a), tcell.ButtonMiddle, tcell.ModNone)
	mouse(a, tabX(a, s, "a.txt"), tabY(a), tcell.ButtonNone, tcell.ModNone)
	wantActive(t, a, 1)
	wantDialog(t, a, "Save changes to b.txt?")
	if len(a.tabs) != 2 {
		t.Errorf("tabs = %d", len(a.tabs))
	}
}

// middle presses and releases the middle button at (x, y).
func middle(a *App, x, y int) {
	mouse(a, x, y, tcell.ButtonMiddle, tcell.ModNone)
	mouse(a, x, y, tcell.ButtonNone, tcell.ModNone)
}

func TestMiddleClickClosesWithPrompt(t *testing.T) {
	a, s := newTestApp(t, 60, 6)
	paths := openFiles(t, a, "a.txt", "b.txt", "c.txt")
	press(a, "Alt+1")
	typeText(a, "x")
	press(a, "Alt+3")

	// an unmodified tab that is not active closes at once; the active tab stays
	middle(a, tabX(a, s, "b.txt"), tabY(a))
	if len(a.tabs) != 2 || a.Active().Ed.Path != paths[2] {
		t.Fatalf("tabs %d, active %q", len(a.tabs), a.Active().Ed.Path)
	}
	wantNoDialog(t, a)

	// a modified tab is activated and asked about
	middle(a, tabX(a, s, "a.txt"), tabY(a))
	wantDialog(t, a, "Save changes to a.txt?")
	wantActive(t, a, 0)
	press(a, "d")
	if len(a.tabs) != 1 || a.Active().Ed.Path != paths[2] {
		t.Errorf("after Don't save: tabs %d, active %q", len(a.tabs), a.Active().Ed.Path)
	}
	if got := readFile(t, paths[0]); got != "a.txt\n" {
		t.Errorf("a.txt = %q", got)
	}
}

func TestMiddleHeldClosesOnce(t *testing.T) {
	a, s := newTestApp(t, 60, 6)
	openFiles(t, a, "a.txt", "b.txt", "c.txt")
	x := tabX(a, s, "a.txt")
	mouse(a, x, tabY(a), tcell.ButtonMiddle, tcell.ModNone)
	mouse(a, x+1, tabY(a), tcell.ButtonMiddle, tcell.ModNone) // motion with the button held
	mouse(a, x+1, tabY(a), tcell.ButtonNone, tcell.ModNone)
	if len(a.tabs) != 2 {
		t.Errorf("tabs = %d, want 2", len(a.tabs))
	}
}

func TestRightClickTabDoesNothing(t *testing.T) {
	a, s := newTestApp(t, 40, 6)
	openFiles(t, a, "a.txt", "b.txt")
	x := tabX(a, s, "a.txt")
	mouse(a, x, tabY(a), tcell.ButtonSecondary, tcell.ModNone)
	mouse(a, x, tabY(a), tcell.ButtonNone, tcell.ModNone)
	wantActive(t, a, 1)
	if len(a.tabs) != 2 {
		t.Errorf("tabs = %d", len(a.tabs))
	}
}

func TestDuplicateBaseNames(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"x", "y"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, d, "a.txt"), []byte(d+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, s := newTestApp(t, 60, 6)
	mustOpen(t, a, filepath.Join(root, "x", "a.txt"))
	mustOpen(t, a, filepath.Join(root, "y", "a.txt"))
	openFiles(t, a, "b.txt")
	if got := string(tabRow(a, s)); !strings.HasPrefix(got, " x/a.txt │ y/a.txt │ b.txt ") {
		t.Errorf("tab row = %q", got)
	}
	press(a, "Alt+1", "Ctrl+W")
	if got := string(tabRow(a, s)); !strings.HasPrefix(got, " a.txt │ b.txt ") {
		t.Errorf("after closing x/a.txt: tab row = %q", got)
	}
}

func TestTabBarScrollsToActive(t *testing.T) {
	a, s := newTestApp(t, 30, 6)
	var names []string
	for i := 0; i < 10; i++ {
		names = append(names, fmt.Sprintf("file%d.txt", i))
	}
	openFiles(t, a, names...)
	for _, k := range []string{"Alt+5", "Alt+1", "Alt+PageUp"} {
		press(a, k)
		row := string(tabRow(a, s))
		name := names[a.active]
		if !strings.Contains(row, " "+name+" ") {
			t.Errorf("%s: active %s not fully shown in %q", k, name, row)
		}
		if !strings.HasPrefix(row, "‹") && !strings.HasSuffix(row, "›") {
			t.Errorf("%s: no scroll indicator in %q", k, row)
		}
	}
}

func TestManyTabsTinyScreens(t *testing.T) {
	for _, sz := range [][2]int{{5, 2}, {1, 1}, {0, 0}} {
		a, s := newTestApp(t, 40, 6)
		for i := 0; i < 10; i++ {
			mustOpen(t, a, writeFile(t, fmt.Sprintf("f%d.txt", i), "x\n"))
		}
		s.SetSize(sz[0], sz[1])
		a.HandleEvent(tcell.NewEventResize(sz[0], sz[1]))
		press(a, "Alt+3", "Alt+PageDown", "Ctrl+N", "Ctrl+W")
		for x := 0; x < sz[0]; x++ {
			for y := 0; y < sz[1]; y++ {
				click(a, x, y)
				middle(a, x, y)
			}
		}
	}
}

func TestOpenAtLine(t *testing.T) {
	p := writeFile(t, "a.txt", "one\ntwo\nthree\n")
	a, _ := newTestApp(t, 40, 6)
	if err := a.Open(p, 3, 2); err != nil {
		t.Fatal(err)
	}
	if c := a.Active().Ed.Cursor; c != (buffer.Pos{Line: 2, Col: 1}) {
		t.Errorf("cursor = %v, want {2 1}", c)
	}
	q := writeFile(t, "b.txt", "ab\ncd\n")
	if err := a.Open(q, 50, 50); err != nil {
		t.Fatal(err)
	}
	if c := a.Active().Ed.Cursor; c != (buffer.Pos{Line: 1, Col: 2}) {
		t.Errorf("out of range: cursor = %v, want {1 2}", c)
	}
}

func TestOpenLinkToOpenFileSwitchesToItsTab(t *testing.T) {
	for _, kind := range []string{"symlink", "hard link"} {
		a, _ := newTestApp(t, 80, 8)
		p := writeFile(t, "a.txt", "one\ntwo\n")
		mustOpen(t, a, p)
		mustOpen(t, a, writeFile(t, "b.txt", "b\n"))
		link := filepath.Join(t.TempDir(), "link.txt")
		var err error
		if kind == "symlink" {
			err = os.Symlink(p, link)
		} else {
			err = os.Link(p, link)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Open(link, 2, 1); err != nil {
			t.Fatal(err)
		}
		if len(a.tabs) != 2 || a.active != 0 {
			t.Errorf("%s: %d tabs, active %d", kind, len(a.tabs), a.active)
		}
		if c := a.Active().Ed.Cursor; c != (buffer.Pos{Line: 1}) {
			t.Errorf("%s: cursor = %v", kind, c)
		}
	}
}

func TestNewTabNames(t *testing.T) {
	a, s := newTestApp(t, 60, 6)
	openFiles(t, a, "a.txt")
	press(a, "Ctrl+N", "Ctrl+N")
	if got := string(tabRow(a, s)); !strings.HasPrefix(got, " a.txt │ untitled │ untitled 2 ") {
		t.Errorf("tab row = %q", got)
	}
	if got := statusRow(s); !strings.HasPrefix(got, "untitled 2") {
		t.Errorf("status = %q", got)
	}
	// the lowest unused number is reused
	press(a, "Alt+2", "Ctrl+W", "Ctrl+N")
	if got := string(tabRow(a, s)); !strings.HasPrefix(got, " a.txt │ untitled 2 │ untitled ") {
		t.Errorf("after reuse: tab row = %q", got)
	}
}

func TestOpenStdin(t *testing.T) {
	a, s := newTestApp(t, 60, 6)
	a.OpenStdin([]byte("hi\r\nthere\r\n"))
	ed := a.Active().Ed
	if len(a.tabs) != 1 || ed.Path != "" || ed.Buf.String() != "hi\nthere" || !ed.CRLF || !ed.Modified() {
		t.Fatalf("tabs %d, path %q, text %q, CRLF %v, modified %v",
			len(a.tabs), ed.Path, ed.Buf.String(), ed.CRLF, ed.Modified())
	}
	if ed.Cursor != (buffer.Pos{}) {
		t.Errorf("cursor = %v", ed.Cursor)
	}
	a.Draw()
	if got := statusRow(s); !strings.HasPrefix(got, "untitled ●") {
		t.Errorf("status = %q", got)
	}
	a.OpenStdin([]byte("bad \xff\n"))
	if t2 := a.Active(); len(a.tabs) != 2 || !t2.NotUTF8 || !t2.Ed.ReadOnly {
		t.Errorf("not UTF-8: tabs %d, NotUTF8 %v, ReadOnly %v", len(a.tabs), t2.NotUTF8, t2.Ed.ReadOnly)
	}
	a.OpenStdin(nil)
	if ed := a.Active().Ed; len(a.tabs) != 3 || ed.Modified() || ed.Buf.String() != "" {
		t.Errorf("empty input: tabs %d, modified %v", len(a.tabs), ed.Modified())
	}
}

func TestActivate(t *testing.T) {
	a, _ := newTestApp(t, 60, 6)
	openFiles(t, a, "a.txt", "b.txt")
	a.Activate(0)
	if a.ActiveIndex() != 0 {
		t.Errorf("ActiveIndex = %d", a.ActiveIndex())
	}
	a.Activate(5)
	a.Activate(-1)
	if a.ActiveIndex() != 0 {
		t.Errorf("out-of-range Activate moved to %d", a.ActiveIndex())
	}
}
