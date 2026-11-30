package codex

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// baseInstructions 是 Codex 模型目录要求的 base_instructions。Codex 在自定义
// provider + model_catalog_json 模式下会把它作为系统提示；缺失时整份配置无法加载。
//
//go:embed instructions.md
var baseInstructions string

// WriteCatalog 生成/更新 Codex 的模型目录文件。保留用户添加的模型和字段，
// 只覆盖 AIGate 管理的模型条目。返回文件哈希，以及文件是否由本次创建。
func WriteCatalog(path string, models []string) (string, bool, error) {
	doc := map[string]any{}
	owned := false

	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &doc); err != nil {
				return "", false, fmt.Errorf("解析已有模型目录 %s: %w", path, err)
			}
		}
	case os.IsNotExist(err):
		owned = true
	default:
		return "", false, err
	}

	entries, _ := doc["models"].([]any)
	kept := make([]any, 0, len(entries)+len(models))
	index := make(map[string]int, len(entries)+len(models))
	for _, raw := range entries {
		m, ok := raw.(map[string]any)
		if !ok {
			kept = append(kept, raw)
			continue
		}
		if managedEntry(m) {
			// 上一次接入生成的条目，稍后按当前列表重建。
			continue
		}
		kept = append(kept, m)
		if slug, _ := m["slug"].(string); slug != "" {
			index[slug] = len(kept) - 1
		}
	}
	entries = kept

	for i, model := range models {
		if model == "" {
			continue
		}
		entry := catalogEntry(model, i+1)
		if at, ok := index[model]; ok {
			if existing, ok := entries[at].(map[string]any); ok {
				for k, v := range entry {
					existing[k] = v
				}
				entries[at] = existing
				continue
			}
		}
		entries = append(entries, entry)
		index[model] = len(entries) - 1
	}

	doc["models"] = entries
	out, err := json.MarshalIndent(doc, "", " ")
	if err != nil {
		return "", false, err
	}
	out = append(out, '\n')
	if err := writeFile(path, out); err != nil {
		return "", false, err
	}
	return hashBytes(out), owned, nil
}

func catalogEntry(slug string, priority int) map[string]any {
	display := slug
	if at := strings.Index(slug, "/"); at > 0 && at < len(slug)-1 {
		display = slug[:at] + " · " + slug[at+1:]
	}
	entry := map[string]any{
		"slug":                             slug,
		"display_name":                     display,
		"description":                      slug + " via AIGate",
		"base_instructions":                baseInstructions,
		"default_reasoning_level":          "high",
		"supported_reasoning_levels":       levels("low", "medium", "high"),
		"shell_type":                       "unified_exec",
		"visibility":                       "list",
		"supported_in_api":                 true,
		"priority":                         priority,
		"support_verbosity":                false,
		"apply_patch_tool_type":            "freeform",
		"truncation_policy":                map[string]any{"mode": "tokens", "limit": 10000},
		"experimental_supported_tools":     []any{},
		"input_modalities":                 []any{"text"},
		"context_window":                   1000000,
		"effective_context_window_percent": 95,
		"auto_compact_token_limit":         272000,
		"service_tiers":                    []any{},
		"supports_search_tool":             true,
		"supports_parallel_tool_calls":     true,
		"supports_reasoning_summaries":     true,
		"multi_agent_version":              "v2",
	}
	if strings.Contains(strings.ToLower(slug), "deepseek") {
		entry["shell_type"] = "shell_command"
		entry["support_verbosity"] = true
		entry["default_verbosity"] = "low"
		entry["default_reasoning_summary"] = "none"
	}
	return entry
}

func levels(names ...string) []any {
	out := make([]any, 0, len(names))
	for _, name := range names {
		out = append(out, map[string]any{"effort": name, "description": ""})
	}
	return out
}

func managedEntry(m map[string]any) bool {
	desc, _ := m["description"].(string)
	return strings.HasSuffix(desc, " via AIGate")
}
