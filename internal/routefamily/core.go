// Package routefamily checks the native Freedom final-rule capability before
// using a kernel with strict per-route IP families.
package routefamily

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const Prefix = "__dui_family_"

func CheckCore(path string, config []byte) error {
	if !bytes.Contains(config, []byte(Prefix)) {
		return nil
	}
	// Old kernels silently ignore finalRules, so a positive config test alone
	// cannot confirm enforcement. This fixture has no listeners or credentials.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "run", "-test", "-format", "json", "-config", "stdin:")
	cmd.Stdin = strings.NewReader("{\"outbounds\":[{\"protocol\":\"freedom\",\"settings\":{\"finalRules\":[{\"action\":\"dui-check-family\"}]}}]}")
	diagnostic, err := cmd.CombinedOutput()
	if err == nil || !bytes.Contains(diagnostic, []byte("unknown action: dui-check-family")) {
		return fmt.Errorf("当前内核不支持按规则限制出站 IP 版本，请使用支持 freedom.finalRules 的内核")
	}
	return nil
}
