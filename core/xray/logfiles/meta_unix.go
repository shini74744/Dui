//go:build unix

package logfiles

import (
	"os"
	"syscall"
)

// Keep existing log collectors' access to the new active file. If the writer
// cannot reproduce the old owner/group, leave the current log in place.
func preserveMode(f *os.File, old os.FileInfo) error {
	current, err := f.Stat()
	if err != nil {
		return err
	}
	from := old.Sys().(*syscall.Stat_t)
	to := current.Sys().(*syscall.Stat_t)
	if from.Uid != to.Uid || from.Gid != to.Gid {
		if err := f.Chown(int(from.Uid), int(from.Gid)); err != nil {
			return err
		}
	}
	return f.Chmod(old.Mode().Perm())
}
