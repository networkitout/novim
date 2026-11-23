package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/fileio"
)

const recoveryMessage = "Unsaved changes from a previous session were found for "

// recoveryFiles lists the files in the app's recovery directory.
func recoveryFiles(t *testing.T, a *App) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(a.opts.StateDir, "recovery"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// recovered returns the recovery file content for path, failing when there
// is none.
func recovered(t *testing.T, a *App, path string) string {
	t.Helper()
	got, ok := fileio.ReadRecovery(a.opts.StateDir, absPath(t, path))
	if !ok {
		t.Fatalf("no recovery file for %s", filepath.Base(path))
	}
	return got
}

func wantNoRecovery(t *testing.T, a *App, path string) {
	t.Helper()
	if got, ok := fileio.ReadRecovery(a.opts.StateDir, absPath(t, path)); ok {
		t.Errorf("recovery file for %s exists: %q", filepath.Base(path), got)
	}
}

func absPath(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// withRecovery writes a recovery file holding content for path.
func withRecovery(t *testing.T, a *App, path, content string) {
	t.Helper()
	if err := fileio.WriteRecovery(a.opts.StateDir, absPath(t, path), content); err != nil {
		t.Fatal(err)
	}
}

func TestFlushWritesModifiedOnly(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	clean := writeFile(t, "clean.txt", "same\n")
	mustOpen(t, a, clean)
	dirty := modifiedFile(t, a, "dirty.txt")
	press(a, "Ctrl+N")
	typeText(a, "unnamed")
	a.FlushRecovery()
	if files := recoveryFiles(t, a); len(files) != 1 {
		t.Fatalf("recovery files = %v, want exactly one", files)
	}
	if got, want := recovered(t, a, dirty), a.tabs[1].Ed.Text(); got != want || got != "hello!\n" {
		t.Errorf("recovery = %q, want %q", got, want)
	}
	wantNoRecovery(t, a, clean)
	wantFile(t, dirty, "hello\n") // the user's file is untouched
}

func TestFlushWritesWhatSaveWould(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := writeFile(t, "crlf.txt", "one\r\ntwo\r\n")
	mustOpen(t, a, p)
	typeText(a, "x")
	a.FlushRecovery()
	if got := recovered(t, a, p); got != "xone\r\ntwo\r\n" {
		t.Errorf("recovery = %q", got)
	}
}

func TestFlushSkipsUnchanged(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	rp := fileio.RecoveryPath(a.opts.StateDir, absPath(t, p))
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(rp, old, old); err != nil {
		t.Fatal(err)
	}
	a.FlushRecovery()
	fi, err := os.Stat(rp)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(old) {
		t.Errorf("unchanged content rewritten: mtime %v, want %v", fi.ModTime(), old)
	}
	typeText(a, "?")
	a.FlushRecovery()
	if got := recovered(t, a, p); got != "hello!?\n" {
		t.Errorf("after an edit recovery = %q", got)
	}
}

func TestFlushRemovesWhenUndoneToSaved(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	recovered(t, a, p)
	press(a, "Ctrl+Z")
	if a.Active().Ed.Modified() {
		t.Fatal("still modified after undo")
	}
	a.FlushRecovery()
	wantNoRecovery(t, a, p)
}

func TestFlushSkipsNotUTF8(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := writeFile(t, "bin.txt", "a\xffb\n")
	mustOpen(t, a, p)
	a.Active().Ed.Hist.MarkUnsaved() // as if it had been changed somehow
	a.FlushRecovery()
	if files := recoveryFiles(t, a); len(files) != 0 {
		t.Errorf("recovery files = %v", files)
	}
}

func TestSaveRemovesRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	recovered(t, a, p)
	press(a, "Ctrl+S")
	wantFile(t, p, "hello!\n")
	wantNoRecovery(t, a, p)
}

func TestFailedSaveKeepsRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	a.save = func(string, string) (fileio.Stamp, bool, error) {
		return fileio.Stamp{}, false, errors.New("disk full")
	}
	press(a, "Ctrl+S")
	if got := recovered(t, a, p); got != "hello!\n" {
		t.Errorf("recovery = %q", got)
	}
}

func TestSaveAsRemovesRecoveryForBothPaths(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	newPath := filepath.Join(filepath.Dir(p), "b.txt")
	withRecovery(t, a, newPath, "stale\n")
	a.FlushRecovery()
	recovered(t, a, p)
	press(a, "Alt+S")
	wantPrompt(t, a, "Save as")
	replaceField(a, newPath)
	press(a, "Enter")
	wantFile(t, newPath, "hello!\n")
	wantNoRecovery(t, a, p)
	wantNoRecovery(t, a, newPath)
}

func TestDontSaveRemovesRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	recovered(t, a, p)
	press(a, "Ctrl+W")
	wantDialog(t, a, "Save changes to a.txt?")
	press(a, "d")
	wantNoRecovery(t, a, p)
	wantFile(t, p, "hello\n")
}

func TestQuitDontSaveRemovesRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	press(a, "Ctrl+Q", "d")
	if !a.quit {
		t.Fatal("did not quit")
	}
	wantNoRecovery(t, a, p)
}

func TestCancelKeepsRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	press(a, "Ctrl+W", "c")
	recovered(t, a, p)
}

func TestCloseUnmodifiedRemovesRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	press(a, "Ctrl+Z") // unmodified again, before any flush noticed
	press(a, "Ctrl+W")
	wantNoDialog(t, a)
	wantNoRecovery(t, a, p)
}

func TestCloseInactiveTabRemovesRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	press(a, "Ctrl+Z")
	mustOpen(t, a, writeFile(t, "b.txt", "b\n"))
	a.closeTab(0) // as clicking the first tab's close button does
	if len(a.tabs) != 1 || a.Active().Name() != "b.txt" {
		t.Fatalf("tabs %d, active %q", len(a.tabs), a.Active().Name())
	}
	wantNoRecovery(t, a, p)
}

func TestReloadKeepsRecovery(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	changeOnDisk(t, p, "changed elsewhere\n")
	press(a, "Ctrl+S")
	wantDialog(t, a, "a.txt changed on disk.")
	press(a, "Alt+R")
	if got := recovered(t, a, p); got != "hello!\n" { // the edits are still reachable by undo
		t.Errorf("recovery after Reload = %q", got)
	}
	a.FlushRecovery() // unmodified now: the usual rule removes it
	wantNoRecovery(t, a, p)
	press(a, "Ctrl+Z")
	a.FlushRecovery()
	if got := recovered(t, a, p); got != "hello!\n" {
		t.Errorf("recovery after undoing the reload = %q", got)
	}
}

func TestRecoverOffered(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	withRecovery(t, a, p, "new\n")
	mustOpen(t, a, p)
	wantDialog(t, a, recoveryMessage+"a.txt.")
	if row := promptRow(a, s, 0); !strings.Contains(row, "Unsaved changes from a previous session") ||
		!strings.Contains(row, "[ Recover ]") || !strings.Contains(row, "[ Discard (Alt+D) ]") {
		t.Errorf("dialog row = %q", row)
	}
	// The pending offer's file is not touched by a flush.
	a.FlushRecovery()
	if got := recovered(t, a, p); got != "new\n" {
		t.Fatalf("recovery before choosing = %q", got)
	}
	press(a, "r")
	wantNoDialog(t, a)
	ed := a.Active().Ed
	if ed.Buf.String() != "new" || !ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	a.FlushRecovery()
	if got := recovered(t, a, p); got != "new\n" { // kept until the next save
		t.Errorf("recovery after Recover = %q", got)
	}
	press(a, "Ctrl+Z")
	if ed.Buf.String() != "old" || ed.Modified() {
		t.Errorf("after undo: buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	press(a, "Ctrl+Y")
	press(a, "Ctrl+S")
	wantFile(t, p, "new\n")
	wantNoRecovery(t, a, p)
}

func TestDiscardRecovery(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	withRecovery(t, a, p, "new\n")
	mustOpen(t, a, p)
	wantDialog(t, a, recoveryMessage+"a.txt.")
	press(a, "d")
	wantDialog(t, a, recoveryMessage+"a.txt.") // a bare letter does not discard
	press(a, "Alt+D")
	wantNoDialog(t, a)
	if ed := a.Active().Ed; ed.Buf.String() != "old" || ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	wantNoRecovery(t, a, p)
}

func TestRecoveryDialogKeys(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	withRecovery(t, a, p, "new\n")
	mustOpen(t, a, p)
	if row := promptRow(a, s, 0); !strings.HasSuffix(row, "[ Recover ]  [ Discard (Alt+D) ]") {
		t.Errorf("dialog row = %q", row)
	}
	typeText(a, "abcdefghijklmnopqstuvwxyz ABCDEFGHIJKLMNOPQSTUVWXYZ") // all but r
	for _, k := range []string{"Esc", "Right", "Tab", "Left", "Shift+Tab", "Alt+R", "Alt+X"} {
		press(a, k)
		wantDialog(t, a, recoveryMessage+"a.txt.")
		if a.dialog.focus != 0 {
			t.Fatalf("after %s focus = %d, want Recover", k, a.dialog.focus)
		}
	}
	if ed := a.Active().Ed; ed.Buf.String() != "old" || ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	if got := recovered(t, a, p); got != "new\n" {
		t.Fatalf("recovery = %q", got)
	}
	press(a, "R")
	wantNoDialog(t, a)
	if ed := a.Active().Ed; ed.Buf.String() != "new" {
		t.Errorf("after R: buffer %q", ed.Buf.String())
	}
}

func TestRecoveryDialogClick(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	withRecovery(t, a, p, "new\n")
	mustOpen(t, a, p)
	l, _ := a.layout()
	click(a, buttonX(t, a, s, "Discard (Alt+D)"), l.Prompt.Y)
	wantNoDialog(t, a)
	wantNoRecovery(t, a, p)

	q := writeFile(t, "b.txt", "old\n")
	withRecovery(t, a, q, "new\n")
	mustOpen(t, a, q)
	wantDialog(t, a, recoveryMessage+"b.txt.")
	l, _ = a.layout()
	click(a, buttonX(t, a, s, "Recover"), l.Prompt.Y)
	wantNoDialog(t, a)
	if ed := a.Active().Ed; ed.Buf.String() != "new" || !ed.Modified() {
		t.Errorf("after Recover: buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
}

func TestEscDoesNotDismissRecovery(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	withRecovery(t, a, p, "new\n")
	mustOpen(t, a, p)
	press(a, "Esc")
	wantDialog(t, a, recoveryMessage+"a.txt.") // a choice must be made
	typeText(a, "x")                           // other keys are ignored too
	wantDialog(t, a, recoveryMessage+"a.txt.")
	if ed := a.Active().Ed; ed.Buf.String() != "old" || ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
	a.FlushRecovery()
	if got := recovered(t, a, p); got != "new\n" {
		t.Fatalf("recovery while the dialog is open = %q", got)
	}
	press(a, "Alt+D")
	wantNoDialog(t, a)
	wantNoRecovery(t, a, p)
}

func TestIdenticalRecoveryRemovedSilently(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "same\r\n")
	withRecovery(t, a, p, "same\r\n")
	mustOpen(t, a, p)
	wantNoDialog(t, a)
	wantNoRecovery(t, a, p)
}

func TestInvalidRecoveryIgnored(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	withRecovery(t, a, p, "bad \xff bytes\n")
	mustOpen(t, a, p)
	wantNoDialog(t, a)
	wantNoRecovery(t, a, p)
	if ed := a.Active().Ed; ed.Buf.String() != "old" {
		t.Errorf("buffer %q", ed.Buf.String())
	}
}

func TestReadOnlyFileKeepsRecovery(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	withRecovery(t, a, p, "new\n")
	mustOpen(t, a, p)
	if !a.Active().Ed.ReadOnly {
		t.Skip("file is writable (running as root?)")
	}
	wantNoDialog(t, a) // it could not be edited or saved
	if row, want := statusRow(s), "Unsaved changes from a previous session exist for a.txt, but it is read-only"; !strings.Contains(row, want) {
		t.Errorf("status = %q, want %q", row, want)
	}
	a.FlushRecovery()
	press(a, "Ctrl+W")
	if got := recovered(t, a, p); got != "new\n" {
		t.Errorf("recovery = %q", got)
	}
}

// Save as moves a held read-only tab to a new path: the old file stays, and
// the tab is protected again under its new path.
func TestReadOnlyHoldEndsAfterSaveAs(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "old\n")
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	withRecovery(t, a, p, "new\n")
	mustOpen(t, a, p)
	if !a.Active().Ed.ReadOnly {
		t.Skip("file is writable (running as root?)")
	}
	newPath := filepath.Join(t.TempDir(), "b.txt")
	press(a, "Alt+S")
	replaceField(a, newPath)
	press(a, "Enter")
	wantFile(t, newPath, "old\n")
	if a.Active().Ed.ReadOnly {
		t.Fatal("still read-only after Save as")
	}
	typeText(a, "edited ")
	a.FlushRecovery()
	if got := recovered(t, a, newPath); got != "edited old\n" {
		t.Errorf("recovery for the new path = %q", got)
	}
	if got := recovered(t, a, p); got != "new\n" {
		t.Errorf("held recovery for the old path = %q", got)
	}
}

// Save as onto a path whose recovery file belongs to another open tab (here
// through a dangling symbolic link, which the open-in-another-tab check
// cannot see) leaves that tab's file alone.
func TestSaveAsKeepsOtherTabsRecovery(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	mustOpen(t, a, link)
	typeText(a, "link work")
	a.FlushRecovery()
	if got := recovered(t, a, link); got != "link work\n" {
		t.Fatalf("link tab recovery = %q", got)
	}
	modifiedFile(t, a, "other.txt")
	press(a, "Alt+S")
	replaceField(a, target)
	press(a, "Enter")
	wantFile(t, target, "hello!\n")
	if got := recovered(t, a, link); got != "link work\n" {
		t.Errorf("link tab recovery after Save as = %q", got)
	}
}

func TestQuitAfterUndoLeavesNoRecovery(t *testing.T) {
	a, s := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	recovered(t, a, p)
	press(a, "Ctrl+Z")
	s.InjectKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl)
	if err := runFor(t, a); err != nil {
		t.Fatal(err)
	}
	wantNoRecovery(t, a, p)
}

// A tab whose changes were dropped with Don't save during a quit that
// completes leaves no recovery file, even when a tick wrote one again while
// the quit was asking about the next tab (the quit could still have been
// abandoned then).
func TestQuitDontSaveNotRewritten(t *testing.T) {
	a, s := newTestApp(t, 80, 8)
	p1 := modifiedFile(t, a, "a.txt")
	p2 := modifiedFile(t, a, "b.txt")
	a.FlushRecovery()
	press(a, "Ctrl+Q")
	wantDialog(t, a, "Save changes to a.txt?")
	press(a, "d")
	wantDialog(t, a, "Save changes to b.txt?")
	a.FlushRecovery() // a tick while the second dialog is open
	s.InjectKey(tcell.KeyRune, 's', tcell.ModNone)
	if err := runFor(t, a); err != nil {
		t.Fatal(err)
	}
	wantNoRecovery(t, a, p1)
	wantNoRecovery(t, a, p2)
	wantFile(t, p2, "hello!\n")
}

// Don't save in a quit that is then cancelled leaves the tab open with its
// edits: they are protected again.
func TestAbandonedQuitProtectsDontSaveTab(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p1 := modifiedFile(t, a, "a.txt")
	modifiedFile(t, a, "b.txt")
	press(a, "Ctrl+Q", "d")
	wantDialog(t, a, "Save changes to b.txt?")
	press(a, "Esc")
	if a.quit {
		t.Fatal("quit after Cancel")
	}
	a.FlushRecovery()
	if got, want := recovered(t, a, p1), a.tabs[0].Ed.Text(); got != want {
		t.Errorf("recovery = %q, want %q", got, want)
	}
	a.Shutdown() // and on shutdown too
	recovered(t, a, p1)
}

func TestQuitAbandonedInSaveAsProtectsDontSaveTab(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p1 := modifiedFile(t, a, "a.txt")
	press(a, "Ctrl+N")
	typeText(a, "unnamed")
	press(a, "Ctrl+Q", "d")
	wantDialog(t, a, "Save changes to untitled?")
	press(a, "s")
	wantPrompt(t, a, "Save as")
	press(a, "Esc")
	if a.quit {
		t.Fatal("quit after the Save as prompt was cancelled")
	}
	a.FlushRecovery()
	if got := recovered(t, a, p1); got != "hello!\n" {
		t.Errorf("recovery = %q", got)
	}
}

func TestCloseDontSaveLeavesNoRecovery(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	press(a, "Ctrl+W", "d")
	a.FlushRecovery()
	wantNoRecovery(t, a, p)
}

func TestRecoverKeepsRecoveredLineEndings(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := writeFile(t, "a.txt", "a\n")
	withRecovery(t, a, p, "b\r\nc")
	mustOpen(t, a, p)
	press(a, "r")
	press(a, "Ctrl+S")
	wantFile(t, p, "b\r\nc")
}

func TestRecoveryForMissingFile(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := filepath.Join(t.TempDir(), "gone.txt")
	withRecovery(t, a, p, "work\n")
	mustOpen(t, a, p)
	wantDialog(t, a, recoveryMessage+"gone.txt.")
	press(a, "r")
	if ed := a.Active().Ed; ed.Buf.String() != "work" || !ed.Modified() {
		t.Errorf("buffer %q, modified %v", ed.Buf.String(), ed.Modified())
	}
}

func TestRecoveryOffersInTurn(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p1 := writeFile(t, "one.txt", "1\n")
	p2 := writeFile(t, "two.txt", "2\n")
	withRecovery(t, a, p1, "one recovered\n")
	withRecovery(t, a, p2, "two recovered\n")
	for _, p := range []string{p1, p2} {
		if err := a.Open(p, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	a.Activate(0) // as the command line does after opening every target
	a.Draw()
	wantDialog(t, a, recoveryMessage+"one.txt.")
	if a.Active().Ed.Path != p1 {
		t.Errorf("active tab %q while asking about one.txt", a.Active().Name())
	}
	press(a, "r")
	wantDialog(t, a, recoveryMessage+"two.txt.")
	if a.Active().Ed.Path != p2 {
		t.Errorf("active tab %q while asking about two.txt", a.Active().Name())
	}
	press(a, "Alt+D")
	wantNoDialog(t, a)
	if got := a.tabs[0].Ed.Buf.String(); got != "one recovered" {
		t.Errorf("one.txt = %q", got)
	}
	if got := a.tabs[1].Ed.Buf.String(); got != "2" {
		t.Errorf("two.txt = %q", got)
	}
}

func TestRecoveryDisabledWhenStateDirUnusable(t *testing.T) {
	a, s := newTestApp(t, 200, 8)
	notDir := writeFile(t, "state", "a regular file")
	a.opts.StateDir = notDir
	p := modifiedFile(t, a, "a.txt")
	a.FlushRecovery()
	a.Draw()
	if row := statusRow(s); !strings.Contains(row, "Recovery files disabled: ") {
		t.Fatalf("status = %q", row)
	}
	a.SetStatus("")
	typeText(a, "more")
	a.FlushRecovery()
	a.Draw()
	if row := statusRow(s); strings.Contains(row, "Recovery files disabled") {
		t.Errorf("reported twice: %q", row)
	}
	press(a, "Ctrl+S") // editing and saving carry on
	wantFile(t, p, "hello!more\n")
}

func TestShutdownFlushes(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.Shutdown()
	if got := recovered(t, a, p); got != "hello!\n" {
		t.Errorf("recovery = %q", got)
	}
	wantNoDialog(t, a)
	wantFile(t, p, "hello\n")
}

func TestShutdownEventStopsRun(t *testing.T) {
	a, s := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	if err := s.PostEvent(ShutdownEvent(syscall.SIGTERM)); err != nil {
		t.Fatal(err)
	}
	err := runFor(t, a)
	if !errors.Is(err, ErrShutdown) {
		t.Fatalf("Run = %v, want ErrShutdown", err)
	}
	if got := recovered(t, a, p); got != "hello!\n" {
		t.Errorf("recovery = %q", got)
	}
	wantNoDialog(t, a)
	wantFile(t, p, "hello\n")
}

// When reading the terminal fails, tcell posts an EventError and reads no
// more: the editor stops as for SIGHUP instead of waiting forever.
func TestTerminalErrorStopsRun(t *testing.T) {
	a, s := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	if err := s.PostEvent(tcell.NewEventError(io.EOF)); err != nil {
		t.Fatal(err)
	}
	err := runFor(t, a)
	if !errors.Is(err, ErrShutdown) {
		t.Fatalf("Run = %v, want ErrShutdown", err)
	}
	if !strings.Contains(err.Error(), "EOF") {
		t.Errorf("Run = %v, want the terminal error named", err)
	}
	if got := recovered(t, a, p); got != "hello!\n" {
		t.Errorf("recovery = %q", got)
	}
	wantNoDialog(t, a)
	wantFile(t, p, "hello\n")
}

// runFor runs a until Run returns, failing after five seconds.
func runFor(t *testing.T, a *App) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	return nil
}

func TestPeriodicFlush(t *testing.T) {
	a, s := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	ticks := make(chan func(), 1)
	stopped := make(chan bool, 1)
	a.every = func(d time.Duration, f func()) func() {
		if d != 5*time.Second {
			t.Errorf("interval = %v", d)
		}
		ticks <- f
		return func() { stopped <- true }
	}
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	tick := <-ticks
	tick()
	rp := fileio.RecoveryPath(a.opts.StateDir, absPath(t, p))
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(rp); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no recovery file after a tick")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.PostEvent(ShutdownEvent(syscall.SIGHUP)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	select {
	case <-stopped:
	default:
		t.Error("ticker not stopped when Run returned")
	}
}

func TestPanicInHandlerFlushes(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	value, stack := a.guarded(func() { panic("boom") })
	if value != "boom" {
		t.Errorf("panicked = %v", value)
	}
	if !strings.Contains(string(stack), "TestPanicInHandlerFlushes") {
		t.Errorf("stack does not show the panicking caller:\n%s", stack)
	}
	if got := recovered(t, a, p); got != "hello!\n" {
		t.Errorf("recovery = %q", got)
	}
	if value, stack := a.guarded(func() {}); value != nil || stack != nil {
		t.Errorf("no panic reported %v, %q", value, stack)
	}
}

func TestRunReturnsPanic(t *testing.T) {
	a, s := newTestApp(t, 80, 8)
	p := modifiedFile(t, a, "a.txt")
	a.save = func(string, string) (fileio.Stamp, bool, error) { panic("save exploded") }
	s.InjectKey(tcell.KeyCtrlS, 0, tcell.ModCtrl)
	err := runFor(t, a)
	var pe *PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("Run = %v, want a *PanicError", err)
	}
	if pe.Value != "save exploded" || !strings.Contains(string(pe.Stack), "panic") {
		t.Errorf("panic error = %v\n%s", pe.Value, pe.Stack)
	}
	if got := recovered(t, a, p); got != "hello!\n" {
		t.Errorf("recovery = %q", got)
	}
}
