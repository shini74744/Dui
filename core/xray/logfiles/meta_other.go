//go:build !unix

package logfiles

import "os"

func preserveMode(f *os.File, old os.FileInfo) error { return f.Chmod(old.Mode().Perm()) }
