package cli

import (
	"errors"
	"fmt"
	"io"
)

// Version 由构建时通过 -ldflags 注入。
var Version = "dev"

var ErrNotImplemented = errors.New("尚未实现")

type command struct {
	name    string
	summary string
	run     func(args []string, stdout, stderr io.Writer) error
}

var commands = []command{
	{"pair", "浏览器配对，将本机绑定到 Hub 租户（Team 模式）", notImplemented},
	{"status", "查看 Agent、Local Edge 和 Codex 接线状态", runStatus},
	{"doctor", "检查配置、端口、凭据和版本", notImplemented},
	{"agents", "发现本机编码 Agent", notImplemented},
	{"provider", "管理本机供应商和 API Key", runProvider},
	{"connect", "接入指定 Agent（当前支持 codex）", runConnect},
	{"disconnect", "恢复指定 Agent 接入前的配置", runDisconnect},
	{"proxy", "前台运行 Local Edge", runProxy},
	{"apply", "应用最新 profile", notImplemented},
	{"rollback", "回滚最近一次应用", notImplemented},
	{"update", "签名更新", notImplemented},
	{"logout", "解除本机与 Hub 的绑定", notImplemented},
}

// Run 执行 agent 子命令，返回进程退出码。
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}

	switch args[0] {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "version", "--version":
		fmt.Fprintf(stdout, "agent %s\n", Version)
		return 0
	case "ui":
		if err := runUI(stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "agent ui: %v\n", err)
			return 1
		}
		return 0
	}

	cmd, ok := find(args[0])
	if !ok {
		fmt.Fprintf(stderr, "未知命令 %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}

	if err := cmd.run(args[1:], stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "agent %s: %v\n", cmd.name, err)
		return 1
	}
	return 0
}

func find(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "用法: agent <命令> [参数]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "命令:")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-12s %s\n", c.name, c.summary)
	}
	fmt.Fprintf(w, "  %-12s %s\n", "ui", "启动桌面客户端（开发模式，前后端一起，需要 wails）")
	fmt.Fprintf(w, "  %-12s %s\n", "version", "打印版本号")
}

func notImplemented(_ []string, _, _ io.Writer) error {
	return ErrNotImplemented
}
