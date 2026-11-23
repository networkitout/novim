//go:build windows

package fileio

import (
	"io/fs"
	"os"
	"syscall"
)

// hardLinked reports whether the file has more than one name, so that
// replacing it by rename would detach the other names from the new content.
// The link count is not in fs.FileInfo on Windows, so the file is opened to
// ask for it; a file that cannot be opened counts as not linked.
func hardLinked(path string, _ fs.FileInfo) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var d syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &d); err != nil {
		return false
	}
	return d.NumberOfLinks > 1
}

// takeOwner has nothing to do on Windows, which has no owner and group ids
// to copy: the new file takes its permissions from the directory.
func takeOwner(string, fs.FileInfo) bool { return true }
