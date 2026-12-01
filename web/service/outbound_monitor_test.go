package service

import (
	"encoding/json"
	"reflect"
	"testing"
	"x-ui/xray"
)

func TestAutoOutboundCoverage(t *testing.T) {
	const outs = `[{"tag":"a","protocol":"freedom"},{"tag":"ab","protocol":"socks"},{"tag":"b","protocol":"socks"},{"tag":"new","protocol":"http"},{"tag":"api","protocol":"freedom"},{"tag":"__dui_blacklist_1","protocol":"freedom"},{"tag":"closed","protocol":"block"},{"tag":"dns","protocol":"dns"},{"tag":"lo","protocol":"loopback"},{"tag":"drop","protocol":"BLACKHOLE"},{"tag":"ab","protocol":"socks"}]`
	cases := []struct {
		name, scopes, routing, legacy, burst string
		want                                 []string
	}{
		{"unreferenced", "", "", "", "", []string{"a", "ab", "b", "new"}},
		{"exact", `{"outbound":{"subjectSelector":["a"]}}`, "", "", "", []string{"ab", "b", "new"}},
		{"strategy-prefix", `{"roundRobin":{"subjectSelector":["a"]},"outbound":{"subjectSelector":["a"]}}`, "", "", "", []string{"b", "new"}},
		{"legacy", "", "", `{"subjectSelector":["a"]}`, "", []string{"b", "new"}},
		{"unused legacy", `{"outbound":{"subjectSelector":[]}}`, "", `{"subjectSelector":["a"]}`, "", []string{"a", "ab", "b", "new"}},
		{"inherited intersection", `{"outbound":{"subjectSelector":[]}}`, `{"balancers":[{"selector":["ab"],"strategy":{"type":"leastLoad"}}]}`, "", `{"subjectSelector":["a","new"]}`, []string{"a", "b", "new"}},
		{"all covered", `{"random":{"subjectSelector":[""]}}`, "", "", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &xray.Config{OutboundConfigs: []byte(outs), StrategyObservatory: []byte(tc.scopes), RouterConfig: []byte(tc.routing), Observatory: []byte(tc.legacy), BurstObservatory: []byte(tc.burst)}
			configureOutboundMonitor(c, `{}`)
			var p probeSubjects
			if c.OutboundMonitor != nil {
				if err := json.Unmarshal(c.OutboundMonitor, &p); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(p.Subjects, tc.want) {
				t.Fatalf("got %q want %q", p.Subjects, tc.want)
			}
			if string(c.RouterConfig) != tc.routing || string(c.StrategyObservatory) != tc.scopes {
				t.Fatal("routing configuration changed")
			}
		})
	}
}

func TestAutoOutboundSavedParameters(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{}`, "1m"}, {`{"duiDisabledProbes":{"outbound":{"pingConfig":{"interval":"17m","future":"keep"}}}}`, "17m"},
		{`{"strategyObservatory":{"outbound":{"pingConfig":{"interval":"23m"}}},"duiDisabledProbes":{"outbound":{"pingConfig":{"interval":"11m"}}}}`, "23m"},
		{`{"duiDisabledProbes":{"outbound":{"pingConfig":{"interval":"2000000h","timeout":"3s","sampling":1000}}}}`, "1m"},
	} {
		var cfg xray.Config
		cfg.OutboundConfigs = []byte(`[{"tag":"unused","protocol":"freedom"}]`)
		configureOutboundMonitor(&cfg, tc.input)
		var p struct {
			PingConfig struct{ Interval, Future string }
		}
		if err := json.Unmarshal(cfg.OutboundMonitor, &p); err != nil || p.PingConfig.Interval != tc.want {
			t.Fatal(tc.want, string(cfg.OutboundMonitor), err)
		}
		if tc.want == "17m" && p.PingConfig.Future != "keep" {
			t.Fatal("lost extension")
		}
	}
}
