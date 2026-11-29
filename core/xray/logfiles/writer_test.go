package logfiles

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestRotationRetentionAndSharedWriter(t *testing.T) {
	p := filepath.Join(t.TempDir(), "error.log")
	a, e := open(p, 12)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	b, e := open(p, 12)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	for i := 0; i < 20; i++ {
		w := a
		if i%2 == 1 {
			w = b
		}
		if _, e = fmt.Fprintf(w, "%02d\n", i); e != nil {
			t.Fatal(e)
		}
	}
	fs, e := Archives(p)
	if e != nil || len(fs) != Keep {
		t.Fatalf("archives %v: %v", fs, e)
	}
	var got strings.Builder
	for _, f := range append(fs, p) {
		d, e := os.ReadFile(f)
		if e != nil {
			t.Fatal(e)
		}
		got.Write(d)
		st, _ := os.Stat(f)
		if runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
			t.Fatal("archive permissions")
		}
	}
	var want strings.Builder
	for i := 4; i < 20; i++ {
		fmt.Fprintf(&want, "%02d\n", i)
	}
	if got.String() != want.String() {
		t.Fatalf("retention %q", got.String())
	}
}
func TestRotationFailurePreservesCurrentFile(t *testing.T) {
	d := t.TempDir()
	parent := filepath.Join(d, "logs")
	if e := os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(parent, "error.log")
	w, e := open(p, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	fmt.Fprint(w, "old\n")
	if err := os.Rename(parent, parent+"-moved"); err != nil {
		t.Skip(err)
	}
	if _, err := fmt.Fprint(w, "new\n"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(parent+"-moved", "error.log"))
	if err != nil || string(data) != "old\nnew\n" {
		t.Fatalf("lost records %q, %v", data, err)
	}
}
func TestConcurrentHandlesAndExternalTruncate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "access.log")
	var g sync.WaitGroup
	for i := 0; i < 5; i++ {
		g.Add(1)
		go func() {
			defer g.Done()
			w, e := open(p, 4096)
			if e != nil {
				t.Error(e)
				return
			}
			defer w.Close()
			for j := 0; j < 40; j++ {
				if _, e = fmt.Fprintln(w, "ok"); e != nil {
					t.Error(e)
					return
				}
			}
		}()
	}
	g.Wait()
	b, e := os.ReadFile(p)
	if e != nil || strings.Count(string(b), "ok\n") != 200 {
		t.Fatalf("lost concurrent rows %d, %v", len(b), e)
	}
	w, e := open(p, 600)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	if err := os.Truncate(p, 0); err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(w, "new\n")
	fs, _ := Archives(p)
	if len(fs) != 0 {
		t.Fatal("rotated an externally cleared file")
	}
}

func TestLogRotationPreservesMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	p := filepath.Join(t.TempDir(), "access.log")
	if e := os.WriteFile(p, []byte("old\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(p, 0640); e != nil {
		t.Fatal(e)
	}
	w, e := open(p, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	if _, e = fmt.Fprint(w, "next\n"); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(p)
	if e != nil || st.Mode().Perm() != 0640 {
		t.Fatal(st, e)
	}
}

func TestRenameFallback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			d := t.TempDir()
			active := filepath.Join(d, "active")
			next := filepath.Join(d, "next")
			archive := filepath.Join(d, "archive")
			if e := os.WriteFile(active, []byte("old"), 0600); e != nil {
				t.Fatal(e)
			}
			if !fail {
				if e := os.WriteFile(next, []byte("new"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			err := installNext(active, next, archive, func(string, string) error { return os.ErrPermission })
			if (err != nil) != fail {
				t.Fatal(err)
			}
			b, e := os.ReadFile(active)
			if e != nil {
				t.Fatal(e)
			}
			if fail {
				if string(b) != "old" {
					t.Fatal("source lost")
				}
				return
			}
			old, e := os.ReadFile(archive)
			if e != nil || string(old) != "old" || string(b) != "new" {
				t.Fatal("bad archive", e)
			}
		})
	}
}
