package fileio

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestRecoveryRoundTrip(t *testing.T) {
	state := filepath.Join(t.TempDir(), "novim")
	abs := "/home/user/notes.txt"
	if _, ok := ReadRecovery(state, abs); ok {
		t.Fatal("ReadRecovery found a file before any was written")
	}
	for _, content := range []string{"one\r\ntwo\r\n", "replaced\n", ""} {
		if err := WriteRecovery(state, abs, content); err != nil {
			t.Fatal(err)
		}
		got, ok := ReadRecovery(state, abs)
		if !ok || got != content {
			t.Errorf("ReadRecovery = %q, %v, want %q, true", got, ok, content)
		}
	}
	noTemps(t, filepath.Join(state, "recovery"))
	RemoveRecovery(state, abs)
	if _, ok := ReadRecovery(state, abs); ok {
		t.Error("ReadRecovery still finds the file after RemoveRecovery")
	}
	RemoveRecovery(state, abs) // removing a missing file is silent
}

func TestRecoveryPathStable(t *testing.T) {
	state := "/state/novim"
	a1 := RecoveryPath(state, "/home/user/a.txt")
	a2 := RecoveryPath(state, "/home/user/a.txt")
	b := RecoveryPath(state, "/home/user/b.txt")
	if a1 != a2 {
		t.Errorf("same path gave %q and %q", a1, a2)
	}
	if a1 == b {
		t.Errorf("different paths share %q", a1)
	}
	if dir := filepath.Dir(a1); dir != "/state/novim/recovery" {
		t.Errorf("directory = %q", dir)
	}
	if name := filepath.Base(a1); !regexp.MustCompile(`^[0-9a-f]{16}\.txt$`).MatchString(name) {
		t.Errorf("file name = %q, want 16 hex chars + .txt", name)
	}
	// the name is the first 16 hex characters of sha256 of the absolute path
	if got, want := filepath.Base(a1), sha16("/home/user/a.txt")+".txt"; got != want {
		t.Errorf("file name = %q, want %q", got, want)
	}
}

// A symbolic link and its target share one recovery file, as saving
// through the link writes the target.
func TestRecoveryPathFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.txt")
	link := filepath.Join(dir, "link.txt")
	write(t, target, []byte("x\n"), 0o644)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if RecoveryPath("/s", link) != RecoveryPath("/s", target) {
		t.Error("link and target have different recovery files")
	}
}

func TestRecoveryPerms(t *testing.T) {
	state := filepath.Join(t.TempDir(), "novim")
	abs := "/home/user/secret.txt"
	if err := WriteRecovery(state, abs, "secret\n"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(state, "recovery"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o700 {
		t.Errorf("directory mode = %o, want 700", perm)
	}
	fi, err = os.Stat(RecoveryPath(state, abs))
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("file mode = %o, want 600", perm)
	}
}

func TestWriteRecoveryUnwritableStateDir(t *testing.T) {
	notDir := filepath.Join(t.TempDir(), "file")
	write(t, notDir, []byte("x"), 0o644)
	if err := WriteRecovery(notDir, "/a.txt", "x"); err == nil {
		t.Error("WriteRecovery under a regular file succeeded")
	}
}

func TestStateDirXDG(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/xdg/state")
	if got := StateDir(); got != "/xdg/state/novim" {
		t.Errorf("StateDir = %q", got)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, x := range []string{"", "relative/state"} { // a relative value is ignored, as the XDG spec says
		t.Setenv("XDG_STATE_HOME", x)
		if got, want := StateDir(), filepath.Join(home, ".local", "state", "novim"); got != want {
			t.Errorf("XDG_STATE_HOME=%q: StateDir = %q, want %q", x, got, want)
		}
	}
}

func sha16(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:16]
}
