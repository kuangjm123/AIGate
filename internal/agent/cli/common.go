package cli

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

func defaultConfigPath() (string, error) {
	return config.DefaultPath()
}

func loadConfig() (config.Config, string, error) {
	path, err := defaultConfigPath()
	if err != nil {
		return config.Config{}, "", err
	}
	c, err := config.LoadOrNew(path)
	if err != nil {
		return config.Config{}, path, err
	}
	return c, path, nil
}

func ensureToken(c *config.Config) error {
	if c.LocalEdgeToken != "" {
		return nil
	}
	buf := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return err
	}
	c.LocalEdgeToken = base64.RawURLEncoding.EncodeToString(buf)
	return nil
}

func edgeAddr(c config.Config) string {
	return "127.0.0.1:" + strconv.Itoa(c.LocalEdgePort)
}

func edgeBaseURL(c config.Config) string {
	return "http://127.0.0.1:" + strconv.Itoa(c.LocalEdgePort) + "/v1"
}

func edgeHealthy(port int) bool {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

func waitHealthy(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if edgeHealthy(port) {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

// startEdge 在后台启动 agent proxy，返回 PID。
func startEdge(c config.Config, configPath string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	logPath := config.LogPath(configPath)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return 0, err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}

	cmd := exec.Command(exe, "proxy")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	detach(cmd)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	_ = logFile.Close()
	return pid, nil
}

func stopEdge(pid int) {
	if pid <= 0 {
		return
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = p.Kill()
}

func readAPIKey(in io.Reader, stderr io.Writer) (string, error) {
	if v := strings.TrimSpace(os.Getenv("AIGATE_PROVIDER_API_KEY")); v != "" {
		return v, nil
	}
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(stderr, "API Key（输入不回显）: ")
		key, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stderr)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(key)), nil
	}
	fmt.Fprint(stderr, "API Key: ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func printProviders(w io.Writer, c config.Config, keys keychain.Store) {
	if len(c.Providers) == 0 {
		fmt.Fprintln(w, "尚未配置供应商。")
		return
	}
	fmt.Fprintf(w, "%-14s %-26s %-20s %-8s %s\n", "ID", "BASE URL", "PROTOCOL", "KEY", "MODELS")
	for _, p := range c.Providers {
		key := "missing"
		if _, err := keys.Get(keychain.ProviderAccount(p.ID)); err == nil {
			key = "ok"
		}
		mark := ""
		if p.ID == c.ActiveProvider {
			mark = " *"
		}
		fmt.Fprintf(w, "%-14s %-26s %-20s %-8s %s%s\n", p.ID, p.BaseURL, p.Protocol, key, strings.Join(p.Models, ","), mark)
	}
}
