package cli

import (
	"fmt"
	"io"

	"github.com/kuangjm123/AIGate/internal/agent/adapters/codex"
	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/agent/state"
)

func runDisconnect(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: agent disconnect codex")
	}
	switch args[0] {
	case "codex":
		return disconnectCodex(stdout)
	default:
		return fmt.Errorf("暂不支持断开 %q，当前只支持 codex", args[0])
	}
}

func disconnectCodex(stdout io.Writer) error {
	_, configPath, err := loadConfig()
	if err != nil {
		return err
	}
	statePath := config.StatePath(configPath)
	st, err := state.Load(statePath)
	if err != nil {
		return err
	}
	if !st.Connected {
		fmt.Fprintln(stdout, "Codex 当前没有接入 AIGate。")
		return nil
	}

	var drift []string
	if st.CodexPath != "" {
		drift, err = codex.Rollback(st.CodexPath, st)
		if err != nil {
			return fmt.Errorf("恢复 Codex 配置失败: %w", err)
		}
	}

	st.Connected = false
	if err := state.Save(statePath, st); err != nil {
		return err
	}
	if st.EdgeStartedByUs {
		stopEdge(st.EdgePID)
	}

	for _, d := range drift {
		fmt.Fprintf(stdout, "注意: %s\n", d)
	}
	fmt.Fprintln(stdout, "已恢复 Codex 配置。请重启 Codex，使原 provider 生效。")
	return nil
}
