package job

import (
	"log"
	"os"
	"path/filepath"
	"testing"
	"x-ui/database"
	"x-ui/database/model"
)

func TestLimitArchiveFailureKeepsSource(t *testing.T) {
	p := filepath.Join(t.TempDir(), "limit.log")
	if err := os.WriteFile(p, []byte("source\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p+".prev", 0700); err != nil {
		t.Fatal(err)
	}
	if rotateLimitLog(p, p+".prev") == nil {
		t.Fatal("expected failed archival")
	}
	if b, e := os.ReadFile(p); e != nil || string(b) != "source\n" {
		t.Fatal("source lost", e)
	}
}
func TestIPLimitLoggerIsLocal(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XUI_LOG_FOLDER", d)
	if err := database.InitDB(filepath.Join(d, "test.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })
	in := model.Inbound{Tag: "fixture", Port: 11152, Enable: true, Settings: `{"clients":[{"email":"fixture","limitIp":1}]}`}
	if err := database.GetDB().Create(&in).Error; err != nil {
		t.Fatal(err)
	}
	prev := log.Writer()
	j := new(CheckClientIpJob)
	j.updateInboundClientIps(&model.InboundClientIps{ClientEmail: "fixture"}, "fixture", []string{"192.0.2.1", "192.0.2.2"})
	if log.Writer() != prev {
		t.Fatal("standard logger redirected")
	}
	b, e := os.ReadFile(filepath.Join(d, "3xipl.log"))
	if len(b) == 0 || e != nil {
		t.Fatal("missing limit log", e)
	}
}
