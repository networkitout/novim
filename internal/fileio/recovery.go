package fileio

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// Recovery files hold the unsaved text of open files so that it survives a
// crash, a lost terminal or a kill. Each lives in <stateDir>/recovery, named
// after a hash of the file's absolute path, and holds exactly what saving
// would have written.

// StateDir is $XDG_STATE_HOME/novim, else ~/.local/state/novim. A relative
// XDG_STATE_HOME is ignored, as the XDG base directory spec requires.
func StateDir() string {
	if x := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "novim")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "state", "novim")
}

// RecoveryPath is <stateDir>/recovery/<first 16 hex chars of sha256>.txt for
// absPath. Symbolic links are followed as Save follows them, so a link and
// its target share one recovery file.
func RecoveryPath(stateDir, absPath string) string {
	key := filepath.Clean(absPath)
	if target, err := resolve(key); err == nil {
		key = filepath.Clean(target)
	}
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(stateDir, "recovery", hex.EncodeToString(sum[:])[:16]+".txt")
}

// WriteRecovery atomically replaces the recovery file for absPath with
// content. The recovery directory is created with mode 0700 and the file
// has mode 0600: it may hold anything the user typed.
func WriteRecovery(stateDir, absPath, content string) error {
	path := RecoveryPath(stateDir, absPath)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	tmp, f, err := createTemp(path, 0o600)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Chmod(0o600); err != nil { // immune to the umask
		return fail(err)
	}
	if _, err := f.WriteString(content); err != nil {
		return fail(err)
	}
	if err := syncFile(f); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := renameFile(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	syncDir(dir)
	return nil
}

// ReadRecovery returns the content of the recovery file for absPath; ok is
// false when there is none or it cannot be read.
func ReadRecovery(stateDir, absPath string) (content string, ok bool) {
	data, err := os.ReadFile(RecoveryPath(stateDir, absPath))
	if err != nil {
		return "", false
	}
	return string(data), true
}

// RemoveRecovery deletes the recovery file for absPath, if there is one.
func RemoveRecovery(stateDir, absPath string) {
	_ = os.Remove(RecoveryPath(stateDir, absPath))
}
