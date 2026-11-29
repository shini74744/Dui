package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccessLogFiltering(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XUI_BIN_FOLDER", d)
	path := filepath.Join(d, "access.log")
	cfg, _ := json.Marshal(map[string]any{"log": map[string]string{"access": path}})
	if e := os.WriteFile(filepath.Join(d, "config.json"), cfg, 0600); e != nil {
		t.Fatal(e)
	}
	b := "from tcp:192.0.2.1:1234 accepted tcp:example.test:443 [fixture -> "
	if e := os.WriteFile(path, []byte(b+"my-direct] email: test-user\n"+b+"my-deny] email: test-user\n"+b+"proxy] email: test-user\n"), 0600); e != nil {
		t.Fatal(e)
	}
	r := new(ServerService).GetXrayLogs("20", "test-user", "false", "false", "true", []string{"my-direct"}, []string{"my-deny"})
	if len(r) != 1 || !strings.HasSuffix(r[0], "proxy] email: test-user p") {
		t.Fatal(r)
	}
	if logRows("-1") != 0 || logRows("100000") != 500 {
		t.Fatal("invalid row limits")
	}
}
