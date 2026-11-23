package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/fileio"
	"github.com/networkitout/novim/internal/ui"
)

// key sends one named key, redraws and returns HandleEvent's quit result.
func key(a *App, name string) bool {
	quit := a.HandleEvent(ui.ParseKey(name))
	a.Draw()
	return quit
}

// wantDialog checks that the open dialog shows msg.
func wantDialog(t *testing.T, a *App, msg string) {
	t.Helper()
	if a.dialog == nil {
		t.Fatalf("no dialog, want %q", msg)
	}
	if a.dialog.message != msg {
		t.Fatalf("dialog = %q, want %q", a.dialog.message, msg)
	}
}

func wantNoDialog(t *testing.T, a *App) {
	t.Helper()
	if a.dialog != nil {
		t.Fatalf("unexpected dialog %q", a.dialog.message)
	}
}

// wantPrompt checks that the prompt with label is open.
func wantPrompt(t *testing.T, a *App, label string) {
	t.Helper()
	if a.prompt == nil || a.prompt.label != label {
		got := "<none>"
		if a.prompt != nil {
			got = a.prompt.label
		}
		t.Fatalf("prompt = %s, want %s", got, label)
	}
}

// replaceField selects the focused field's text and types s over it.
func replaceField(a *App, s string) {
	press(a, "Ctrl+A")
	typeText(a, s)
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	if got := readFile(t, path); got != want {
		t.Errorf("%s = %q, want %q", filepath.Base(path), got, want)
	}
}

// modifiedFile opens a file holding "hello\n" and appends "!" to its line.
func modifiedFile(t *testing.T, a *App, name string) string {
	t.Helper()
	path := writeFile(t, name, "hello\n")
	mustOpen(t, a, path)
	press(a, "End")
	typeText(a, "!")
	return path
}

func mkdirs(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		var err error
		if strings.HasSuffix(n, "/") {
			err = os.Mkdir(filepath.Join(dir, n), 0o755)
		} else {
			err = os.WriteFile(filepath.Join(dir, n), nil, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestCompletePath(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "alpha.txt", "alpine/", "beta", ".hidden", ".hosts/")
	for _, c := range []struct {
		in, out string
		cands   []string
	}{
		{"/al", "/alp", []string{"alpha.txt", "alpine/"}},
		{"/alpi", "/alpine/", []string{"alpine/"}},
		{"/b", "/beta", []string{"beta"}},
		{"/.h", "/.h", []string{".hidden", ".hosts/"}},
		{"/.hi", "/.hidden", []string{".hidden"}},
		{"/", "/", []string{"alpha.txt", "alpine/", "beta"}},
		{"/zz", "/zz", nil},
		{"/missing/x", "/missing/x", nil},
		{"/beta/x", "/beta/x", nil},
	} {
		out, cands := completePath(dir + c.in)
		if out != dir+c.out || !reflect.DeepEqual(cands, c.cands) {
			t.Errorf("completePath(%q) = %q, %q; want %q, %q", c.in, strings.TrimPrefix(out, dir), cands, c.out, c.cands)
		}
	}
}

func TestCompletePathTruncates(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 10; i++ {
		mkdirs(t, dir, "f"+string(rune('0'+i)))
	}
	out, cands := completePath(dir + "/f")
	want := []string{"f0", "f1", "f2", "f3", "f4", "f5", "f6", "f7", "…"}
	if out != dir+"/f" || !reflect.DeepEqual(cands, want) {
		t.Errorf("got %q, %q", out, cands)
	}
}

func TestCompletePathRelativeAndTilde(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "alpha.txt", "alpine/")
	t.Chdir(dir)
	if out, cands := completePath("alpi"); out != "alpine/" || len(cands) != 1 {
		t.Errorf("relative: %q, %q", out, cands)
	}
	if out, cands := completePath(""); out != "alp" || len(cands) != 2 {
		t.Errorf("empty: %q, %q", out, cands)
	}
	t.Setenv("HOME", dir)
	if out, cands := completePath("~/alph"); out != "~/alpha.txt" || len(cands) != 1 {
		t.Errorf("tilde: %q, %q", out, cands)
	}
	if out, _ := completePath("~"); out != "~/" {
		t.Errorf("bare tilde: %q", out)
	}
}

func TestNewHasOneTab(t *testing.T) {
	a, _ := newTestApp(t, 40, 6)
	if len(a.tabs) != 1 || a.Active().Ed.Path != "" {
		t.Fatalf("tabs = %d", len(a.tabs))
	}
	p := writeFile(t, "a.txt", "hi\n")
	mustOpen(t, a, p)
	if len(a.tabs) != 1 || a.Active().Ed.Path != p {
		t.Errorf("opening into the pristine tab: %d tabs, active %q", len(a.tabs), a.Active().Ed.Path)
	}
}

func TestOpenPrompt(t *testing.T) {
	first := writeFile(t, "a.txt", "one\n")
	other := writeFile(t, "b.txt", "two\n")
	a, s := newTestApp(t, 200, 8)
	mustOpen(t, a, first)
	press(a, "Ctrl+O")
	wantPrompt(t, a, "Open")
	f := a.prompt.fields[0]
	if f.text != filepath.Dir(first)+"/" || f.cur != len(f.text) || f.all {
		t.Errorf("field = %+v", *f)
	}
	if row := promptRow(a, s, 0); !strings.HasPrefix(row, " Open: "+filepath.Dir(first)+"/") {
		t.Errorf("prompt row = %q", row)
	}
	replaceField(a, other)
	press(a, "Enter")
	if a.prompt != nil {
		t.Error("prompt still open")
	}
	if len(a.tabs) != 2 || a.active != 1 || a.Active().Ed.Path != other || a.Active().Ed.Buf.String() != "two" {
		t.Errorf("tabs %d, active %d %q", len(a.tabs), a.active, a.Active().Ed.Path)
	}
}

func TestOpenPromptUnnamedUsesWorkingDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	wd, _ := os.Getwd()
	a, _ := newTestApp(t, 80, 8)
	press(a, "Ctrl+O")
	if got := fieldText(a, 0); got != wd+"/" {
		t.Errorf("Open field = %q, want %q", got, wd+"/")
	}
	press(a, "Alt+S")
	wantPrompt(t, a, "Save as")
	if got := fieldText(a, 0); got != wd+"/" {
		t.Errorf("Save as field = %q", got)
	}
	mkdirs(t, dir, "rel.txt")
	press(a, "Ctrl+O")
	replaceField(a, "rel.txt")
	press(a, "Enter")
	if got := a.Active().Ed.Path; got != filepath.Join(wd, "rel.txt") {
		t.Errorf("relative open = %q", got)
	}
}

func TestOpenError(t *testing.T) {
	dir := t.TempDir()
	a, s := newTestApp(t, 200, 8)
	press(a, "Ctrl+O")
	replaceField(a, dir)
	press(a, "Enter")
	wantPrompt(t, a, "Open")
	if fieldText(a, 0) != dir {
		t.Errorf("field = %q", fieldText(a, 0))
	}
	if row := statusRow(s); !strings.Contains(row, "Cannot open "+dir+": ") {
		t.Errorf("status = %q", row)
	}
	if len(a.tabs) != 1 {
		t.Errorf("tabs = %d", len(a.tabs))
	}
}

func TestOpenPromptCompletion(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "alpha.txt", "alpine/", "beta")
	a, s := newTestApp(t, 200, 8)
	press(a, "Ctrl+O")
	replaceField(a, dir+"/al")
	press(a, "Tab")
	if got := fieldText(a, 0); got != dir+"/alp" {
		t.Errorf("after Tab = %q", got)
	}
	wantPromptInfo(t, a, s, "alpha.txt  alpine/")
	press(a, "Tab")
	if got := fieldText(a, 0); got != dir+"/alp" {
		t.Errorf("second Tab = %q", got)
	}
	typeText(a, "h")
	if a.prompt.info != "" {
		t.Errorf("info after typing = %q", a.prompt.info)
	}
	press(a, "Tab")
	if got := fieldText(a, 0); got != dir+"/alpha.txt" {
		t.Errorf("single match = %q", got)
	}
	press(a, "Enter")
	if got := a.Active().Ed.Path; got != dir+"/alpha.txt" {
		t.Errorf("opened %q", got)
	}
}

func TestTildeExpansion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	mkdirs(t, home, "f.txt")
	a, _ := newTestApp(t, 80, 8)
	press(a, "Ctrl+O")
	replaceField(a, "~/f.txt")
	press(a, "Enter")
	if got := a.Active().Ed.Path; got != filepath.Join(home, "f.txt") {
		t.Errorf("path = %q", got)
	}
}

func TestPathPromptsSwitchFromOtherPrompts(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	press(a, "Ctrl+F")
	press(a, "Ctrl+O")
	wantPrompt(t, a, "Open")
	if a.find != nil {
		t.Error("find state survived")
	}
	press(a, "Alt+S")
	wantPrompt(t, a, "Save as")
	press(a, "Ctrl+O")
	wantPrompt(t, a, "Open")
	press(a, "Esc")
	if a.prompt != nil {
		t.Error("Esc did not close Open")
	}
}

func TestSaveAsNewName(t *testing.T) {
	dir := t.TempDir()
	a, s := newTestApp(t, 200, 8)
	typeText(a, "x")
	press(a, "Ctrl+S")
	wantPrompt(t, a, "Save as")
	path := filepath.Join(dir, "new.txt")
	replaceField(a, path)
	press(a, "Enter")
	wantFile(t, path, "x\n")
	tab := a.Active()
	if a.prompt != nil || tab.Ed.Path != path || tab.Name() != "new.txt" || tab.Ed.Modified() {
		t.Errorf("prompt %v, path %q, modified %v", a.prompt != nil, tab.Ed.Path, tab.Ed.Modified())
	}
	if tab.Stamp == (fileio.Stamp{}) || tab.Ed.ReadOnly {
		t.Errorf("stamp %+v, read-only %v", tab.Stamp, tab.Ed.ReadOnly)
	}
	if row := statusRow(s); !strings.HasPrefix(row, "Saved new.txt") {
		t.Errorf("status = %q", row)
	}
	typeText(a, "y")
	press(a, "Ctrl+S") // a named, writable tab now saves directly
	wantFile(t, path, "xy\n")
}

func TestSaveAsSamePathSavesDirectly(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	press(a, "Alt+S")
	if got := fieldText(a, 0); got != path {
		t.Errorf("field = %q", got)
	}
	press(a, "Enter")
	wantNoDialog(t, a)
	wantFile(t, path, "hello!\n")
}

func TestSaveAsOverwriteConfirm(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	other := writeFile(t, "b.txt", "keep\n")
	press(a, "Alt+S")
	replaceField(a, other)
	press(a, "Enter")
	wantDialog(t, a, "b.txt exists. Overwrite?")
	if row := promptRow(a, s, 0); row != " b.txt exists. Overwrite?  [ Overwrite ]  [ Cancel ]" {
		t.Errorf("dialog row = %q", row)
	}
	press(a, "c")
	wantNoDialog(t, a)
	if a.prompt != nil {
		t.Error("Cancel left the Save as prompt open")
	}
	wantFile(t, other, "keep\n")
	if a.Active().Ed.Path != path || !a.Active().Ed.Modified() {
		t.Errorf("tab changed: %q", a.Active().Ed.Path)
	}

	press(a, "Alt+S")
	replaceField(a, other)
	press(a, "Enter", "O")
	wantFile(t, other, "hello!\n")
	wantFile(t, path, "hello\n")
	if tab := a.Active(); tab.Ed.Path != other || tab.Name() != "b.txt" || tab.Ed.Modified() || a.prompt != nil {
		t.Errorf("after overwrite: %q modified %v", tab.Ed.Path, tab.Ed.Modified())
	}
}

func TestSaveAsOpenInAnotherTab(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	first := writeFile(t, "a.txt", "one\n")
	mustOpen(t, a, first)
	second := modifiedFile(t, a, "b.txt")
	press(a, "Alt+S")
	replaceField(a, first)
	press(a, "Enter")
	wantNoDialog(t, a)
	wantPrompt(t, a, "Save as")
	if fieldText(a, 0) != first {
		t.Errorf("field = %q", fieldText(a, 0))
	}
	if row := statusRow(s); !strings.HasPrefix(row, "a.txt is open in another tab") {
		t.Errorf("status = %q", row)
	}
	wantFile(t, first, "one\n")
	wantFile(t, second, "hello\n")
	if a.tabs[0].Ed.Path != first || a.tabs[1].Ed.Path != second || !a.tabs[1].Ed.Modified() {
		t.Errorf("tabs changed: %q %q", a.tabs[0].Ed.Path, a.tabs[1].Ed.Path)
	}
}

func TestSaveAsEmptyPathDoesNothing(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	typeText(a, "x")
	press(a, "Alt+S", "Ctrl+A", "Backspace", "Enter")
	wantPrompt(t, a, "Save as")
	wantNoDialog(t, a)
	if a.status != "" || a.Active().Ed.Path != "" {
		t.Errorf("status %q, path %q", a.status, a.Active().Ed.Path)
	}
}

func TestSaveAsFailureKeepsPrompt(t *testing.T) {
	dir := t.TempDir()
	a, s := newTestApp(t, 200, 8)
	typeText(a, "x")
	press(a, "Alt+S")
	target := filepath.Join(dir, "sub", "new.txt")
	replaceField(a, target)
	press(a, "Enter")
	wantPrompt(t, a, "Save as")
	if fieldText(a, 0) != target {
		t.Errorf("field = %q", fieldText(a, 0))
	}
	if row := statusRow(s); !strings.HasPrefix(row, "Save failed: ") {
		t.Errorf("status = %q", row)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Errorf("directory created: %v", err)
	}
	if tab := a.Active(); tab.Ed.Path != "" || !tab.Ed.Modified() {
		t.Errorf("tab changed: %q", tab.Ed.Path)
	}
	replaceField(a, dir) // a directory is never overwritten
	press(a, "Enter")
	wantNoDialog(t, a)
	wantPrompt(t, a, "Save as")
	if row := statusRow(s); !strings.HasPrefix(row, "Save failed: ") {
		t.Errorf("status = %q", row)
	}
}

func TestSaveAsUnwritableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	a, s := newTestApp(t, 200, 8)
	typeText(a, "x")
	press(a, "Alt+S")
	replaceField(a, filepath.Join(dir, "new.txt"))
	press(a, "Enter")
	wantPrompt(t, a, "Save as")
	if row := statusRow(s); !strings.HasPrefix(row, "Save failed: ") {
		t.Errorf("status = %q", row)
	}
}

func TestSaveReadOnlyOpensSaveAs(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write read-only files")
	}
	path := writeFile(t, "a.txt", "hello\n")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	a, s := newTestApp(t, 200, 8)
	mustOpen(t, a, path)
	press(a, "Ctrl+S")
	wantPrompt(t, a, "Save as")
	if fieldText(a, 0) != path {
		t.Errorf("field = %q", fieldText(a, 0))
	}
	press(a, "Enter") // the read-only file itself: confirm first
	wantDialog(t, a, "a.txt exists. Overwrite?")
	press(a, "Esc")
	wantFile(t, path, "hello\n")
	target := filepath.Join(t.TempDir(), "copy.txt")
	press(a, "Alt+S")
	replaceField(a, target)
	press(a, "Enter")
	wantFile(t, target, "hello\n")
	tab := a.Active()
	if tab.Ed.ReadOnly || tab.StatusNote != "" || tab.Ed.Path != target {
		t.Errorf("read-only %v, note %q, path %q", tab.Ed.ReadOnly, tab.StatusNote, tab.Ed.Path)
	}
	a.status = ""
	a.Draw()
	if row := statusRow(s); strings.Contains(row, "read-only") {
		t.Errorf("status = %q", row)
	}
}

func TestNotUTF8CannotSave(t *testing.T) {
	path := writeFile(t, "a.bin", string([]byte{0xff, 'a'}))
	a, s := newTestApp(t, 200, 8)
	mustOpen(t, a, path)
	for _, k := range []string{"Ctrl+S", "Alt+S"} {
		a.status = ""
		press(a, k)
		if a.prompt != nil {
			t.Errorf("%s opened a prompt", k)
		}
		if row := statusRow(s); !strings.HasPrefix(row, "Cannot save: a.bin is not UTF-8 (opened read-only)") {
			t.Errorf("%s: status = %q", k, row)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != string([]byte{0xff, 'a'}) {
		t.Errorf("file = %q", got)
	}
}

func TestQuitUnsavedSave(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	if key(a, "Ctrl+Q") {
		t.Fatal("quit without asking")
	}
	wantDialog(t, a, "Save changes to a.txt?")
	if row := promptRow(a, s, 0); row != " Save changes to a.txt?  [ Save ]  [ Don't save ]  [ Cancel ]" {
		t.Errorf("dialog row = %q", row)
	}
	if !key(a, "s") {
		t.Error("Save did not quit")
	}
	wantFile(t, path, "hello!\n")
}

func TestQuitUnsavedDont(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	key(a, "Ctrl+Q")
	if !key(a, "D") {
		t.Error("Don't save did not quit")
	}
	wantFile(t, path, "hello\n")
}

func TestQuitUnsavedCancel(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	key(a, "Ctrl+Q")
	if key(a, "Esc") {
		t.Error("Esc quit")
	}
	wantNoDialog(t, a)
	if ed := a.Active().Ed; ed.Buf.String() != "hello!" || !ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	wantFile(t, path, "hello\n")
	key(a, "Ctrl+Q")
	if key(a, "C") || a.dialog != nil {
		t.Error("C did not cancel")
	}
}

func TestQuitUnmodifiedQuitsAtOnce(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	if !key(a, "Ctrl+Q") {
		t.Error("did not quit")
	}
}

func TestQuitTwoModifiedTabs(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	modifiedFile(t, a, "a.txt")
	modifiedFile(t, a, "b.txt")
	mustOpen(t, a, writeFile(t, "c.txt", "c\n"))
	key(a, "Ctrl+Q")
	wantDialog(t, a, "Save changes to a.txt?")
	if a.active != 0 {
		t.Errorf("active = %d, want 0", a.active)
	}
	if key(a, "d") {
		t.Fatal("quit after the first tab")
	}
	wantDialog(t, a, "Save changes to b.txt?")
	if a.active != 1 {
		t.Errorf("active = %d, want 1", a.active)
	}
	if !key(a, "d") {
		t.Error("did not quit after the second tab")
	}
}

func TestQuitChainSaveAsCancelled(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	typeText(a, "x")
	modifiedFile(t, a, "b.txt")
	key(a, "Ctrl+Q")
	wantDialog(t, a, "Save changes to untitled?")
	if a.active != 0 {
		t.Errorf("active = %d", a.active)
	}
	key(a, "S")
	wantPrompt(t, a, "Save as")
	if key(a, "Esc") || a.quit {
		t.Fatal("quit after the Save as prompt was cancelled")
	}
	if len(a.tabs) != 2 || !a.tabs[0].Ed.Modified() || !a.tabs[1].Ed.Modified() || a.prompt != nil || a.dialog != nil {
		t.Errorf("tabs %d, prompt %v, dialog %v", len(a.tabs), a.prompt != nil, a.dialog != nil)
	}
}

func TestQuitChainSaveAsContinues(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	typeText(a, "x")
	second := modifiedFile(t, a, "b.txt")
	key(a, "Ctrl+Q")
	key(a, "s")
	target := filepath.Join(t.TempDir(), "x.txt")
	replaceField(a, target)
	if key(a, "Enter") {
		t.Fatal("quit before asking about the second tab")
	}
	wantFile(t, target, "x\n")
	wantDialog(t, a, "Save changes to b.txt?")
	if !key(a, "s") {
		t.Error("did not quit")
	}
	wantFile(t, second, "hello!\n")
}

func TestCloseUnsaved(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	first := writeFile(t, "a.txt", "one\n")
	mustOpen(t, a, first)
	path := modifiedFile(t, a, "b.txt")
	press(a, "Ctrl+W")
	wantDialog(t, a, "Save changes to b.txt?")
	press(a, "c")
	if len(a.tabs) != 2 {
		t.Fatalf("Cancel closed the tab")
	}
	press(a, "Ctrl+W", "s")
	wantFile(t, path, "hello!\n")
	if len(a.tabs) != 1 || a.Active().Ed.Path != first {
		t.Errorf("tabs %d, active %q", len(a.tabs), a.Active().Ed.Path)
	}
	if a.quit {
		t.Error("close quit")
	}
}

func TestCloseSaveAsCancelled(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	typeText(a, "x")
	press(a, "Ctrl+W", "s")
	wantPrompt(t, a, "Save as")
	press(a, "Esc")
	if len(a.tabs) != 1 || a.Active().Ed.Buf.String() != "x" || !a.Active().Ed.Modified() {
		t.Errorf("tab closed or changed: %q", a.Active().Ed.Buf.String())
	}
}

func TestCloseLastTabLeavesEmpty(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	mustOpen(t, a, writeFile(t, "a.txt", "one\n"))
	press(a, "Ctrl+W")
	if len(a.tabs) != 1 || a.active != 0 || a.quit {
		t.Fatalf("tabs %d, active %d, quit %v", len(a.tabs), a.active, a.quit)
	}
	if ed := a.Active().Ed; ed.Path != "" || ed.Buf.String() != "" || ed.Modified() {
		t.Errorf("tab = %q %q", ed.Path, ed.Buf.String())
	}
	typeText(a, "x")
	press(a, "Ctrl+W", "d")
	if len(a.tabs) != 1 || a.Active().Ed.Buf.String() != "" || a.quit {
		t.Errorf("after Don't save: tabs %d, buffer %q", len(a.tabs), a.Active().Ed.Buf.String())
	}
}

func TestFileNewAddsTab(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	typeText(a, "x")
	press(a, "Ctrl+N")
	if len(a.tabs) != 2 || a.active != 1 || a.Active().Ed.Buf.String() != "" {
		t.Errorf("tabs %d, active %d", len(a.tabs), a.active)
	}
}

// changeOnDisk rewrites path with content of a different size, so the
// change is seen even where mtimes are coarse.
func changeOnDisk(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangedOnDiskReload(t *testing.T) {
	path := writeFile(t, "a.txt", "hello world\nsecond line\nthird\n")
	a, s := newTestApp(t, 200, 8)
	mustOpen(t, a, path)
	press(a, "Ctrl+End")
	typeText(a, "!")
	changeOnDisk(t, path, "hi\r\n")
	press(a, "Ctrl+S")
	wantDialog(t, a, "a.txt changed on disk.")
	if row := promptRow(a, s, 0); row != " a.txt changed on disk.  [ Overwrite (Alt+O) ]  [ Reload (Alt+R) ]  [ Cancel ]" {
		t.Errorf("dialog row = %q", row)
	}
	press(a, "Alt+R")
	wantNoDialog(t, a)
	ed := a.Active().Ed
	if ed.Buf.String() != "hi" || ed.Modified() || !ed.CRLF {
		t.Errorf("buffer %q, modified %v, CRLF %v", ed.Buf.String(), ed.Modified(), ed.CRLF)
	}
	if ed.Cursor != ed.Buf.Clamp(ed.Cursor) || ed.Cursor.Line != 0 {
		t.Errorf("cursor %v not clamped", ed.Cursor)
	}
	press(a, "Ctrl+Z") // the reload is one undoable edit: the user's text comes back
	if ed := a.Active().Ed; ed.Buf.String() != "hello world\nsecond line\nthird!" || !ed.Modified() {
		t.Errorf("undo after reload: buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	press(a, "Ctrl+Y")
	if ed := a.Active().Ed; ed.Buf.String() != "hi" || ed.Modified() {
		t.Errorf("redo: buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	wantFile(t, path, "hi\r\n")
	press(a, "End")
	typeText(a, "!")
	press(a, "Ctrl+S") // the stamp was refreshed: no dialog
	wantNoDialog(t, a)
	wantFile(t, path, "hi!\r\n")
}

func TestChangedOnDiskOverwrite(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	changeOnDisk(t, path, "external change\n")
	press(a, "Ctrl+S")
	wantDialog(t, a, "a.txt changed on disk.")
	press(a, "Enter")
	wantNoDialog(t, a)
	wantFile(t, path, "external change\n")
	if !a.Active().Ed.Modified() {
		t.Error("Cancel cleared modified")
	}
	press(a, "Ctrl+S", "o")
	wantDialog(t, a, "a.txt changed on disk.") // a bare letter does nothing
	wantFile(t, path, "external change\n")
	press(a, "Alt+O")
	wantNoDialog(t, a)
	wantFile(t, path, "hello!\n")
	if a.Active().Ed.Modified() {
		t.Error("still modified after overwrite")
	}
	typeText(a, "?")
	press(a, "Ctrl+S")
	wantNoDialog(t, a)
}

func TestChangedOnDiskMissingFile(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	press(a, "Ctrl+S")
	wantNoDialog(t, a)
	wantFile(t, path, "hello!\n")
}

func TestChangedOnDiskReloadFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads unreadable files")
	}
	a, s := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	changeOnDisk(t, path, "external change\n")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) })
	press(a, "Ctrl+S", "Alt+R")
	if row := statusRow(s); !strings.HasPrefix(row, "Cannot open "+path+": ") {
		t.Errorf("status = %q", row)
	}
	if ed := a.Active().Ed; ed.Buf.String() != "hello!" || !ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
}

func TestQuitSaveChangedOnDisk(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	changeOnDisk(t, path, "external change\n")
	key(a, "Ctrl+Q")
	key(a, "s")
	wantDialog(t, a, "a.txt changed on disk.")
	if key(a, "Esc") {
		t.Fatal("Cancel quit")
	}
	key(a, "Ctrl+Q")
	key(a, "s")
	if !key(a, "Alt+O") {
		t.Error("Overwrite did not continue the quit")
	}
	wantFile(t, path, "hello!\n")
}

func TestChangedOnDiskIgnoresLetters(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	changeOnDisk(t, path, "external change\n")
	press(a, "Ctrl+S")
	typeText(a, "abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ return")
	wantDialog(t, a, "a.txt changed on disk.")
	if ed := a.Active().Ed; ed.Buf.String() != "hello!" || !ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	wantFile(t, path, "external change\n")
	for _, k := range []string{"Right", "Tab", "Left", "Shift+Tab", "Alt+C", "Alt+X"} {
		press(a, k)
		wantDialog(t, a, "a.txt changed on disk.")
		if a.dialog.focus != 2 {
			t.Fatalf("after %s focus = %d, want Cancel", k, a.dialog.focus)
		}
	}
	x := buttonX(t, a, s, "Cancel") - 2
	l, _ := a.layout()
	if got := reversedCells(s, l.Prompt.Y, x-1, x+len("[ Cancel ]")+1); got != "."+strings.Repeat("R", 10)+"." {
		t.Errorf("focused button = %s", got)
	}
	press(a, "Enter")
	wantNoDialog(t, a)
	if ed := a.Active().Ed; ed.Buf.String() != "hello!" || !ed.Modified() {
		t.Errorf("after Enter: buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	wantFile(t, path, "external change\n")
}

func TestChangedOnDiskClick(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	changeOnDisk(t, path, "external change\n")
	press(a, "Ctrl+S")
	l, _ := a.layout()
	click(a, buttonX(t, a, s, "Reload (Alt+R)"), l.Prompt.Y)
	wantNoDialog(t, a)
	ed := a.Active().Ed
	if ed.Buf.String() != "external change" || ed.Modified() {
		t.Errorf("after Reload: buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	press(a, "Ctrl+Z")
	if ed.Buf.String() != "hello!" || !ed.Modified() {
		t.Errorf("after undo: buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	changeOnDisk(t, path, "changed again\n")
	press(a, "Ctrl+S")
	wantDialog(t, a, "a.txt changed on disk.")
	click(a, buttonX(t, a, s, "Overwrite (Alt+O)"), l.Prompt.Y)
	wantNoDialog(t, a)
	wantFile(t, path, "hello!\n")
	if ed.Modified() {
		t.Error("modified after Overwrite")
	}
}

// reversedCells marks each cell of row y from x0 to x1 with R when it is in
// reverse video, else '.'.
func reversedCells(s tcell.SimulationScreen, y, x0, x1 int) string {
	cells, w, _ := s.GetContents()
	var sb strings.Builder
	for x := x0; x < x1; x++ {
		if _, _, attr := cells[y*w+x].Style.Decompose(); attr&tcell.AttrReverse != 0 {
			sb.WriteByte('R')
		} else {
			sb.WriteByte('.')
		}
	}
	return sb.String()
}

// buttonX is the screen column of the middle of the dialog button label.
func buttonX(t *testing.T, a *App, s tcell.SimulationScreen, label string) int {
	t.Helper()
	row := promptRow(a, s, 0)
	i := strings.Index(row, "[ "+label+" ]")
	if i < 0 {
		t.Fatalf("no %q in %q", label, row)
	}
	return len([]rune(row[:i])) + 2
}

func TestDialogMouseClick(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	key(a, "Ctrl+Q")
	l, _ := a.layout()
	click(a, 3, l.Prompt.Y) // the message: ignored
	wantDialog(t, a, "Save changes to a.txt?")
	click(a, buttonX(t, a, s, "Cancel"), l.Prompt.Y)
	wantNoDialog(t, a)
	if a.quit {
		t.Error("Cancel quit")
	}
	key(a, "Ctrl+Q")
	click(a, buttonX(t, a, s, "Save"), l.Prompt.Y)
	if !a.quit {
		t.Error("clicking Save did not quit")
	}
	wantFile(t, path, "hello!\n")
}

func TestDialogKeys(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	ed := a.Active().Ed
	key(a, "Ctrl+Q")
	for _, k := range []string{"x", "Ctrl+S", "Ctrl+W", "Ctrl+Z", "Backspace", "Ctrl+V", "PageDown", "Alt+S"} {
		if key(a, k) {
			t.Fatalf("%s quit", k)
		}
	}
	wantDialog(t, a, "Save changes to a.txt?")
	if ed.Buf.String() != "hello!" || len(a.tabs) != 1 || a.prompt != nil {
		t.Errorf("an ignored key acted: %q", ed.Buf.String())
	}
	wantFile(t, path, "hello\n")
	if a.dialog.focus != 0 {
		t.Errorf("initial focus = %d", a.dialog.focus)
	}
	press(a, "Right", "Right")
	if a.dialog.focus != 2 {
		t.Errorf("focus = %d", a.dialog.focus)
	}
	x := buttonX(t, a, s, "Cancel") - 2
	l, _ := a.layout()
	if got := reversedCells(s, l.Prompt.Y, x-1, x+len("[ Cancel ]")+1); got != "."+strings.Repeat("R", 10)+"." {
		t.Errorf("focused button = %s", got)
	}
	press(a, "Tab") // wraps to Save
	press(a, "Shift+Tab", "Left")
	if a.dialog.focus != 1 {
		t.Errorf("focus = %d", a.dialog.focus)
	}
	press(a, "Left", "Right")
	if !key(a, "Enter") { // Don't save
		t.Error("Enter did not activate Don't save")
	}
	wantFile(t, path, "hello\n")
}

func TestDialogIgnoresPasteAndWheel(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	path := modifiedFile(t, a, "a.txt")
	key(a, "Ctrl+Q")
	a.HandleEvent(tcell.NewEventPaste(true))
	typeText(a, "s")
	a.HandleEvent(tcell.NewEventPaste(false))
	mouse(a, 5, 1, tcell.WheelDown, tcell.ModNone)
	wantDialog(t, a, "Save changes to a.txt?")
	if a.Active().Ed.Buf.String() != "hello!" || a.quit {
		t.Errorf("buffer %q, quit %v", a.Active().Ed.Buf.String(), a.quit)
	}
	wantFile(t, path, "hello\n")
}
