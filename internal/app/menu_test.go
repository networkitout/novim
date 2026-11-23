package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

// rowWith returns the first screen row at or below from whose words end
// with words, or -1. (A dropdown row may follow text left of the dropdown.)
func rowWith(s tcell.SimulationScreen, from int, words ...string) int {
	for y, row := range screenLines(s) {
		f := strings.Fields(row)
		if y >= from && len(f) >= len(words) && reflect.DeepEqual(f[len(f)-len(words):], words) {
			return y
		}
	}
	return -1
}

// rowContaining returns the first screen row holding sub, or -1.
func rowContaining(s tcell.SimulationScreen, sub string) int {
	for y, row := range screenLines(s) {
		if strings.Contains(row, sub) {
			return y
		}
	}
	return -1
}

// titleX returns the screen column where title starts on the menu bar.
func titleX(t *testing.T, a *App, s tcell.SimulationScreen, title string) int {
	t.Helper()
	l, _ := a.layout()
	x := strings.Index(screenLines(s)[l.Menu.Y], title)
	if x < 0 {
		t.Fatalf("menu bar %q has no %q", screenLines(s)[l.Menu.Y], title)
	}
	return x // the bar is ASCII up to the titles
}

// focusedCmd is the command of the focused item of the open menu.
func focusedCmd(a *App) keymap.Command {
	return a.menuItems()[a.menu.focus].cmd
}

func wantMenu(t *testing.T, a *App, open int) {
	t.Helper()
	if a.menu.open != open {
		t.Fatalf("open menu = %d, want %d", a.menu.open, open)
	}
}

func TestMenuBarDrawn(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	a.Draw()
	row := screenLines(s)[0]
	if !strings.HasPrefix(row, " File  Edit  Search  View  Help") || !strings.HasSuffix(row, "novim") {
		t.Errorf("row 0 = %q", row)
	}
	l, _ := a.layout()
	if l.Menu != (ui.Rect{X: 0, Y: 0, W: 80, H: 1}) || l.Text.Y != 1 {
		t.Errorf("layout = %+v", l)
	}
	if got := reversedCells(s, 0, 0, 80); got != strings.Repeat("R", 80) {
		t.Errorf("menu bar reverse video = %s", got)
	}
}

func TestMenuBarAboveTabBar(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	openFiles(t, a, "a.txt", "b.txt")
	l, _ := a.layout()
	if l.Menu.Y != 0 || l.Tabs.Y != 1 || l.Text.Y != 2 {
		t.Fatalf("layout = %+v", l)
	}
	if got := screenLines(s)[1]; !strings.HasPrefix(got, " a.txt │ b.txt") {
		t.Errorf("row 1 = %q", got)
	}
}

func TestF10OpensFileMenu(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	press(a, "F10")
	wantMenu(t, a, 0)
	if rowWith(s, 1, "Save", "Ctrl+S") < 0 {
		t.Errorf("no Save row in %q", screenLines(s))
	}
	if rowWith(s, 1, "Quit", "Ctrl+Q") < 0 {
		t.Errorf("no Quit row in %q", screenLines(s))
	}
	if _, _, vis := s.GetCursor(); vis {
		t.Error("cursor shown while the menu is open")
	}
	press(a, "F10")
	wantMenu(t, a, -1)
	if rowWith(s, 1, "Save", "Ctrl+S") >= 0 {
		t.Error("dropdown still drawn after closing")
	}
	press(a, "Alt+M")
	wantMenu(t, a, 0)
	press(a, "Alt+M")
	wantMenu(t, a, -1)
}

func TestMenuRunsCommand(t *testing.T) {
	a, _ := textApp(t, 80, 10, "one\ntwo")
	press(a, "F10", "Right")
	wantMenu(t, a, 1)
	press(a, "Down", "Down", "Down", "Down", "Down")
	if focusedCmd(a) != "edit.selectall" {
		t.Fatalf("focus on %s", focusedCmd(a))
	}
	press(a, "Enter")
	wantMenu(t, a, -1)
	if got := a.Active().Ed.SelectedText(); got != "one\ntwo" {
		t.Errorf("selected %q", got)
	}
}

func TestMenuKeysWrap(t *testing.T) {
	a, _ := newTestApp(t, 80, 10)
	press(a, "F10", "Up")
	if focusedCmd(a) != "file.quit" {
		t.Errorf("Up from the first item: %s", focusedCmd(a))
	}
	press(a, "Down")
	if focusedCmd(a) != "file.new" {
		t.Errorf("Down from the last item: %s", focusedCmd(a))
	}
	press(a, "Left")
	wantMenu(t, a, 4)
	if focusedCmd(a) != "help.keys" {
		t.Errorf("Left from File: focus on %s", focusedCmd(a))
	}
	press(a, "Right")
	wantMenu(t, a, 0)
}

func TestMenuLetterJumps(t *testing.T) {
	a, _ := newTestApp(t, 80, 10)
	press(a, "F10", "s")
	if focusedCmd(a) != "file.save" {
		t.Errorf("s: %s", focusedCmd(a))
	}
	press(a, "S")
	if focusedCmd(a) != "file.saveas" {
		t.Errorf("S again: %s", focusedCmd(a))
	}
	press(a, "s")
	if focusedCmd(a) != "file.save" {
		t.Errorf("s wraps: %s", focusedCmd(a))
	}
	press(a, "z") // no item starts with z
	if focusedCmd(a) != "file.save" {
		t.Errorf("z: %s", focusedCmd(a))
	}
	wantMenu(t, a, 0)
}

func TestMenuEsc(t *testing.T) {
	a, s := textApp(t, 80, 10, "abc")
	before := screenLines(s)
	press(a, "F10")
	typeText(a, "xq")
	press(a, "Backspace", "Delete", "Ctrl+V", "Tab", "Home", "Ctrl+Z")
	wantMenu(t, a, 0)
	press(a, "Esc")
	wantMenu(t, a, -1)
	ed := a.Active().Ed
	if got := ed.Buf.String(); got != "abc" || ed.Cursor != (buffer.Pos{}) {
		t.Errorf("buffer %q, cursor %v", got, ed.Cursor)
	}
	if got := screenLines(s); !reflect.DeepEqual(got, before) {
		t.Errorf("screen after Esc = %q, want %q", got, before)
	}
}

func TestMenuMouse(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	a.Draw()
	click(a, titleX(t, a, s, "Search")+2, 0)
	wantMenu(t, a, 2)
	y := rowWith(s, 1, "Go", "to", "line…", "Ctrl+L")
	if y < 0 {
		t.Fatalf("no Go to line row in %q", screenLines(s))
	}
	click(a, titleX(t, a, s, "Search")+1, y)
	wantMenu(t, a, -1)
	if a.prompt == nil || a.prompt.kind != promptGoto {
		t.Errorf("prompt = %+v", a.prompt)
	}
}

func TestMenuClickSwitchesAndCloses(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	a.Draw()
	click(a, titleX(t, a, s, "File"), 0)
	wantMenu(t, a, 0)
	click(a, titleX(t, a, s, "Edit"), 0)
	wantMenu(t, a, 1)
	click(a, titleX(t, a, s, "Edit"), 0) // the open title again
	wantMenu(t, a, -1)
	click(a, 75, 0) // the bar right of the titles: nothing opens
	wantMenu(t, a, -1)
}

func TestMenuClickOutsideCloses(t *testing.T) {
	a, s := textApp(t, 80, 10, "hello world\nsecond line")
	ed := a.Active().Ed
	press(a, "F10")
	l, _ := a.layout()
	x, y := 60, l.Text.Y+1
	mouse(a, x, y, tcell.ButtonPrimary, tcell.ModNone)
	mouse(a, x-40, y, tcell.ButtonPrimary, tcell.ModNone) // drag on
	mouse(a, x-40, y, tcell.ButtonNone, tcell.ModNone)
	wantMenu(t, a, -1)
	if ed.Cursor != (buffer.Pos{}) || ed.HasSel {
		t.Errorf("cursor %v, sel %v", ed.Cursor, ed.HasSel)
	}
	if rowWith(s, 1, "Save", "Ctrl+S") >= 0 {
		t.Error("dropdown still drawn")
	}
}

func TestMenuWheelIgnored(t *testing.T) {
	a, _ := textApp(t, 80, 10, numbered(50))
	press(a, "F10")
	l, _ := a.layout()
	mouse(a, 60, l.Text.Y+2, tcell.WheelDown, tcell.ModNone)
	wantMenu(t, a, 0)
	if top := a.Active().Ed.TopLine; top != 0 {
		t.Errorf("TopLine = %d", top)
	}
}

func TestMenuClosesPrompt(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	press(a, "Ctrl+F", "F10")
	wantMenu(t, a, 0)
	if a.prompt != nil || a.find != nil {
		t.Error("prompt still open")
	}
	press(a, "Esc", "Ctrl+L")
	click(a, titleX(t, a, s, "View"), 0)
	wantMenu(t, a, 3)
	if a.prompt != nil {
		t.Error("prompt still open after clicking a title")
	}
}

func TestNoMenuWhileDialog(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	a.Draw()
	x := titleX(t, a, s, "Edit")
	typeText(a, "x")
	press(a, "Ctrl+Q")
	if a.dialog == nil {
		t.Fatal("no dialog")
	}
	press(a, "F10", "Alt+M")
	click(a, x, 0)
	wantMenu(t, a, -1)
	if a.dialog == nil {
		t.Error("dialog closed")
	}
}

func TestMenuReflectsOverride(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	if err := a.opts.Keys.Override("file.save", []string{"Alt+W"}); err != nil {
		t.Fatal(err)
	}
	press(a, "F10")
	if rowWith(s, 1, "Save", "Alt+W") < 0 {
		t.Errorf("no Save Alt+W row in %q", screenLines(s))
	}
}

func TestViewToggleChecksAndPersists(t *testing.T) {
	a, s := textApp(t, 80, 10, "abc")
	press(a, "F10", "Right", "Right", "Right")
	wantMenu(t, a, 3)
	if rowWith(s, 1, "✓", "Line", "numbers") < 0 || rowWith(s, 1, "✓", "Soft", "wrap") < 0 ||
		rowWith(s, 1, "Show", "whitespace") < 0 {
		t.Fatalf("View menu = %q", screenLines(s))
	}
	if l, _ := a.layout(); l.Gutter.W != 5 {
		t.Fatalf("gutter width = %d", l.Gutter.W)
	}
	press(a, "Enter")
	l, _ := a.layout()
	if l.Gutter.W != 0 || a.opts.Config.LineNumbers {
		t.Errorf("gutter width = %d, LineNumbers = %v", l.Gutter.W, a.opts.Config.LineNumbers)
	}
	if got := screenLines(s)[l.Text.Y]; got != "abc" {
		t.Errorf("first text row = %q", got)
	}
	if got := readFile(t, a.opts.ConfigPath); !strings.Contains(got, "line_numbers = false") {
		t.Errorf("config file = %q", got)
	}
	press(a, "F10", "Left", "Left")
	wantMenu(t, a, 3)
	if rowWith(s, 1, "✓", "Line", "numbers") >= 0 || rowWith(s, 1, "Line", "numbers") < 0 {
		t.Errorf("Line numbers still checked: %q", screenLines(s))
	}
	press(a, "Down", "Enter", "F10", "Left", "Left", "Down", "Down", "Enter")
	if a.opts.Config.SoftWrap || !a.opts.Config.ShowWhitespace {
		t.Errorf("config = %+v", a.opts.Config)
	}
	got := readFile(t, a.opts.ConfigPath)
	if !strings.Contains(got, "soft_wrap = false") || !strings.Contains(got, "show_whitespace = true") {
		t.Errorf("config file = %q", got)
	}
}

func TestViewToggleSaveError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	a, s := newTestApp(t, 80, 10)
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	a.opts.ConfigPath = filepath.Join(dir, "config.toml") // missing, and cannot be created
	a.Exec("view.linenumbers")
	a.Draw()
	if !strings.HasPrefix(statusRow(s), "Could not save settings: ") {
		t.Errorf("status = %q", statusRow(s))
	}
	if a.opts.Config.LineNumbers {
		t.Error("the toggle did not take effect")
	}
}

func TestViewToggleNeverWritesBadConfig(t *testing.T) {
	a, s := textApp(t, 80, 10, "abc")
	bad := writeFile(t, "config.toml", "line_numbers = maybe\n")
	a.opts.ConfigPath = bad
	a.opts.ConfigReadOnly = true
	if l, _ := a.layout(); l.Gutter.W == 0 {
		t.Fatal("no gutter before the toggle")
	}
	press(a, "F10", "Left", "Left", "Enter") // View, Line numbers
	if l, _ := a.layout(); l.Gutter.W != 0 || a.opts.Config.LineNumbers {
		t.Errorf("gutter width = %d, LineNumbers = %v", l.Gutter.W, a.opts.Config.LineNumbers)
	}
	if got := statusRow(s); !strings.HasPrefix(got, "Settings not saved: config file has errors") {
		t.Errorf("status = %q", got)
	}
	if got := readFile(t, bad); got != "line_numbers = maybe\n" {
		t.Errorf("config file = %q", got)
	}
}

func TestViewToggleKeepsConfigEditedOnDisk(t *testing.T) {
	a, _ := newTestApp(t, 80, 10)
	// Written after startup, for example from a novim tab.
	edited := "tab_width = 8\n\n[keys]\n  \"file.save\" = [\"F2\"]\n"
	if err := os.WriteFile(a.opts.ConfigPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Exec("view.softwrap")
	if a.opts.Config.SoftWrap {
		t.Error("the toggle did not take effect")
	}
	got := readFile(t, a.opts.ConfigPath)
	for _, want := range []string{"soft_wrap = false", "tab_width = 8", `"file.save" = ["F2"]`, "line_numbers = true"} {
		if !strings.Contains(got, want) {
			t.Errorf("config file lacks %q:\n%s", want, got)
		}
	}
}

func TestViewToggleConfigBrokenAfterStartup(t *testing.T) {
	a, s := textApp(t, 80, 10, "abc")
	const broken = "line_numbers = maybe\n"
	if err := os.WriteFile(a.opts.ConfigPath, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Exec("view.whitespace")
	a.Draw()
	if !a.opts.Config.ShowWhitespace {
		t.Error("the toggle did not take effect for the session")
	}
	if got := statusRow(s); !strings.HasPrefix(got, "Settings not saved: ") {
		t.Errorf("status = %q", got)
	}
	if got := readFile(t, a.opts.ConfigPath); got != broken {
		t.Errorf("config file = %q", got)
	}
}

func TestViewToggleWithoutConfigPath(t *testing.T) {
	a, _ := newTestApp(t, 80, 10)
	path := a.opts.ConfigPath
	a.opts.ConfigPath = ""
	a.Exec("view.softwrap")
	if a.opts.Config.SoftWrap || a.currentStatus() != "" {
		t.Errorf("SoftWrap = %v, status %q", a.opts.Config.SoftWrap, a.currentStatus())
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("config file written")
	}
}

func TestCollapsedMenu(t *testing.T) {
	a, s := newTestApp(t, 30, 24)
	a.Draw()
	if got := screenLines(s)[0]; got != " ≡" {
		t.Errorf("row 0 = %q", got)
	}
	press(a, "F10")
	wantMenu(t, a, 0)
	if rowContaining(s, "Save") < 0 || rowContaining(s, "Find…") < 0 || rowContaining(s, "─") < 0 {
		t.Errorf("collapsed menu = %q", screenLines(s))
	}
	press(a, "Down", "Down", "Down", "Down", "Down") // to Quit
	if focusedCmd(a) != "file.quit" {
		t.Fatalf("focus on %s", focusedCmd(a))
	}
	press(a, "Down") // over the separator
	if focusedCmd(a) != "edit.undo" {
		t.Errorf("focus after the separator: %s", focusedCmd(a))
	}
	press(a, "Left", "Right")
	wantMenu(t, a, 0)
	click(a, 1, 0)
	wantMenu(t, a, -1)
	click(a, 1, 0)
	wantMenu(t, a, 0)
}

func TestNoMenuOnShortTerminal(t *testing.T) {
	a, s := textApp(t, 40, 3, "abc")
	if got := screenLines(s)[0]; got != " 1 │ abc" {
		t.Errorf("row 0 = %q", got)
	}
	press(a, "F10")
	wantMenu(t, a, -1)
	typeText(a, "x")
	if got := a.Active().Ed.Buf.String(); got != "xabc" {
		t.Errorf("buffer = %q", got)
	}
}

func TestMenuAbout(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	a.opts.Version = "0.1.0"
	press(a, "F10", "Left", "Down", "Enter")
	if got := statusRow(s); !strings.HasPrefix(got, "novim 0.1.0 — a modeless terminal text editor") {
		t.Errorf("status = %q", got)
	}
}

func TestPasteDroppedWhileMenuOrHelp(t *testing.T) {
	for _, open := range []string{"F10", "F1"} {
		a, _ := newTestApp(t, 80, 10)
		press(a, open)
		a.HandleEvent(tcell.NewEventPaste(true))
		typeText(a, "zz")
		a.HandleEvent(tcell.NewEventPaste(false))
		if got := a.Active().Ed.Buf.String(); got != "" {
			t.Errorf("%s: buffer = %q", open, got)
		}
	}
}

func TestHelpLines(t *testing.T) {
	lines := helpLines(keymap.Defaults())
	want := []string{
		"File",
		"  Save                    Ctrl+S",
		"  Redo                    Ctrl+Y, Ctrl+Shift+Z",
		"  Line numbers",
		"  Keyboard shortcuts      F1, Alt+H",
		"Movement and editing",
		"  Move by word            Ctrl+Left, Alt+Left, Alt+B / Ctrl+Right, Alt+Right, Alt+F",
		"  Start / end of line     Home / End, Ctrl+E",
		"  Extend selection — Shift + movement",
		"  Next / previous tab     Alt+PageDown / Alt+PageUp",
		"Copy reaches the system clipboard through your terminal (OSC 52). Inside tmux this needs: set -g set-clipboard on",
		"To paste from other applications, use your terminal's paste: Ctrl+Shift+V (Cmd+V on a Mac).",
		"To select text with the terminal itself, hold Shift while dragging (Option in Mac terminals).",
		"If your terminal keeps F1 or F10 for itself, use Alt+H for this help and Alt+M for the menu, or click the menu bar.",
	}
	have := map[string]bool{}
	for _, l := range lines {
		have[l] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("missing line %q", w)
		}
	}
	var heads []string
	for _, l := range lines {
		if l == "File" || l == "Edit" || l == "Search" || l == "View" || l == "Help" || l == "Movement and editing" {
			heads = append(heads, l)
		}
	}
	if !reflect.DeepEqual(heads, []string{"File", "Edit", "Search", "View", "Help", "Movement and editing"}) {
		t.Errorf("headings = %q", heads)
	}
}

func TestHelpScreen(t *testing.T) {
	a, s := textApp(t, 120, 100, "abc")
	before := screenLines(s)
	press(a, "F1")
	if a.help == nil {
		t.Fatal("help not open")
	}
	if rowWith(s, 0, "Save", "Ctrl+S") < 0 {
		t.Errorf("no Save row in %q", screenLines(s))
	}
	if rowContaining(s, "set -g set-clipboard on") < 0 {
		t.Errorf("no tmux note in %q", screenLines(s))
	}
	if _, _, vis := s.GetCursor(); vis {
		t.Error("cursor shown on the help screen")
	}
	typeText(a, "x")
	press(a, "Ctrl+V", "Enter", "F10")
	if a.Active().Ed.Buf.String() != "abc" || a.menu.open != -1 {
		t.Error("a key reached the editor")
	}
	press(a, "Esc")
	if a.help != nil {
		t.Fatal("Esc did not close help")
	}
	if got := screenLines(s); !reflect.DeepEqual(got, before) {
		t.Errorf("screen after help = %q, want %q", got, before)
	}
	for _, keys := range [][]string{{"F1", "q"}, {"Alt+H", "F1"}, {"F1", "Alt+H"}} {
		press(a, keys...)
		if a.help != nil {
			t.Errorf("%v left help open", keys)
		}
	}
}

func TestHelpFromMenu(t *testing.T) {
	a, _ := newTestApp(t, 80, 10)
	press(a, "F10", "Left", "Enter")
	wantMenu(t, a, -1)
	if a.help == nil {
		t.Error("help not open")
	}
}

func TestHelpScrolls(t *testing.T) {
	a, s := newTestApp(t, 200, 10)
	press(a, "F1")
	lines := helpLines(a.opts.Keys)
	if got := screenLines(s)[0]; got != lines[0] {
		t.Fatalf("row 0 = %q", got)
	}
	press(a, "Up")
	if got := screenLines(s)[0]; got != lines[0] {
		t.Errorf("Up at the top: row 0 = %q", got)
	}
	press(a, "Down")
	if got := screenLines(s)[0]; got != lines[1] {
		t.Errorf("Down: row 0 = %q", got)
	}
	press(a, "PageDown")
	if got := screenLines(s)[0]; got != lines[11] {
		t.Errorf("PageDown: row 0 = %q, want %q", got, lines[11])
	}
	press(a, "PageUp")
	if got := screenLines(s)[0]; got != lines[1] {
		t.Errorf("PageUp: row 0 = %q", got)
	}
	mouse(a, 5, 5, tcell.WheelDown, tcell.ModNone)
	if got := screenLines(s)[0]; got != lines[1+wheelStep] {
		t.Errorf("wheel: row 0 = %q", got)
	}
	click(a, 5, 5) // ignored
	if a.help == nil {
		t.Fatal("a click closed help")
	}
	for i := 0; i < 20; i++ {
		press(a, "PageDown")
	}
	rows := screenLines(s)
	if got := rows[len(rows)-1]; got != lines[len(lines)-1] {
		t.Errorf("last row at the end = %q, want %q", got, lines[len(lines)-1])
	}
	press(a, "Up")
	if got := screenLines(s)[len(rows)-1]; got != lines[len(lines)-2] {
		t.Errorf("Up from the end: last row = %q", got)
	}
}

func TestHelpWrapsAtWords(t *testing.T) {
	a, s := newTestApp(t, 40, 200)
	press(a, "F1")
	y := rowContaining(s, "Copy reaches")
	if y < 0 {
		t.Fatalf("no clipboard note in %q", screenLines(s))
	}
	rows := screenLines(s)[y : y+3]
	want := []string{
		"Copy reaches the system clipboard",
		"through your terminal (OSC 52). Inside",
		"tmux this needs: set -g set-clipboard on",
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("wrapped rows = %q", rows)
	}
}

func TestHelpTinyScreens(t *testing.T) {
	for _, size := range [][2]int{{10, 3}, {1, 1}} {
		a, s := newTestApp(t, size[0], size[1])
		press(a, "F1")
		if a.help == nil {
			t.Fatalf("%v: help did not open", size)
		}
		press(a, "Down", "PageDown", "PageDown", "Up", "PageUp")
		mouse(a, 0, 0, tcell.WheelDown, tcell.ModNone)
		s.SetSize(size[1], size[0]) // and turned sideways
		a.HandleEvent(tcell.NewEventResize(size[1], size[0]))
		press(a, "PageDown", "Esc")
		if a.help != nil {
			t.Errorf("%v: help still open", size)
		}
	}
}

func TestMenuNarrowScreens(t *testing.T) {
	for _, w := range []int{1, 2} {
		a, _ := textApp(t, w, 6, "abc\ndef")
		press(a, "F10", "Down")
		click(a, 0, 1)
		a.Draw() // must not panic
	}
}
