// Package accesslog reads consistent snapshots of the active log and its archives.
package accesslog

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"x-ui/core/xray/logfiles"
)

const blockSize = 32 << 10
const maxLine = 2 << 20

type segment struct {
	*os.File
	info os.FileInfo
}
type snapshot []segment // newest first
func (s snapshot) close() {
	for _, f := range s {
		f.Close()
	}
}
func openFiles(path string, legacy []string) (snapshot, error) {
	var files snapshot
	add := func(name string) error {
		info, err := os.Stat(name)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(name)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			return err
		}
		if !st.Mode().IsRegular() {
			f.Close()
			return nil
		}
		for _, prev := range files {
			if os.SameFile(st, prev.info) {
				f.Close()
				return nil
			}
		}
		files = append(files, segment{f, st})
		return nil
	}
	if err := add(path); err != nil {
		return nil, err
	}
	paths, err := logfiles.Archives(path)
	if err != nil && !os.IsNotExist(err) {
		files.close()
		return nil, err
	}
	slices.Reverse(paths)
	for _, name := range append(paths, legacy...) {
		if err := add(name); err != nil {
			files.close()
			return nil, err
		}
	}
	return files, nil
}

// forward visits complete lines, limiting memory even for a malformed long record.
func forward(s segment, start int64, includeFinal bool, visit func(string)) (int64, error) {
	r := bufio.NewReaderSize(io.NewSectionReader(s.File, start, s.info.Size()-start), blockSize)
	pos := start
	var partial []byte
	skip := false
	var consumed int64
	for {
		part, err := r.ReadSlice('\n')
		consumed += int64(len(part))
		if len(partial)+len(part) > maxLine {
			skip = true
		}
		if err == bufio.ErrBufferFull {
			if !skip {
				partial = append(partial, part...)
			}
			continue
		}
		if err == io.EOF {
			if includeFinal && consumed > 0 {
				if !skip {
					visit(string(bytes.TrimSuffix(append(partial, part...), []byte{'\r'})))
				}
				pos += consumed
			}
			return pos, nil
		}
		if err != nil {
			return pos, err
		}
		if !skip {
			if len(partial) > 0 {
				part = append(partial, part...)
			}
			visit(string(bytes.TrimRight(part, "\r\n")))
		}
		pos += consumed
		consumed = 0
		partial = partial[:0]
		skip = false
	}
}

// aligned locates the next full record, including one beginning exactly at start.
func aligned(f segment, start int64) (int64, error) {
	if start <= 0 {
		return 0, nil
	}
	pos := start - 1
	r := bufio.NewReaderSize(io.NewSectionReader(f.File, pos, f.info.Size()-pos), blockSize)
	for {
		chunk, err := r.ReadSlice('\n')
		pos += int64(len(chunk))
		if err == bufio.ErrBufferFull {
			continue
		}
		if err == io.EOF {
			err = nil
		}
		return pos, err
	}
}

func History(path string, legacy []string, budget int64, visit func(string)) (int64, bool, error) {
	files, err := openFiles(path, legacy)
	if err != nil {
		return 0, false, err
	}
	defer files.close()
	var total int64
	for _, f := range files {
		total += f.info.Size()
	}
	remaining := min(total, budget)
	skip := total - remaining
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		if skip >= f.info.Size() {
			skip -= f.info.Size()
			continue
		}
		start := skip
		skip = 0
		start, err = aligned(f, start)
		if err != nil {
			return 0, false, err
		}
		if _, err := forward(f, start, true, visit); err != nil {
			return 0, false, err
		}
	}
	return remaining, total > budget, nil
}

// Tail reads backwards and stops as soon as enough matching records are found.
func Tail(path string, count int, match func(string) (string, bool), legacy ...string) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	files, err := openFiles(path, legacy)
	if err != nil {
		return nil, err
	}
	defer files.close()
	var out []string
	accept := func(line []byte) bool {
		if len(line) == 0 {
			return false
		}
		if s, ok := match(string(bytes.TrimSuffix(line, []byte{'\r'}))); ok {
			out = append(out, s)
		}
		return len(out) >= count
	}
	buf := make([]byte, blockSize)
	for _, f := range files {
		pos := f.info.Size()
		var right []byte
		skip := false
		for pos > 0 {
			n := int(min(pos, int64(len(buf))))
			pos -= int64(n)
			if _, err := f.ReadAt(buf[:n], pos); err != nil {
				return nil, err
			}
			chunk := buf[:n]
			for {
				k := bytes.LastIndexByte(chunk, '\n')
				part := chunk[k+1:]
				if len(part)+len(right) > maxLine {
					skip = true
				}
				if k < 0 {
					if !skip {
						next := make([]byte, len(part)+len(right))
						copy(next, part)
						copy(next[len(part):], right)
						right = next
					}
					break
				}
				if !skip {
					line := part
					if len(right) > 0 {
						line = append(bytes.Clone(part), right...)
					}
					if accept(line) {
						slices.Reverse(out)
						return out, nil
					}
				}
				right = nil
				skip = false
				chunk = chunk[:k]
			}
		}
		if !skip && accept(right) {
			break
		}
	}
	slices.Reverse(out)
	return out, nil
}

type Cursor struct {
	file   os.FileInfo
	offset int64
	anchor []byte
}

func readAnchor(f *os.File, pos int64) ([]byte, error) {
	n := min(pos, 256)
	v := make([]byte, int(n))
	if n == 0 {
		return v, nil
	}
	_, err := f.ReadAt(v, pos-n)
	return v, err
}

// Read follows a renamed inode and recognizes an in-place truncation followed by rapid regrowth.
func (c *Cursor) Read(path string, visit func(string)) error {
	files, err := openFiles(path, nil)
	if err != nil {
		return err
	}
	defer files.close()
	if len(files) == 0 {
		return nil
	}
	i := 0
	var start int64
	if c.file == nil {
		// A panel restart may encounter a large pre-upgrade log. Restrict the initial
		// scan; later polls always resume from the last complete record.
		const initialBudget int64 = 64 << 20
		left := initialBudget
		for i < len(files)-1 && files[i].info.Size() < left {
			left -= files[i].info.Size()
			i++
		}
		start, err = aligned(files[i], max(0, files[i].info.Size()-left))
		if err != nil {
			return err
		}
	} else {
		i = len(files) - 1
		for idx, f := range files {
			if !os.SameFile(f.info, c.file) {
				continue
			}
			i = idx
			if f.info.Size() >= c.offset {
				v, e := readAnchor(f.File, c.offset)
				if e == nil && bytes.Equal(c.anchor, v) {
					start = c.offset
				}
			}
			break
		}
	}
	for ; i >= 0; i-- {
		f := files[i]
		pos, e := forward(f, start, i > 0, visit)
		start = 0
		if e != nil {
			return e
		}
		anchor, e := readAnchor(f.File, pos)
		if e != nil {
			if errors.Is(e, io.EOF) {
				c.file = nil
			}
			return e
		}
		c.file = f.info
		c.offset = pos
		c.anchor = anchor
	}
	return nil
}
