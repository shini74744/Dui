package accesslog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	if e := os.WriteFile(p, []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestCursorTracksRotationsTruncationAndPartial(t *testing.T) {
	p := filepath.Join(t.TempDir(), "access.log")
	var c Cursor
	var got []string
	read := func() {
		t.Helper()
		if e := c.Read(p, func(s string) { got = append(got, s) }); e != nil {
			t.Fatal(e)
		}
	}
	put(t, p, "a\npart")
	read()
	put(t, p, "a\npartial\nlast\n")
	if e := os.Rename(p, p+".dui-20261129T010000.000000000Z"); e != nil {
		t.Fatal(e)
	}
	put(t, p, "b\n")
	read()
	put(t, p, "c\nd\n")
	read()
	read()
	if want := []string{"a", "partial", "last", "b", "c", "d"}; !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}
func TestHistoryTailAcrossFiles(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "access.log")
	legacy := filepath.Join(d, "old")
	put(t, legacy, "old\n")
	put(t, p+".dui-20261129T010000.000000000Z", "archive\n")
	put(t, p, strings.Repeat("a", blockSize+11)+"\nrecent\nlast\n")
	var got []string
	_, limited, e := History(p, []string{legacy}, 64<<20, func(s string) { got = append(got, s) })
	if e != nil || limited || len(got) != 5 || got[0] != "old" || got[1] != "archive" || got[4] != "last" {
		t.Fatalf("history %d %v", len(got), e)
	}
	got = nil
	n, limited, e := History(p, nil, 12, func(s string) { got = append(got, s) })
	if e != nil || !limited || n != 12 || !slices.Equal(got, []string{"recent", "last"}) {
		t.Fatalf("budget %v %v", got, e)
	}
	out, e := Tail(p, 2, func(s string) (string, bool) { return s, s == "archive" || s == "last" })
	if e != nil || !slices.Equal(out, []string{"archive", "last"}) {
		t.Fatalf("tail %v %v", out, e)
	}
}
func TestTailStopsAtNewestMatch(t *testing.T) {
	p := filepath.Join(t.TempDir(), "access.log")
	put(t, p, strings.Repeat("routine\n", 6000))
	n := 0
	s, e := Tail(p, 20, func(line string) (string, bool) { n++; return line, true })
	if len(s) != 20 || n != 20 || e != nil {
		t.Fatalf("visited %d", n)
	}
}

func TestHistoricalFinalLineWithoutNewline(t *testing.T) {
	p := filepath.Join(t.TempDir(), "access.log")
	put(t, p, "first\nfinal")
	var lines []string
	_, _, err := History(p, nil, 64<<20, func(s string) { lines = append(lines, s) })
	if err != nil || !slices.Equal(lines, []string{"first", "final"}) {
		t.Fatal(lines, err)
	}
}
