// Package logfiles implements size-limited log files shared by the DUI core and panel.
package logfiles

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const MaxSize int64 = 64 << 20
const Keep = 3
const stamp = "20060102T150405.000000000Z"

func Archives(path string) ([]string, error) {
	dir, base := filepath.Dir(path), filepath.Base(path)+".dui-"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasPrefix(e.Name(), base) {
			continue
		}
		if _, err := time.Parse(stamp, strings.TrimPrefix(e.Name(), base)); err != nil {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	sort.Strings(files)
	return files, nil
}

var writers = struct {
	sync.Mutex
	paths map[string]*sink
}{paths: make(map[string]*sink)}

type sink struct {
	sync.Mutex
	path        string
	f           *os.File
	size, limit int64
	rotate      bool
	refs        int
	retry       time.Time
}
type handle struct {
	s    *sink
	once sync.Once
}

// Open shares the writer when access and error messages use the same file.
func Open(path string) (io.WriteCloser, error) { return open(path, MaxSize) }
func open(path string, limit int64) (io.WriteCloser, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	writers.Lock()
	defer writers.Unlock()
	s := writers.paths[path]
	if s == nil {
		f, err := openAppend(path, true)
		if err != nil {
			return nil, err
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, err
		}
		link, err := os.Lstat(path)
		if err != nil {
			f.Close()
			return nil, err
		}
		s = &sink{path: path, f: f, size: info.Size(), limit: limit, rotate: info.Mode().IsRegular() && link.Mode().IsRegular()}
		writers.paths[path] = s
	}
	s.refs++
	return &handle{s: s}, nil
}
func (h *handle) Close() (err error) {
	h.once.Do(func() {
		writers.Lock()
		defer writers.Unlock()
		s := h.s
		s.refs--
		if s.refs == 0 {
			s.Lock()
			defer s.Unlock()
			delete(writers.paths, s.path)
			err = s.f.Close()
		}
	})
	return err
}
func (h *handle) Write(p []byte) (int, error) {
	s := h.s
	s.Lock()
	defer s.Unlock()
	if s.rotate && s.size > 0 && s.size+int64(len(p)) > s.limit && !time.Now().Before(s.retry) {
		if err := s.roll(); err != nil {
			// Continue on the original file if the archive directory is full or read-only.
			s.retry = time.Now().Add(time.Minute)
			fmt.Fprintln(os.Stderr, "[Warning] DUI: log rotation deferred:", err)
		}
	}
	n, err := s.f.Write(p)
	s.size += int64(n)
	return n, err
}

func (s *sink) roll() error {
	old, err := s.f.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(s.path)
	if err != nil {
		return err
	}
	if !os.SameFile(old, current) || !current.Mode().IsRegular() {
		return errors.New("active log path changed")
	}
	if old.Size() < s.size {
		s.size = old.Size()
		if s.size < s.limit {
			return nil
		}
	}
	if err = s.f.Sync(); err != nil {
		return err
	}
	next, err := os.CreateTemp(filepath.Dir(s.path), ".dui-next-log-*")
	if err != nil {
		return err
	}
	nextPath := next.Name()
	defer os.Remove(nextPath)
	if err = preserveMode(next, old); err != nil {
		next.Close()
		return err
	}
	// Reopen with O_APPEND so external in-place truncation remains safe.
	if err = next.Close(); err != nil {
		return err
	}
	next, err = openAppend(nextPath, false)
	if err != nil {
		return err
	}
	archive := s.path + ".dui-" + time.Now().UTC().Format(stamp)
	if err = installNext(s.path, nextPath, archive, os.Link); err != nil {
		next.Close()
		return err
	}
	previous := s.f
	s.f = next
	s.size = 0
	_ = previous.Close()
	if err = syncDirectory(filepath.Dir(s.path)); err != nil {
		return err
	}
	files, err := Archives(s.path)
	if err != nil {
		return err
	}
	for len(files) > Keep {
		if err := os.Remove(files[0]); err != nil && !os.IsNotExist(err) {
			return err
		}
		files = files[1:]
	}
	return nil
}

// Publish an archive before replacing the active name. Some filesystems have no
// hard links; reserve a unique archive name and move the original inode instead.
func installNext(active, next, archive string, link func(string, string) error) error {
	linked := true
	if err := link(active, archive); err != nil {
		if os.IsExist(err) {
			return err
		}
		linked = false
		reserved, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if err = reserved.Close(); err == nil {
			err = os.Rename(active, archive)
		}
		if err != nil {
			_ = os.Remove(archive)
			return err
		}
	}
	err := syncDirectory(filepath.Dir(active))
	if err == nil {
		err = os.Rename(next, active)
	}
	if err == nil {
		return nil
	}
	if linked {
		return errors.Join(err, os.Remove(archive))
	}
	if _, statErr := os.Lstat(active); os.IsNotExist(statErr) {
		return errors.Join(err, os.Rename(archive, active))
	}
	return err // Another writer created the active path; both files still contain their data.
}

func syncDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
