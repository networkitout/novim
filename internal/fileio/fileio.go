// Package fileio is the editor's file-safety layer: loading with line-ending
// and encoding detection, atomic saving, and change detection.
package fileio

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// MaxSize is the largest file Load will read.
const MaxSize = 200 << 20

var (
	ErrTooLarge   = errors.New("file too large (over 200 MB)")
	ErrNotRegular = errors.New("not a regular file")
	// ErrDamaged marks a failed in-place write after the file was opened:
	// what is on disk may be partly written.
	ErrDamaged = errors.New("file on disk may be incomplete")
)

// Stamp identifies a version of a file on disk.
type Stamp struct {
	ModTime time.Time
	Size    int64
}

// File is the result of Load and FromBytes.
type File struct {
	Text         string // "\n" line endings, final newline removed
	CRLF         bool
	FinalNewline bool
	// LoneLineEnding marks content that is exactly one line ending ("\n"
	// or "\r\n"): Text is "" as for an empty file, but it is not empty.
	LoneLineEnding bool
	ReadOnly       bool // no write permission, or NotUTF8
	NotUTF8        bool
	New            bool // path does not exist yet
	Stamp          Stamp
}

// Seams for tests to inject failures.
var (
	renameFile = os.Rename
	syncFile   = func(f *os.File) error { return f.Sync() }
	chownFile  = os.Chown
)

// Load reads path. A missing path yields a New, empty file. Directories,
// FIFOs, devices and other non-regular files are rejected without opening.
func Load(path string) (File, error) {
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return File{New: true, FinalNewline: true}, nil
		}
		return File{}, err
	}
	if !fi.Mode().IsRegular() {
		return File{}, ErrNotRegular
	}
	if fi.Size() > MaxSize {
		return File{}, ErrTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	if int64(len(data)) > MaxSize {
		return File{}, ErrTooLarge
	}

	f := FromBytes(data)
	f.Stamp = Stamp{ModTime: fi.ModTime(), Size: fi.Size()}
	if w, werr := os.OpenFile(path, os.O_WRONLY, 0); werr != nil {
		f.ReadOnly = true
	} else {
		w.Close()
	}
	return f, nil
}

// FromBytes classifies the content of a file as Load does: the line endings
// (CRLF only when every line ends in CR LF), the final newline, and whether
// it is UTF-8. Text that is not UTF-8, or holds a NUL byte, has its invalid
// bytes replaced and is NotUTF8 and ReadOnly.
func FromBytes(data []byte) File {
	f := File{FinalNewline: true} // empty content counts as ending in a newline
	if len(data) > 0 {
		f.FinalNewline = data[len(data)-1] == '\n'
		crlf := bytes.Count(data, []byte("\r\n"))
		f.CRLF = crlf > 0 && crlf == bytes.Count(data, []byte("\n"))
		if f.FinalNewline {
			data = data[:len(data)-1]
			if f.CRLF {
				data = data[:len(data)-1] // the \r of the final \r\n
			}
		}
		if f.CRLF {
			data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		}
		f.LoneLineEnding = len(data) == 0
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		f.NotUTF8 = true
		f.ReadOnly = true
		f.Text = strings.ToValidUTF8(string(data), "�")
	} else {
		f.Text = string(data)
	}
	return f
}

// Save writes content (which already carries its final line endings) to
// path. It writes a temp file in the same directory and renames it over the
// target, preserving mode, owner and group. inPlace reports that the target
// was instead rewritten in place: a hard-linked file, a directory that is
// not writable, or a file whose owner or group a new file cannot be given.
func Save(path, content string) (st Stamp, inPlace bool, err error) {
	target, err := resolve(path)
	if err != nil {
		return Stamp{}, false, err
	}
	fi, err := os.Stat(target)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Stamp{}, false, err
	}
	if exists && !fi.Mode().IsRegular() {
		return Stamp{}, false, ErrNotRegular
	}

	if exists {
		if sys, ok := fi.Sys().(*syscall.Stat_t); ok && uint64(sys.Nlink) > 1 {
			return saveInPlace(target, content)
		}
	}

	perm := os.FileMode(0o644)
	if exists {
		perm = fi.Mode().Perm()
	}
	tmp, f, err := createTemp(target, perm)
	if err != nil {
		return fallback(target, content, exists, err)
	}
	cleanup := func() { f.Close(); os.Remove(tmp) }
	if exists && !takeOwner(tmp, fi) {
		cleanup()
		return saveInPlace(target, content)
	}

	if _, err := f.WriteString(content); err != nil {
		cleanup()
		return Stamp{}, false, err
	}
	if err := syncFile(f); err != nil {
		cleanup()
		return Stamp{}, false, err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return Stamp{}, false, err
	}
	if exists {
		// Exact mode, immune to the umask; also restores setuid/setgid,
		// which chown and writing may clear.
		if err := os.Chmod(tmp, fi.Mode()&(os.ModePerm|os.ModeSetuid|os.ModeSetgid|os.ModeSticky)); err != nil {
			os.Remove(tmp)
			return Stamp{}, false, err
		}
	}
	if err := renameFile(tmp, target); err != nil {
		os.Remove(tmp)
		return fallback(target, content, exists, err)
	}
	syncDir(filepath.Dir(target))
	return stampOf(target), false, nil
}

// syncDir fsyncs a directory so a rename is durable; errors are ignored.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}

// takeOwner gives the file tmp the owner and group of fi, or just its group
// when the owner cannot be set (the file belongs to another user), and
// reports whether tmp now has both.
func takeOwner(tmp string, fi fs.FileInfo) bool {
	sys, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	uid, gid := int(sys.Uid), int(sys.Gid)
	if chownFile(tmp, uid, gid) != nil {
		_ = chownFile(tmp, -1, gid)
	}
	got, err := os.Stat(tmp)
	if err != nil {
		return false
	}
	s, ok := got.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == uid && int(s.Gid) == gid
}

// saveInPlace rewrites target in place. A failure after the file was
// opened wraps ErrDamaged.
func saveInPlace(target, content string) (Stamp, bool, error) {
	if opened, err := writeInPlace(target, content); err != nil {
		if opened {
			err = errors.Join(ErrDamaged, err)
		}
		return Stamp{}, false, err
	}
	return stampOf(target), true, nil
}

// fallback rewrites an existing target in place after the atomic route
// failed with origErr. If that fails too, the original error is returned.
func fallback(target, content string, exists bool, origErr error) (Stamp, bool, error) {
	if !exists {
		return Stamp{}, false, origErr
	}
	if opened, err := writeInPlace(target, content); err != nil {
		if opened {
			return Stamp{}, false, errors.Join(origErr, ErrDamaged, err)
		}
		return Stamp{}, false, origErr
	}
	return stampOf(target), true, nil
}

// writeInPlace overwrites target without truncating up front. opened reports
// whether the file was opened; when false and err != nil nothing was touched.
func writeInPlace(target, content string) (opened bool, err error) {
	f, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return false, err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return true, err
	}
	if err := f.Truncate(int64(len(content))); err != nil {
		f.Close()
		return true, err
	}
	if err := syncFile(f); err != nil {
		f.Close()
		return true, err
	}
	return true, f.Close()
}

// createTemp exclusively creates ".<name>.novim-tmp-<random>" beside target.
func createTemp(target string, perm os.FileMode) (string, *os.File, error) {
	dir, base := filepath.Split(target)
	var lastErr error
	for i := 0; i < 10; i++ {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", nil, err
		}
		name := fmt.Sprintf("%s.%s.novim-tmp-%s", dir, base, hex.EncodeToString(b[:]))
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			return name, f, nil
		}
		lastErr = err
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	return "", nil, lastErr
}

// resolve follows symlinks (including dangling ones) to the path that should
// actually be written, leaving the links themselves intact.
func resolve(path string) (string, error) {
	cur := path
	for i := 0; i < 40; i++ {
		fi, err := os.Lstat(cur)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			return cur, nil // missing or not a link: write here
		}
		dest, err := os.Readlink(cur)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(filepath.Dir(cur), dest)
		}
		cur = dest
	}
	return "", &fs.PathError{Op: "resolve", Path: path, Err: syscall.ELOOP}
}

func stampOf(path string) Stamp {
	fi, err := os.Stat(path)
	if err != nil {
		return Stamp{}
	}
	return Stamp{ModTime: fi.ModTime(), Size: fi.Size()}
}

// Changed reports whether the file at path differs from st. With a zero
// Stamp it reports whether the file now exists; otherwise it is true when the
// file is missing or its mtime or size differ.
func Changed(path string, st Stamp) bool {
	fi, err := os.Stat(path)
	if st == (Stamp{}) {
		return err == nil
	}
	if err != nil {
		return true
	}
	return !fi.ModTime().Equal(st.ModTime) || fi.Size() != st.Size
}
