package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const desktopMarker = "wails.json"

// runUI 在仓库的 desktop/ 目录执行 wails dev，前端热更新和桌面窗口一起启动。
// 只用于开发；打包后的程序直接运行 AIGate-agent.exe。
func runUI(stdout, stderr io.Writer) error {
	dir, err := findDesktopDir()
	if err != nil {
		return err
	}
	wails, err := findWails()
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "启动桌面客户端（开发模式）：%s\n", dir)
	cmd := exec.Command(wails, "dev")
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

// findDesktopDir 从当前目录向上查找 Wails 项目。支持在仓库根、cmd/agent 或 desktop/ 下运行。
func findDesktopDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if exists(filepath.Join(dir, desktopMarker)) {
			return dir, nil
		}
		candidate := filepath.Join(dir, "desktop")
		if exists(filepath.Join(candidate, desktopMarker)) {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("未找到 desktop/wails.json，请在 AIGate 仓库内运行")
		}
		dir = parent
	}
}

// findWails 优先使用 PATH 中的 wails，其次是 go install 的默认位置。
func findWails() (string, error) {
	if p, err := exec.LookPath("wails"); err == nil {
		return p, nil
	}

	name := "wails"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	gobin := filepath.Join(goPath(), "bin", name)
	if exists(gobin) {
		return gobin, nil
	}
	return "", errors.New("未找到 wails 命令，请先执行：go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1")
}

func goPath() string {
	if p := os.Getenv("GOPATH"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "go")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
