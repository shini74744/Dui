package xray

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"x-ui/logger"
)

func TestCoreLogSeverityAndCrashReport(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XUI_BIN_FOLDER", d)
	w := NewLogWriter()
	w.Write([]byte("2026/01/01 01:02:03 [Warning] audit periodic check fai"))
	w.Write([]byte("led\n[Info] handled exception; continuing\n"))
	w.Flush()
	rows := logger.GetLogs(20, "debug")
	if !strings.Contains(strings.Join(rows, "\n"), "WARNING - XRAY: audit periodic check failed") {
		t.Fatal("severity or message changed")
	}
	files, _ := filepath.Glob(filepath.Join(d, "core_crash_*"))
	if len(files) != 0 {
		t.Fatal("false crash report")
	}
	w.Write([]byte("panic: fixture\n"))
	files, _ = filepath.Glob(filepath.Join(d, "core_crash_*"))
	if len(files) != 1 {
		t.Fatal("expected a crash report")
	}
	st, _ := os.Stat(files[0])
	if st.Mode().Perm()&0077 != 0 {
		t.Fatal("report permissions")
	}
}
