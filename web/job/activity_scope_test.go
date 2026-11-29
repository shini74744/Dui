package job

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"x-ui/database"
	"x-ui/database/model"
)

func TestActivityDetailsInboundAndUserScopes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XUI_BIN_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "panel.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	inbound := model.Inbound{Tag: "demo", Port: listener.Addr().(*net.TCPAddr).Port, Settings: `{"clients":[{"email":"alice"},{"email":"bob"}]}`}
	if err := database.GetDB().Create(&inbound).Error; err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "access.log")
	setLog := func(path string) {
		t.Helper()
		cfg, err := json.Marshal(map[string]any{"log": map[string]string{"access": path}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.json"), cfg, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var lines string
	for _, email := range []string{"alice", "bob", ""} {
		client, err := net.Dial("tcp4", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		server, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = server.Close() })
		if email == "bob" {
			// The same endpoint previously belonged to Alice.
			lines += fmt.Sprintf("2026/11/29 11:59:00 from tcp:%s accepted tcp:alice.example:443 [demo -> direct] email: alice\n", client.LocalAddr())
		}
		if email != "" {
			lines += fmt.Sprintf("2026/11/29 12:00:00 from tcp:%s accepted tcp:%s.example:443 [demo -> direct] email: %s\n", client.LocalAddr(), email, email)
		}
	}
	lines += "2026/11/29 12:00:00 from tcp:192.0.2.1:10001 accepted tcp:other.example:443 [demo-other -> direct] email: alice\n"
	if err := os.WriteFile(logPath, []byte(lines), 0600); err != nil {
		t.Fatal(err)
	}
	setLog(logPath)
	all, err := GetInboundActivityDetails(inbound.Id, false)
	if err != nil {
		t.Fatal(err)
	}
	if all.SourceIPs != 1 || all.OnlineConnections != 3 || len(all.Destinations) != 2 || all.IPs[0].Count != 3 {
		t.Fatalf("unexpected inbound details: %+v", all)
	}
	for email, records := range map[string]int{"alice": 2, "bob": 1} {
		user, err := GetClientActivityDetails(inbound.Id, email, false)
		if err != nil {
			t.Fatal(err)
		}
		if user.OnlineConnections != 1 || len(user.IPs) != 1 || user.IPs[0].Count != records || len(user.Destinations) != 1 || user.Destinations[0].Host != email+".example" {
			t.Fatalf("unexpected %s details: %+v", email, user)
		}
	}
	if _, err := GetClientActivityDetails(inbound.Id, "", false); err == nil {
		t.Fatal("an unnamed client must not select the entire multi-user inbound")
	}
	setLog("none")
	all, err = GetInboundActivityDetails(inbound.Id, false)
	if err != nil {
		t.Fatal(err)
	}
	if all.OnlineConnections != 3 || all.SourceIPs != 1 || all.IPs[0].Count != 0 || all.Note == "" {
		t.Fatalf("live sockets without an access log: %+v", all)
	}
}
