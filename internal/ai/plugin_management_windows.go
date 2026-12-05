//go:build windows

package ai

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"
)

// Plugins uses the root runtime profile, never a supplier's private account
// directory. Search/install are explicit user actions owned by the Host.
func (t Translator) Plugins(ctx context.Context, operation, query, spec string) (json.RawMessage, error) {
	if operation != "plugins.list" && operation != "plugins.search" && operation != "plugins.discover" && operation != "plugins.install" {
		return nil, errors.New("插件操作无效")
	}
	if len(query) > 512 || len(spec) > 2048 || strings.ContainsAny(spec, "\r\n\x00") {
		return nil, errors.New("插件名称无效")
	}
	if operation == "plugins.install" && strings.TrimSpace(spec) == "" {
		return nil, errors.New("请输入插件包名或仓库地址")
	}
	if t.RootDataDirectory == "" {
		t.RootDataDirectory = t.DataDirectory
	}
	t.DataDirectory = filepath.Join(t.RootDataDirectory, "plugin-manager")
	if operation == "plugins.install" {
		if err := preparePluginCodeDirectory(filepath.Join(t.DataDirectory, "config", "magpie", "plugins")); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	output, err := t.invokeBounded(ctx, map[string]any{"operation": operation, "pluginQuery": query, "pluginSpec": spec}, 8<<20)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var result struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(output, &result) != nil {
		return nil, errors.New("插件服务返回无效响应")
	}
	if result.Error != "" {
		return nil, errors.New(result.Error)
	}
	if err != nil {
		return nil, errors.New("插件操作未完成")
	}
	return output, nil
}
