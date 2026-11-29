package cli

import (
	"fmt"
	"io"

	"github.com/kuangjm123/AIGate/internal/agent/adapters/codex"
	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/agent/state"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

func runStatus(_ []string, stdout, _ io.Writer) error {
	c, configPath, err := loadConfig()
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "配置文件: %s\n", configPath)
	fmt.Fprintf(stdout, "模式:     %s\n", c.Mode)
	fmt.Fprintf(stdout, "入口:     http://%s（%s）\n", edgeAddr(c), healthText(c))
	fmt.Fprintf(stdout, "供应商:   %s\n", activeText(c))
	if len(c.Providers) > 0 {
		fmt.Fprintln(stdout)
		printProviders(stdout, c, keychain.OSStore{})
	}

	st, err := state.Load(config.StatePath(configPath))
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout)
	if !st.Connected {
		fmt.Fprintln(stdout, "Codex:    未接入")
		if wired, err := codex.Inspect(mustCodexPath()); err == nil && wired["model_provider"] == codex.ProviderID {
			fmt.Fprintln(stdout, "警告:     Codex 配置仍指向 aigate，但 Agent 状态未记录；可运行 agent connect codex 重新接管。")
		}
		return nil
	}

	fmt.Fprintf(stdout, "Codex:    已接入 %s / %s\n", st.ProviderID, st.Model)
	fmt.Fprintf(stdout, "配置:     %s\n", st.CodexPath)
	if st.BackupPath != "" {
		fmt.Fprintf(stdout, "备份:     %s\n", st.BackupPath)
	}
	if !edgeHealthy(c.LocalEdgePort) {
		fmt.Fprintln(stdout, "警告:     Local Edge 未运行，Codex 请求会失败；请重新运行 agent proxy 或 agent connect codex。")
	}
	if err := codex.Verify(st.CodexPath, st.Model, edgeBaseURL(c), c.LocalEdgeToken); err != nil {
		fmt.Fprintf(stdout, "状态:     drift（%v）\n", err)
	} else {
		fmt.Fprintln(stdout, "状态:     ok")
	}
	return nil
}

func mustCodexPath() string {
	path, err := codex.ConfigPath()
	if err != nil {
		return ""
	}
	return path
}

func healthText(c config.Config) string {
	if edgeHealthy(c.LocalEdgePort) {
		return "运行中"
	}
	return "未运行"
}

func activeText(c config.Config) string {
	if c.ActiveProvider == "" {
		return "(未选择)"
	}
	return c.ActiveProvider
}
