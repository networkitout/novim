package fileio

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func write(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func noTemps(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".novim-tmp-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func skipIfRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("permission bits do not bind root")
	}
}

// lockDir makes dir read-only for the test and restores it on cleanup.
func lockDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

func withUmask(t *testing.T, m int) {
	t.Helper()
	old := syscall.Umask(m)
	t.Cleanup(func() { syscall.Umask(old) })
}

func TestLoadLF(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, []byte("a\nb\n"), 0o644)
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Text != "a\nb" || f.CRLF || !f.FinalNewline || f.New || f.ReadOnly || f.NotUTF8 {
		t.Fatalf("got %+v", f)
	}
	if f.Stamp.Size != 4 || f.Stamp.ModTime.IsZero() {
		t.Fatalf("bad stamp %+v", f.Stamp)
	}
}

func TestLoadCRLFNoFinal(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, []byte("a\r\nb"), 0o644)
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Text != "a\nb" || !f.CRLF || f.FinalNewline {
		t.Fatalf("got %+v", f)
	}
}

func TestLoadCRLFWithFinal(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, []byte("a\r\nb\r\n"), 0o644)
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Text != "a\nb" || !f.CRLF || !f.FinalNewline {
		t.Fatalf("got %+v", f)
	}
}

func TestLoadMixedIsLF(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, []byte("a\r\nb\n"), 0o644)
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.CRLF || f.Text != "a\r\nb" || !f.FinalNewline {
		t.Fatalf("got %+v", f)
	}
}

func TestLoadMissing(t *testing.T) {
	f, err := Load(filepath.Join(t.TempDir(), "nope"))
	if err != nil {
		t.Fatal(err)
	}
	if !f.New || !f.FinalNewline || f.Text != "" || f.ReadOnly || !f.Stamp.ModTime.IsZero() {
		t.Fatalf("got %+v", f)
	}
}

func TestLoadEmpty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, nil, 0o644)
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Text != "" || !f.FinalNewline || f.New || f.CRLF || f.LoneLineEnding {
		t.Fatalf("got %+v", f)
	}
}

func TestLoadLoneLineEnding(t *testing.T) {
	for _, c := range []struct {
		content    string
		lone, crlf bool
	}{
		{"\n", true, false},
		{"\r\n", true, true},
		{"", false, false},
		{"\n\n", false, false},
		{"a\n", false, false},
	} {
		p := filepath.Join(t.TempDir(), "f")
		write(t, p, []byte(c.content), 0o644)
		f, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		if f.LoneLineEnding != c.lone || f.CRLF != c.crlf || f.Text != strings.TrimSuffix(strings.TrimSuffix(c.content, "\n"), "\r") {
			t.Errorf("%q: got %+v", c.content, f)
		}
	}
	if f, _ := Load(filepath.Join(t.TempDir(), "missing")); f.LoneLineEnding {
		t.Errorf("missing file: got %+v", f)
	}
}

func TestLoadNotUTF8(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte{0xff, 'a'}, 0o644)
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !f.NotUTF8 || !f.ReadOnly || f.Text != "�a" {
		t.Fatalf("got %+v", f)
	}
	q := filepath.Join(dir, "g")
	write(t, q, []byte("a\x00b"), 0o644)
	f, err = Load(q)
	if err != nil {
		t.Fatal(err)
	}
	if !f.NotUTF8 || !f.ReadOnly {
		t.Fatalf("NUL: got %+v", f)
	}
}

func TestLoadReadOnly(t *testing.T) {
	skipIfRoot(t)
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, []byte("x\n"), 0o444)
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !f.ReadOnly || f.NotUTF8 {
		t.Fatalf("got %+v", f)
	}
}

func TestLoadDirectory(t *testing.T) {
	_, err := Load(t.TempDir())
	if !errors.Is(err, ErrNotRegular) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadFIFO(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip("mkfifo unavailable:", err)
	}
	done := make(chan error, 1)
	go func() { _, err := Load(p); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, ErrNotRegular) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Load blocked on a FIFO")
	}
}

func TestLoadTooLarge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxSize + 1); err != nil { // sparse
		t.Skip("cannot create sparse file:", err)
	}
	f.Close()
	if _, err := Load(p); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveKeepsMode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("old\n"), 0o600)
	_, inPlace, err := Save(p, "new\n")
	if err != nil || inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if got := read(t, p); got != "new\n" {
		t.Fatalf("content %q", got)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
	noTemps(t, dir)
}

func TestSaveKeepsModeDespiteUmask(t *testing.T) {
	withUmask(t, 0o077)
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("old\n"), 0o664)
	if _, _, err := Save(p, "new\n"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o664 {
		t.Fatalf("mode %v, umask stripped bits", fi.Mode().Perm())
	}
	noTemps(t, dir)
}

func TestSaveKeepsExecutable(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("old\n"), 0o755)
	if _, _, err := Save(p, "new\n"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestSaveNew(t *testing.T) {
	withUmask(t, 0o022)
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	st, inPlace, err := Save(p, "hi\n")
	if err != nil || inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if read(t, p) != "hi\n" {
		t.Fatal("content")
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", fi.Mode())
	}
	if st.Size != 3 || st.ModTime.IsZero() {
		t.Fatalf("stamp %+v", st)
	}
	noTemps(t, dir)
}

func TestSaveNewHonoursUmask(t *testing.T) {
	withUmask(t, 0o077)
	p := filepath.Join(t.TempDir(), "f")
	if _, _, err := Save(p, "hi\n"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestSaveNewInMissingDir(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Save(filepath.Join(dir, "no", "f"), "x"); err == nil {
		t.Fatal("expected error")
	}
	noTemps(t, dir)
}

func TestSaveDirectoryTarget(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Save(dir, "x"); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	write(t, target, []byte("old\n"), 0o644)
	if err := os.Symlink("target", link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Save(link, "new\n"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(link)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link was replaced: %v %v", fi, err)
	}
	if read(t, target) != "new\n" {
		t.Fatal("target not updated")
	}
	noTemps(t, dir)
}

func TestSaveThroughDanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	// relative target, resolved against the link's directory
	if err := os.Symlink("sub/target", link); err != nil {
		t.Fatal(err)
	}
	st, _, err := Save(link, "new\n")
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(link)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link was replaced: %v %v", fi, err)
	}
	if read(t, filepath.Join(sub, "target")) != "new\n" {
		t.Fatal("target not created")
	}
	if Changed(link, st) {
		t.Fatal("Changed after Save through link")
	}
	noTemps(t, dir)
	noTemps(t, sub)
}

func TestSaveHardLinkWritesInPlace(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	write(t, a, []byte("old\n"), 0o644)
	if err := os.Link(a, b); err != nil {
		t.Skip("hard links unavailable:", err)
	}
	_, inPlace, err := Save(a, "new\n")
	if err != nil || !inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if read(t, b) != "new\n" {
		t.Fatal("other hard link did not see new content")
	}
	noTemps(t, dir)
}

func owner(t *testing.T, path string) (uid, gid int, ino uint64) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	sys := fi.Sys().(*syscall.Stat_t)
	return int(sys.Uid), int(sys.Gid), uint64(sys.Ino)
}

// inOtherGroup puts the existing file p in a group the user belongs to that
// is neither their primary group nor the group of p's directory (a new file
// there gets one of those), and returns it. It skips the test when the user
// has no such group.
func inOtherGroup(t *testing.T, p string) int {
	t.Helper()
	groups, err := os.Getgroups()
	if err != nil {
		t.Skip("cannot list groups:", err)
	}
	_, dirGid, _ := owner(t, filepath.Dir(p))
	for _, g := range groups {
		if g == os.Getgid() || g == dirGid {
			continue
		}
		if err := os.Chown(p, -1, g); err == nil {
			return g
		}
	}
	t.Skip("the user belongs to no group other than their primary group and the directory's; cannot test group ownership")
	return 0
}

// withChown replaces the chown Save uses for the test.
func withChown(t *testing.T, f func(path string, uid, gid int) error) {
	t.Helper()
	old := chownFile
	chownFile = f
	t.Cleanup(func() { chownFile = old })
}

func TestSaveKeepsGroup(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("old\n"), 0o640)
	g := inOtherGroup(t, p)
	uid, _, ino := owner(t, p)
	_, inPlace, err := Save(p, "new\n")
	if err != nil || inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	gotUID, gotGid, gotIno := owner(t, p)
	if gotUID != uid || gotGid != g || gotIno == ino {
		t.Errorf("uid %d gid %d ino changed %v; want uid %d gid %d, replaced by rename", gotUID, gotGid, gotIno != ino, uid, g)
	}
	noTemps(t, dir)
}

// A file owned by someone else, in a group the user belongs to: chown to
// the owner fails, chown to the group alone succeeds.
func TestSaveKeepsGroupWhenOwnerCannotBeSet(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("old\n"), 0o640)
	g := inOtherGroup(t, p)
	withChown(t, func(path string, uid, gid int) error {
		if uid != -1 {
			return &fs.PathError{Op: "chown", Path: path, Err: syscall.EPERM}
		}
		return os.Chown(path, uid, gid)
	})
	_, inPlace, err := Save(p, "new\n")
	if err != nil || inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if _, gid, _ := owner(t, p); gid != g || read(t, p) != "new\n" {
		t.Errorf("gid %d content %q, want gid %d", gid, read(t, p), g)
	}
	noTemps(t, dir)
}

// When the temp file cannot be given the original's group, the file is
// rewritten in place, which keeps its owner and group.
func TestSaveInPlaceWhenGroupCannotBeKept(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("a longer original\n"), 0o640)
	g := inOtherGroup(t, p)
	_, _, ino := owner(t, p)
	withChown(t, func(path string, uid, gid int) error {
		return &fs.PathError{Op: "chown", Path: path, Err: syscall.EPERM}
	})
	st, inPlace, err := Save(p, "new\n")
	if err != nil || !inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if _, gid, gotIno := owner(t, p); gid != g || gotIno != ino || read(t, p) != "new\n" {
		t.Errorf("gid %d, same inode %v, content %q; want gid %d", gid, gotIno == ino, read(t, p), g)
	}
	if Changed(p, st) {
		t.Error("Changed right after in-place Save")
	}
	noTemps(t, dir)

	injected := errors.New("injected sync failure")
	oldSync := syncFile
	syncFile = func(*os.File) error { return injected }
	t.Cleanup(func() { syncFile = oldSync })
	if _, _, err := Save(p, "again\n"); !errors.Is(err, ErrDamaged) || !errors.Is(err, injected) {
		t.Errorf("failed in-place write: err = %v, want ErrDamaged", err)
	}
	noTemps(t, dir)
}

func TestSaveFailureLeavesOriginal(t *testing.T) {
	skipIfRoot(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("orig\n"), 0o444)
	lockDir(t, dir)
	_, inPlace, err := Save(p, "new\n")
	if err == nil || inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected the original permission error, got %v", err)
	}
	if errors.Is(err, ErrDamaged) {
		t.Fatal("open failure must not report ErrDamaged")
	}
	if read(t, p) != "orig\n" {
		t.Fatal("original modified")
	}
	noTemps(t, dir)
}

func TestSaveInPlaceFallback(t *testing.T) {
	skipIfRoot(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("a much longer original\n"), 0o644)
	lockDir(t, dir)
	st, inPlace, err := Save(p, "new\n")
	if err != nil || !inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if read(t, p) != "new\n" {
		t.Fatalf("content %q", read(t, p))
	}
	if Changed(p, st) {
		t.Fatal("Changed right after in-place Save")
	}
	noTemps(t, dir)
}

func TestSaveRenameFailureFallsBackInPlace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("old content\n"), 0o644)
	old := renameFile
	renameFile = func(string, string) error { return errors.New("injected rename failure") }
	t.Cleanup(func() { renameFile = old })
	_, inPlace, err := Save(p, "new\n")
	if err != nil || !inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if read(t, p) != "new\n" {
		t.Fatalf("content %q", read(t, p))
	}
	noTemps(t, dir)
}

func TestSaveRenameFailureAndInPlaceFailureReturnsOriginalError(t *testing.T) {
	skipIfRoot(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("orig\n"), 0o444) // in-place open for writing will fail
	injected := errors.New("injected rename failure")
	old := renameFile
	renameFile = func(string, string) error { return injected }
	t.Cleanup(func() { renameFile = old })
	_, inPlace, err := Save(p, "new\n")
	if !errors.Is(err, injected) || inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if errors.Is(err, ErrDamaged) {
		t.Fatal("open failure must not report ErrDamaged")
	}
	if read(t, p) != "orig\n" {
		t.Fatal("original modified")
	}
	noTemps(t, dir)
}

func TestSaveSyncFailureDoesNotFallBack(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("orig\n"), 0o644)
	injected := errors.New("injected sync failure")
	old := syncFile
	syncFile = func(*os.File) error { return injected }
	t.Cleanup(func() { syncFile = old })
	_, inPlace, err := Save(p, "new\n")
	if !errors.Is(err, injected) || inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if read(t, p) != "orig\n" {
		t.Fatal("original was touched after a failed temp write")
	}
	noTemps(t, dir)
}

func TestSaveStampMatchesChanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	st, _, err := Save(p, "abc\n")
	if err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(p)
	if st.Size != fi.Size() || !st.ModTime.Equal(fi.ModTime()) {
		t.Fatalf("stamp %+v vs stat %v %v", st, fi.ModTime(), fi.Size())
	}
	if Changed(p, st) {
		t.Fatal("Changed immediately after Save")
	}
}

func TestChanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	st, _, err := Save(p, "one\n")
	if err != nil {
		t.Fatal(err)
	}
	if Changed(p, st) {
		t.Fatal("false expected right after Save")
	}
	write(t, p, []byte("a different length\n"), 0o644)
	if !Changed(p, st) {
		t.Fatal("true expected after size change")
	}
	// same size, different mtime
	st2, _, _ := Save(p, "same\n")
	if err := os.Chtimes(p, time.Now().Add(time.Hour), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !Changed(p, st2) {
		t.Fatal("true expected after mtime change")
	}
	os.Remove(p)
	if !Changed(p, st) {
		t.Fatal("true expected after removal")
	}
}

func TestChangedZeroStamp(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if Changed(p, Stamp{}) {
		t.Fatal("zero stamp, missing file: expected false")
	}
	write(t, p, []byte("x"), 0o644)
	if !Changed(p, Stamp{}) {
		t.Fatal("zero stamp, file now exists: expected true")
	}
}

func hardLinked(t *testing.T, old string) (dir, a, b string) {
	t.Helper()
	dir = t.TempDir()
	a = filepath.Join(dir, "a")
	b = filepath.Join(dir, "b")
	write(t, a, []byte(old), 0o644)
	if err := os.Link(a, b); err != nil {
		t.Skip("hard links unavailable:", err)
	}
	return
}

func TestSaveInPlaceShorterContent(t *testing.T) {
	_, a, b := hardLinked(t, "long old content\n")
	if _, inPlace, err := Save(a, "x\n"); err != nil || !inPlace {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	if read(t, a) != "x\n" || read(t, b) != "x\n" {
		t.Fatalf("content %q", read(t, a))
	}
}

func TestSaveInPlaceLongerContent(t *testing.T) {
	_, a, _ := hardLinked(t, "ab\n")
	want := "a much longer replacement\nwith two lines\n"
	if _, _, err := Save(a, want); err != nil {
		t.Fatal(err)
	}
	if read(t, a) != want {
		t.Fatalf("content %q", read(t, a))
	}
}

func TestSaveHardLinkSyncFailureIsDamaged(t *testing.T) {
	_, a, _ := hardLinked(t, "old\n")
	injected := errors.New("injected sync failure")
	old := syncFile
	syncFile = func(*os.File) error { return injected }
	t.Cleanup(func() { syncFile = old })
	_, _, err := Save(a, "new\n")
	if !errors.Is(err, ErrDamaged) || !errors.Is(err, injected) {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveFallbackThenInPlaceFailureIsDamaged(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, []byte("old content\n"), 0o644)
	renameErr := errors.New("injected rename failure")
	syncErr := errors.New("injected second sync failure")
	oldR, oldS := renameFile, syncFile
	calls := 0
	renameFile = func(string, string) error { return renameErr }
	syncFile = func(f *os.File) error {
		calls++
		if calls == 2 {
			return syncErr
		}
		return f.Sync()
	}
	t.Cleanup(func() { renameFile, syncFile = oldR, oldS })
	_, inPlace, err := Save(p, "new\n")
	if inPlace || !errors.Is(err, ErrDamaged) || !errors.Is(err, renameErr) || !errors.Is(err, syncErr) {
		t.Fatalf("err=%v inPlace=%v", err, inPlace)
	}
	noTemps(t, dir)
}

func TestFromBytesMatchesLoad(t *testing.T) {
	for _, content := range []string{
		"",
		"\n",
		"\r\n",
		"one\ntwo\n",
		"one\ntwo",
		"a\r\nb\r\n",
		"a\r\nb",
		"a\r\nb\n",
		"bad \xff byte\n",
		"nul\x00\n",
	} {
		p := filepath.Join(t.TempDir(), "f")
		write(t, p, []byte(content), 0o644)
		want, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		got := FromBytes([]byte(content))
		if got.Text != want.Text || got.CRLF != want.CRLF || got.FinalNewline != want.FinalNewline ||
			got.LoneLineEnding != want.LoneLineEnding || got.NotUTF8 != want.NotUTF8 || got.ReadOnly != want.ReadOnly {
			t.Errorf("%q: FromBytes = %+v, Load = %+v", content, got, want)
		}
	}
}
