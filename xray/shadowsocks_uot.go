package xray

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

type uotOptions struct {
	Enabled bool `json:"uot"`
	Version int  `json:"UoTVersion"`
}

// Parse only Shadowsocks settings. Other protocols may define unrelated fields.
func usesShadowsocksUoT(cfg *Config) (bool, error) {
	if cfg == nil || len(cfg.OutboundConfigs) == 0 {
		return false, nil
	}
	var entries []struct {
		Protocol string          `json:"protocol"`
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(cfg.OutboundConfigs, &entries); err != nil {
		return false, err
	}
	active := false
	for _, entry := range entries {
		if entry.Protocol != "shadowsocks" || len(entry.Settings) == 0 {
			continue
		}
		var settings struct {
			uotOptions
			Servers []uotOptions `json:"servers"`
		}
		if err := json.Unmarshal(entry.Settings, &settings); err != nil {
			return false, fmt.Errorf("Shadowsocks 的 UDP over TCP 设置无效")
		}
		opts := settings.uotOptions
		if len(settings.Servers) > 0 {
			opts = settings.Servers[0]
		}
		if !opts.Enabled || opts.Version == 0 {
			continue
		}
		if opts.Version != 1 && opts.Version != 2 {
			return false, fmt.Errorf("UDP over TCP 版本应为 1 或 2")
		}
		active = true
	}
	return active, nil
}

func ValidateUoTTarget(cfg *Config, tag string) error {
	enabled, err := usesShadowsocksUoT(cfg)
	if err != nil {
		return err
	}
	if enabled && !supportsDUIVersion("Xray "+tag, 17) {
		return fmt.Errorf("已启用 UDP over TCP，需使用 DUI 内核 vx-26.17 或更高版本")
	}
	return nil
}

func ValidateUoTSupport(cfg *Config) error {
	enabled, err := usesShadowsocksUoT(cfg)
	if err != nil || !enabled {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	version, err := exec.CommandContext(ctx, GetBinaryPath(), "-version").Output()
	if err != nil || !supportsDUIVersion(string(version), 17) {
		return fmt.Errorf("开启 UDP over TCP 需要 DUI 内核 vx-26.17 或更高版本，请先升级内核")
	}
	return nil
}
