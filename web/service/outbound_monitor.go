package service

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"x-ui/xray"
)

const defaultOutboundPing = `{"destination":"http://www.google.com/gen_204","interval":"1m","sampling":2,"timeout":"10s","connectivity":"http://connectivitycheck.platform.hicloud.com/generate_204"}`

type probeSubjects struct {
	Subjects []string        `json:"subjectSelector"`
	Ping     json.RawMessage `json:"pingConfig"`
}

type probeScope struct {
	name     string
	exact    bool
	subjects []string
	// Inherited probes run only in the intersection of legacy and balancer prefixes.
	balancers []string
}

func matchesProbeTag(selectors []string, tag string, exact bool) bool {
	for _, selector := range selectors {
		if tag == selector || (!exact && strings.HasPrefix(tag, selector)) {
			return true
		}
	}
	return false
}

func routingProbeScopes(cfg *xray.Config) []probeScope {
	var explicit map[string]probeSubjects
	var legacyPing, legacyBurst *probeSubjects
	_ = json.Unmarshal(cfg.StrategyObservatory, &explicit)
	_ = json.Unmarshal(cfg.Observatory, &legacyPing)
	_ = json.Unmarshal(cfg.BurstObservatory, &legacyBurst)
	if len(explicit) == 0 {
		var active []probeScope
		if legacyPing != nil {
			active = append(active, probeScope{name: "legacyPing", subjects: legacyPing.Subjects})
		}
		if legacyBurst != nil {
			active = append(active, probeScope{name: "legacyBurst", subjects: legacyBurst.Subjects})
		}
		return active
	}
	var routing struct {
		Balancers []struct {
			Selector []string
			Strategy struct{ Type string }
		}
	}
	_ = json.Unmarshal(cfg.RouterConfig, &routing)
	groups := map[string][]string{}
	for _, b := range routing.Balancers {
		key := strings.ToLower(b.Strategy.Type)
		if key == "" {
			key = "random"
		}
		groups[key] = append(groups[key], b.Selector...)
	}
	var scopes []probeScope
	for _, name := range []string{"outbound", "leastPing", "leastLoad", "random", "roundRobin"} {
		if settings, ok := explicit[name]; ok {
			scopes = append(scopes, probeScope{name: name, exact: name == "outbound", subjects: settings.Subjects})
			continue
		}
		group := groups[strings.ToLower(name)]
		if name == "outbound" || len(group) == 0 {
			continue
		}
		inherited := legacyBurst
		if inherited == nil || (name == "leastPing" && legacyPing != nil) {
			inherited = legacyPing
		}
		if inherited != nil {
			scopes = append(scopes, probeScope{name: name, subjects: inherited.Subjects, balancers: group})
		}
	}
	return scopes
}

func (s probeScope) matches(tag string) bool {
	return matchesProbeTag(s.subjects, tag, s.exact) && (s.balancers == nil || matchesProbeTag(s.balancers, tag, false))
}

// Build from the saved outbound list, before runtime-only outbounds are generated.
// This never edits the template or enrolls a routing rule in health-based selection.
func configureOutboundMonitor(cfg *xray.Config, template string) {
	cfg.OutboundMonitor = nil
	var outbounds []struct{ Tag, Protocol string }
	if json.Unmarshal(cfg.OutboundConfigs, &outbounds) != nil {
		return
	}
	scopes := routingProbeScopes(cfg)
	var targets []string
	seen := make(map[string]bool, len(outbounds))
	for _, o := range outbounds {
		if o.Tag == "" || o.Tag == "api" || seen[o.Tag] || strings.HasPrefix(o.Tag, "__dui_blacklist_") {
			continue
		}
		seen[o.Tag] = true
		switch strings.ToLower(o.Protocol) {
		case "", "blackhole", "block", "dns", "loopback":
			continue
		}
		if !slices.ContainsFunc(scopes, func(s probeScope) bool { return s.matches(o.Tag) }) {
			targets = append(targets, o.Tag)
		}
	}
	if len(targets) == 0 {
		return
	}
	var saved struct {
		Active   map[string]probeSubjects `json:"strategyObservatory"`
		Disabled map[string]probeSubjects `json:"duiDisabledProbes"`
	}
	_ = json.Unmarshal([]byte(template), &saved)
	params := saved.Active["outbound"].Ping
	if len(params) == 0 {
		params = saved.Disabled["outbound"].Ping
	}
	cfg.OutboundMonitor, _ = json.Marshal(probeSubjects{Subjects: targets, Ping: monitorPing(params)})
}

// Preserve partial legacy parameters using the same omitted-field defaults as
// the editor. New profiles get the panel defaults. Invalid disabled settings
// must not make a scheduler overflow its timer during startup.
func monitorPing(raw json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return json.RawMessage(defaultOutboundPing)
	}
	for k, v := range map[string]string{"interval": `"1m"`, "timeout": `"5s"`, "sampling": "10"} {
		if len(fields[k]) == 0 || string(fields[k]) == "null" {
			fields[k] = json.RawMessage(v)
		}
	}
	raw, _ = json.Marshal(fields)

	var p struct {
		Interval, Timeout, Destination, Connectivity, HTTPMethod string
		Sampling                                                 int
	}
	if json.Unmarshal(raw, &p) != nil || p.Sampling < 1 || p.Sampling > 1000 {
		return json.RawMessage(defaultOutboundPing)
	}
	interval, e1 := time.ParseDuration(p.Interval)
	timeout, e2 := time.ParseDuration(p.Timeout)
	if e1 != nil || e2 != nil || timeout <= 0 || interval < 10*time.Second || interval > time.Duration(math.MaxInt64)/time.Duration(p.Sampling)/2 {
		return json.RawMessage(defaultOutboundPing)
	}
	return raw
}
