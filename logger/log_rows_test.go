package logger

import "testing"

func TestLogRowLimit(t *testing.T) {
	for i := 0; i < 24; i++ {
		addToBuffer("INFO", "row limit fixture")
	}
	for _, n := range []int{0, 1, 20} {
		if got := len(GetLogs(n, "info")); got != n {
			t.Fatalf("requested %d rows, got %d", n, got)
		}
	}
}
