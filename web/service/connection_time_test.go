package service

import (
	"path/filepath"
	"testing"

	"x-ui/core/xray/connectiontime"
	"x-ui/database"
	"x-ui/database/model"
)

func TestMeasuredConnectionTimesPersistByInboundAndUser(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dir)
	path := filepath.Join(dir, "panel.db")
	if err := database.InitDB(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.CloseDB() })
	in := model.Inbound{Port: 4567, Tag: "unit", Settings: "{}"}
	if err := database.GetDB().Create(&in).Error; err != nil {
		t.Fatal(err)
	}
	k := connectiontime.Key{Tag: in.Tag, Port: in.Port, IP: "192.0.2.1"}
	anonymous := k
	anonymous.User = true
	named := anonymous
	named.Email = "alice"
	other := k
	other.Port++
	for _, d := range []connectiontime.Delta{
		{Key: k, First: 100, Last: 102, Nanos: 5e9},
		{Key: anonymous, First: 101, Last: 101, Nanos: 2e9},
		{Key: named, First: 102, Last: 102, Nanos: 3e9},
		{Key: k, First: 200, Last: 200, Nanos: 1e9},
		{Key: other, First: 1, Last: 300, Nanos: 99e9},
	} {
		if err := saveConnectionTimes([]connectiontime.Delta{d}); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.CloseDB(); err != nil {
		t.Fatal(err)
	}
	if err := database.InitDB(path); err != nil {
		t.Fatal(err)
	}
	empty, alice := "", "Alice"
	for _, tc := range []struct {
		user               *string
		first, last, nanos int64
	}{{nil, 100, 200, 6e9}, {&empty, 101, 101, 2e9}, {&alice, 102, 102, 3e9}} {
		rows, err := SourceConnectionTimes(database.GetDB(), in.Id, tc.user, []string{k.IP})
		if err != nil {
			t.Fatal(err)
		}
		r := rows[k.IP]
		if len(rows) != 1 || r.FirstConnected != tc.first || r.LastConnected != tc.last || r.Nanos != tc.nanos {
			t.Fatalf("unexpected stored connection time: %+v", r)
		}
	}
}
