package xray

import (
	"encoding/json"
	"testing"
)

func TestRouteIPFamiliesKeepUsersAndOutboundsSeparate(t *testing.T) {
	cfg := &Config{RouterConfig: []byte("{\"rules\":[{\"user\":[\"alice\"],\"outboundTag\":\"direct\",\"duiIpFamily\":\"ipv4\"},{\"user\":[\"bob\"],\"outboundTag\":\"direct\",\"duiIpFamily\":\"ipv6\"},{\"user\":[\"carol\"],\"outboundTag\":\"direct\"},{\"user\":[\"dave\"],\"outboundTag\":\"direct\",\"duiIpFamily\":\"ipv4\"}]}"), OutboundConfigs: []byte("[{\"tag\":\"direct\",\"protocol\":\"freedom\",\"settings\":{\"userLevel\":4,\"finalRules\":[{\"action\":\"allow\",\"ip\":[\"127.0.0.1\"]}]}}]")}
	cfg.StrategyObservatory = []byte("{\"outbound\":{\"subjectSelector\":[\"direct\"],\"probeInterval\":\"48s\"}}")
	if err := ApplyRouteIPFamilies(cfg); err != nil {
		t.Fatal(err)
	}
	var outs []struct {
		Tag, TargetStrategy string
		Settings            struct {
			UserLevel  int
			FinalRules []struct {
				Action string
				IP     []string
			}
		}
	}
	if err := json.Unmarshal(cfg.OutboundConfigs, &outs); err != nil {
		t.Fatal(err)
	}
	if len(outs) != 3 || outs[0].TargetStrategy != "" || len(outs[0].Settings.FinalRules) != 1 {
		t.Fatal("base or dedup", outs)
	}
	for i, w := range []string{"ForceIPv4", "ForceIPv6"} {
		o := outs[i+1]
		if o.TargetStrategy != w || o.Settings.UserLevel != 4 || len(o.Settings.FinalRules) != 2 || o.Settings.FinalRules[0].Action != "block" || o.Settings.FinalRules[1].Action != "allow" {
			t.Fatal(o)
		}
	}
	var obs struct {
		Outbound struct {
			SubjectSelector []string
			ProbeInterval   string
		}
	}
	if err := json.Unmarshal(cfg.StrategyObservatory, &obs); err != nil || len(obs.Outbound.SubjectSelector) != 3 || obs.Outbound.ProbeInterval != "48s" {
		t.Fatal(obs, err)
	}
	var rt struct {
		Rules []struct {
			User                     []string
			OutboundTag, DuiIpFamily string
		}
	}
	if err := json.Unmarshal(cfg.RouterConfig, &rt); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"alice", "bob", "carol", "dave"} {
		r := rt.Rules[i]
		if r.User[0] != name || r.OutboundTag != []string{outs[1].Tag, outs[2].Tag, "direct", outs[1].Tag}[i] || r.DuiIpFamily != "" {
			t.Fatal(r)
		}
	}
}
func TestRouteIPFamiliesRejectUnsafeCombinations(t *testing.T) {
	for _, out := range []string{
		"{\"protocol\":\"socks\"}", "{\"protocol\":\"freedom\",\"sendThrough\":\"::1\"}", "{\"protocol\":\"freedom\",\"proxySettings\":{\"tag\":\"relay\"}}",
		"{\"protocol\":\"freedom\",\"settings\":{\"redirect\":\"localhost:1234\"}}", "{\"protocol\":\"freedom\",\"streamSettings\":{\"sockopt\":{\"dialerProxy\":\"relay\"}}}",
	} {
		var obj map[string]any
		json.Unmarshal([]byte(out), &obj)
		obj["tag"] = "x"
		data, _ := json.Marshal([]any{obj})
		c := Config{RouterConfig: []byte("{\"rules\":[{\"duiIpFamily\":\"ipv4\",\"user\":[\"a\"],\"outboundTag\":\"x\"}]}"), OutboundConfigs: data}
		if ApplyRouteIPFamilies(&c) == nil {
			t.Fatal(out)
		}
	}
}
