package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/kuangjm123/AIGate/internal/agent/adapters/codex"
	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/agent/state"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

func runConnect(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: agent connect codex [--provider <id>] [--model <provider/model>]")
	}
	switch args[0] {
	case "codex":
		return connectCodex(args[1:], stdout, stderr)
	default:
		return fmt.Errorf("暂不支持接入 %q，当前只支持 codex", args[0])
	}
}

func connectCodex(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("connect codex", flag.ContinueOnError)
	fs.SetOutput(stderr)
	providerID := fs.String("provider", "", "供应商 id")
	model := fs.String("model", "", "写入 Codex 的模型 id，默认取供应商的第一个模型")
	if err := fs.Parse(args); err != nil {
		return err
	}

	c, configPath, err := loadConfig()
	if err != nil {
		return err
	}

	allProviders := *providerID == ""
	var scope []config.Provider
	if allProviders {
		for _, p := range c.Providers {
			if p.Protocol == config.ProtocolOpenAIResponses {
				scope = append(scope, p)
			}
		}
		if len(scope) == 0 {
			return fmt.Errorf("请先添加至少一个 OpenAI Responses 供应商")
		}
		*providerID = scope[0].ID
	} else {
		provider, ok := c.Provider(*providerID)
		if !ok {
			return fmt.Errorf("供应商 %q 不存在，请先运行 agent provider add", *providerID)
		}
		if provider.Protocol != config.ProtocolOpenAIResponses {
			return fmt.Errorf("Codex 当前只支持 Responses 协议，供应商 %q 的协议是 %s", provider.ID, provider.Protocol)
		}
		scope = []config.Provider{provider}
	}

	models := make([]string, 0)
	for _, p := range scope {
		models = append(models, p.ModelSlugs()...)
	}
	if len(models) == 0 {
		return fmt.Errorf("供应商没有配置模型，请重新运行 agent provider add 并加上 --model")
	}

	if *model == "" {
		*model = models[0]
	} else if !strings.Contains(*model, "/") {
		prefixed := scope[0].ID + "/" + *model
		if !containsString(models, prefixed) {
			return fmt.Errorf("模型 %q 不在供应商模型列表中，可用：%s", *model, strings.Join(models, ", "))
		}
		*model = prefixed
	}
	if !containsString(models, *model) {
		return fmt.Errorf("模型 %q 不在当前供应商模型列表中，可用：%s", *model, strings.Join(models, ", "))
	}

	for _, p := range scope {
		if _, err := (keychain.OSStore{}).Get(keychain.ProviderAccount(p.ID)); err != nil {
			return fmt.Errorf("供应商 %q 的 API Key 不在系统钥匙串，请重新运行 agent provider add", p.ID)
		}
	}

	if err := ensureToken(&c); err != nil {
		return err
	}
	c.ActiveProvider = scope[0].ID
	if err := config.Save(configPath, c); err != nil {
		return err
	}

	edgePID := 0
	startedByUs := false
	if !edgeHealthy(c.LocalEdgePort) {
		pid, err := startEdge(c, configPath)
		if err != nil {
			return fmt.Errorf("启动 Local Edge 失败: %w", err)
		}
		if !waitHealthy(c.LocalEdgePort, 6*time.Second) {
			stopEdge(pid)
			return fmt.Errorf("Local Edge 未能在 %s 上启动，请检查端口是否被占用（日志：%s）", edgeAddr(c), config.LogPath(configPath))
		}
		edgePID = pid
		startedByUs = true
	}

	codexPath, err := codex.ConfigPath()
	if err != nil {
		return err
	}

	statePath := config.StatePath(configPath)
	st, err := state.Load(statePath)
	if err != nil {
		return err
	}

	fresh := !st.Connected || st.CodexPath != codexPath
	backup := ""
	if fresh {
		backup, err = codex.Backup(codexPath, filepath.Join(filepath.Dir(configPath), "backups"))
		if err != nil {
			if startedByUs {
				stopEdge(edgePID)
			}
			return fmt.Errorf("备份 Codex 配置失败: %w", err)
		}
	}

	result, err := codex.Apply(codexPath, codex.Wiring{
		Model:       *model,
		EdgeBaseURL: edgeBaseURL(c),
		Token:       c.LocalEdgeToken,
		Models:      models,
	})
	if err != nil {
		if startedByUs {
			stopEdge(edgePID)
		}
		return fmt.Errorf("写入 Codex 配置失败: %w", err)
	}
	if !fresh && st.CatalogOwned {
		result.CatalogOwned = true
	}

	if fresh {
		st = state.Codex{
			CodexPath:  codexPath,
			BackupPath: backup,
			Previous:   result.Previous,
		}
	}

	if err := codex.Verify(codexPath, *model, edgeBaseURL(c), c.LocalEdgeToken); err != nil {
		_, _ = codex.Rollback(codexPath, state.Codex{
			CodexPath:    codexPath,
			Previous:     result.Previous,
			Applied:      result.Applied,
			CatalogPath:  result.CatalogPath,
			CatalogHash:  result.CatalogHash,
			CatalogOwned: result.CatalogOwned,
		})
		if startedByUs {
			stopEdge(edgePID)
		}
		return fmt.Errorf("校验 Codex 配置失败: %w", err)
	}

	st.Connected = true
	if allProviders {
		st.ProviderID = ""
	} else {
		st.ProviderID = scope[0].ID
	}
	st.Model = *model
	st.ConfigHash = result.ConfigHash
	st.CatalogPath = result.CatalogPath
	st.CatalogHash = result.CatalogHash
	st.CatalogOwned = result.CatalogOwned
	st.Applied = result.Applied
	if startedByUs || st.EdgePID == 0 {
		st.EdgePID = edgePID
		st.EdgeStartedByUs = startedByUs
	}
	if err := state.Save(statePath, st); err != nil {
		_, _ = codex.Rollback(codexPath, state.Codex{
			CodexPath:    codexPath,
			Previous:     result.Previous,
			Applied:      result.Applied,
			CatalogPath:  result.CatalogPath,
			CatalogHash:  result.CatalogHash,
			CatalogOwned: result.CatalogOwned,
		})
		if startedByUs {
			stopEdge(edgePID)
		}
		return fmt.Errorf("保存 Agent 状态失败: %w", err)
	}

	fmt.Fprintf(stdout, "已接入 Codex：\n")
	if allProviders {
		fmt.Fprintf(stdout, "  供应商: 全部（%d 个）\n", len(scope))
	} else {
		fmt.Fprintf(stdout, "  供应商: %s (%s)\n", scope[0].ID, scope[0].BaseURL)
	}
	fmt.Fprintf(stdout, "  模型:   %s\n", *model)
	fmt.Fprintf(stdout, "  入口:   %s\n", edgeBaseURL(c))
	fmt.Fprintf(stdout, "  配置:   %s\n", codexPath)
	fmt.Fprintln(stdout, "Codex 不需要登录 ChatGPT；保持 Agent 运行即可转发。")
	fmt.Fprintln(stdout, "退出 Agent 或运行 agent disconnect codex 会恢复 Codex 原配置。")
	return nil
}

func containsString(list []string, item string) bool {
	for _, v := range list {
		if v == item {
			return true
		}
	}
	return false
}
