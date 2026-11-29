//go:build !windows

package logfiles

import "os"

func openAppend(path string, create bool) (*os.File, error) {
	flag := os.O_WRONLY | os.O_APPEND
	if create {
		flag |= os.O_CREATE
	}
	return os.OpenFile(path, flag, 0600)
}
