//go:build !windows

package fileio

import (
	"io/fs"
	"os"
	"syscall"
)

// hardLinked reports whether the file has more than one name, so that
// replacing it by rename would detach the other names from the new content.
func hardLinked(_ string, fi fs.FileInfo) bool {
	sys, ok := fi.Sys().(*syscall.Stat_t)
	return ok && uint64(sys.Nlink) > 1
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
