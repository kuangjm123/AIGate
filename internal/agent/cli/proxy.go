package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/kuangjm123/AIGate/internal/agent/adapters/codex"
	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/agent/edge"
	"github.com/kuangjm123/AIGate/internal/agent/state"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

func runProxy(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("proxy", flag.ContinueOnError)
	fs.SetOutput(stderr)
	keepOnExit := fs.Bool("keep-on-exit", false, "退出时不恢复 Codex 配置")
	if err := fs.Parse(args); err != nil {
		return err
	}

	c, configPath, err := loadConfig()
	if err != nil {
		return err
	}
	if err := ensureToken(&c); err != nil {
		return err
	}
	if err := config.Save(configPath, c); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	srv := edge.New(edgeAddr(c), configPath, keychain.OSStore{})
	srv.Logger = logger

	fmt.Fprintf(stdout, "Local Edge 监听 http://%s（供应商：%s）\n", edgeAddr(c), c.ActiveProvider)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe(ctx) }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	if !*keepOnExit && c.RestoreCodexOnExit() {
		if err := restoreCodexOnExit(configPath, stdout); err != nil {
			fmt.Fprintf(stderr, "恢复 Codex 配置失败: %v\n", err)
		}
	}
	return nil
}

func restoreCodexOnExit(configPath string, stdout io.Writer) error {
	st, err := state.Load(config.StatePath(configPath))
	if err != nil {
		return err
	}
	if !st.Connected || st.CodexPath == "" {
		return nil
	}
	drift, err := codex.Rollback(st.CodexPath, st)
	if err != nil {
		return err
	}
	st.Connected = false
	if err := state.Save(config.StatePath(configPath), st); err != nil {
		return err
	}
	for _, d := range drift {
		fmt.Fprintf(stdout, "注意: %s\n", d)
	}
	fmt.Fprintln(stdout, "Agent 退出，已恢复 Codex 配置。请重启 Codex 使原 provider 生效。")
	return nil
}
