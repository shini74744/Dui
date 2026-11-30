package xray

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"slices"

	"x-ui/internal/routefamily"
)

// The saved template retains the real outbound tag. Only the config passed to
// Xray contains the derived Freedom outbounds. Rules keep their original order.
func ApplyRouteIPFamilies(cfg *Config) error {
	if !bytes.Contains(cfg.RouterConfig, []byte("duiIpFamily")) && !bytes.Contains(cfg.RouterConfig, []byte("duiSourceIP")) {
		return nil
	}
	var routing map[string]json.RawMessage
	var rules []map[string]json.RawMessage
	var outbounds []map[string]json.RawMessage
	if err := json.Unmarshal(cfg.RouterConfig, &routing); err != nil {
		return err
	}
	if err := json.Unmarshal(routing["rules"], &rules); err != nil {
		return err
	}
	if err := json.Unmarshal(cfg.OutboundConfigs, &outbounds); err != nil {
		return err
	}
	original := make(map[string]map[string]json.RawMessage, len(outbounds))
	for _, out := range outbounds {
		original[routeText(out["tag"])] = out
	}
	used := make(map[string]bool)
	var scopes map[string]json.RawMessage
	var standalone map[string]json.RawMessage
	var selectors []string
	if len(cfg.StrategyObservatory) > 0 {
		if err := json.Unmarshal(cfg.StrategyObservatory, &scopes); err != nil {
			return err
		}
		if raw := scopes["outbound"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &standalone); err != nil {
				return err
			}
			if raw := standalone["subjectSelector"]; len(raw) > 0 {
				if err := json.Unmarshal(raw, &selectors); err != nil {
					return err
				}
			}
		}
	}
	originalSelectorCount := len(selectors)
	for i, rule := range rules {
		raw, ok := rule["duiIpFamily"]
		if !ok {
			if _, specified := rule["duiSourceIP"]; specified {
				return fmt.Errorf("第 %d 条规则需要先选择出站 IP 版本", i+1)
			}
			continue
		}
		family := routeText(raw)
		tag := routeText(rule["outboundTag"])
		if family != "ipv4" && family != "ipv6" {
			return fmt.Errorf("第 %d 条规则的出站 IP 版本无效", i+1)
		}
		if routeText(rule["balancerTag"]) != "" || routeText(rule["fallbackTag"]) != "" {
			return fmt.Errorf("第 %d 条规则的固定 IP 版本需要单一直连出口", i+1)
		}
		base := original[tag]
		source := ""
		if field, specified := rule["duiSourceIP"]; specified {
			addr, err := netip.ParseAddr(routeText(field))
			if err != nil || (addr.Is4() != (family == "ipv4")) || addr.Is4In6() || addr.Zone() != "" || !addr.IsGlobalUnicast() {
				return fmt.Errorf("第 %d 条规则的出站地址必须是所选 IP 版本的单播地址", i+1)
			}
			source = addr.String()
		}
		key := FamilyOutboundTag(tag, family, source)
		if _, exists := original[key]; exists {
			return fmt.Errorf("第 %d 条规则的派生出口标签与已有标签冲突", i+1)
		}
		if !used[key] {
			out, err := familyOutbound(base, key, family, source)
			if err != nil {
				return fmt.Errorf("第 %d 条规则: %w", i+1, err)
			}
			outbounds = append(outbounds, out)
			used[key] = true
			if slices.Contains(selectors[:originalSelectorCount], tag) && !slices.Contains(selectors, key) {
				selectors = append(selectors, key)
			}
		}
		delete(rule, "duiIpFamily")
		delete(rule, "duiSourceIP")
		rule["outboundTag"], _ = json.Marshal(key)
	}
	var err error
	routing["rules"], err = json.Marshal(rules)
	if err != nil {
		return err
	}
	out, err := json.Marshal(outbounds)
	if err != nil {
		return err
	}
	rt, err := json.Marshal(routing)
	if err != nil {
		return err
	}
	if len(selectors) > originalSelectorCount {
		standalone["subjectSelector"], _ = json.Marshal(selectors)
		scopes["outbound"], err = json.Marshal(standalone)
		if err != nil {
			return err
		}
		patched, err := json.Marshal(scopes)
		if err != nil {
			return err
		}
		cfg.StrategyObservatory = patched
	}
	cfg.OutboundConfigs = out
	cfg.RouterConfig = rt
	return nil
}

func FamilyOutboundTag(tag, family, source string) string {
	key := routefamily.Prefix + family + "_" + base64.RawURLEncoding.EncodeToString([]byte(tag))
	if ip, err := netip.ParseAddr(source); err == nil {
		key += "." + base64.RawURLEncoding.EncodeToString(ip.AsSlice())
	}
	return key
}

func routeText(raw json.RawMessage) string {
	var v string
	_ = json.Unmarshal(raw, &v)
	return v
}

func familyOutbound(base map[string]json.RawMessage, tag, family, source string) (map[string]json.RawMessage, error) {
	var stream struct{ Sockopt struct{ DialerProxy string } }
	var proxy struct{ Tag string }
	for key, value := range map[string]any{"streamSettings": &stream, "proxySettings": &proxy} {
		if raw := base[key]; len(raw) > 0 {
			if err := json.Unmarshal(raw, value); err != nil {
				return nil, err
			}
		}
	}
	if routeText(base["protocol"]) != "freedom" || stream.Sockopt.DialerProxy != "" || proxy.Tag != "" {
		return nil, fmt.Errorf("请选择直接连接目标的 freedom 出口")
	}
	if bind := routeText(base["sendThrough"]); bind != "" {
		addr, err := netip.ParseAddr(bind)
		if err != nil || addr.Unmap().Is4() != (family == "ipv4") || (source != "" && !addr.IsUnspecified() && addr.String() != source) {
			return nil, fmt.Errorf("出口的发送地址与所选 IP 版本不匹配")
		}
	}
	settings := map[string]json.RawMessage{}
	if raw := base["settings"]; len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return nil, err
		}
	}
	if routeText(settings["redirect"]) != "" {
		return nil, fmt.Errorf("重定向出口不支持按规则选择 IP 版本")
	}
	var final []json.RawMessage
	if raw := settings["finalRules"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &final); err != nil {
			return nil, err
		}
	}
	strategy, wrong := "ForceIPv6", "0.0.0.0/0"
	if family == "ipv4" {
		strategy, wrong = "ForceIPv4", "::/0"
	}
	block, _ := json.Marshal(map[string]any{"action": "block", "ip": []string{wrong}, "blockDelay": "0"})
	settings["finalRules"], _ = json.Marshal(append([]json.RawMessage{block}, final...))
	delete(settings, "targetStrategy")
	delete(settings, "domainStrategy")
	out := maps.Clone(base)
	if source != "" {
		out["sendThrough"], _ = json.Marshal(source)
	}
	out["targetStrategy"], _ = json.Marshal(strategy)
	out["tag"], _ = json.Marshal(tag)
	data, err := json.Marshal(settings)
	out["settings"] = data
	return out, err
}
