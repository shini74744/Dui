package xray

import (
	"encoding/json"
	"testing"
)

func TestUoTVersionGate(t *testing.T) {
	for _, tc := range []struct {
		settings string
		enabled  bool
		invalid  bool
	}{
		{`{"servers":[{"uot":true}]}`, false, false},
		{`{"servers":[{"uot":false,"UoTVersion":1}]}`, false, false},
		{`{"servers":[{"uot":true,"UoTVersion":2}]}`, true, false},
		{`{"address":"example.test","uot":true,"UoTVersion":1}`, true, false},
		{`{"servers":[{"uot":true,"UoTVersion":3}]}`, false, true},
	} {
		var cfg Config
		if err := json.Unmarshal([]byte(`{"outbounds":[{"protocol":"shadowsocks","settings":`+tc.settings+`}]}`), &cfg); err != nil {
			t.Fatal(err)
		}
		enabled, err := usesShadowsocksUoT(&cfg)
		if enabled != tc.enabled || (err != nil) != tc.invalid {
			t.Fatalf("unexpected UoT state for %s", tc.settings)
		}
		if (ValidateUoTTarget(&cfg, "vx-26.16") != nil) != (tc.enabled || tc.invalid) {
			t.Fatalf("old core: %s", tc.settings)
		}
		if (ValidateUoTTarget(&cfg, "vx-26.17") != nil) != tc.invalid {
			t.Fatalf("new core: %s", tc.settings)
		}
	}
}
