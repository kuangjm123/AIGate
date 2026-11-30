package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/kuangjm123/AIGate/internal/agent/adapters/codex"
	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/agent/edge"
	"github.com/kuangjm123/AIGate/internal/agent/state"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

var providerIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

type edgeRuntime struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	owned  bool
}

// ProviderView 是供应商列表展示用的脱敏数据，不包含 API Key。
type ProviderView struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	BaseURL  string   `json:"baseUrl"`
	Protocol string   `json:"protocol"`
	Models   []string `json:"models"`
	HasKey   bool     `json:"hasKey"`
	Active   bool     `json:"active"`
}

// AgentView 是一个本机编码 Agent 的检测与接入状态。
type AgentView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Detected   bool   `json:"detected"`
	ConfigPath string `json:"configPath"`
	Supported  bool   `json:"supported"`
	Protocol   string `json:"protocol,omitempty"`
	Connected  bool   `json:"connected"`
	ProviderID string `json:"providerId,omitempty"`
	Model      string `json:"model,omitempty"`
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
}

// EdgeState 是顶部状态栏使用的本地入口状态。
type EdgeState struct {
	Running        bool   `json:"running"`
	Address        string `json:"address"`
	ActiveProvider string `json:"activeProvider,omitempty"`
}

func (a *App) loadConfig() (config.Config, string, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return config.Config{}, "", err
	}
	c, err := config.LoadOrNew(path)
	if err != nil {
		return config.Config{}, path, err
	}
	return c, path, nil
}

func (a *App) saveConfig(c config.Config, path string) error {
	return config.Save(path, c)
}

func ensureToken(c *config.Config) error {
	if c.LocalEdgeToken != "" {
		return nil
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	c.LocalEdgeToken = token
	return nil
}

func edgeHealthy(port int) bool {
	client := &http.Client{Timeout: 600 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

func waitEdge(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if edgeHealthy(port) {
			return true
		}
		time.Sleep(120 * time.Millisecond)
	}
	return false
}

// ensureEdge 在当前桌面进程内启动 Local Edge；端口被外部进程占用时直接复用。
func (a *App) ensureEdge() error {
	a.edge.mu.Lock()
	defer a.edge.mu.Unlock()

	c, path, err := a.loadConfig()
	if err != nil {
		return err
	}
	if edgeHealthy(c.LocalEdgePort) {
		return nil
	}
	if err := ensureToken(&c); err != nil {
		return err
	}
	if err := a.saveConfig(c, path); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	srv := edge.New(fmt.Sprintf("127.0.0.1:%d", c.LocalEdgePort), path, a.keychain)
	srv.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	go func() {
		if err := srv.ListenAndServe(ctx); err != nil {
			slog.Warn("Local Edge 退出", "err", err)
		}
	}()
	if !waitEdge(c.LocalEdgePort, 5*time.Second) {
		cancel()
		return fmt.Errorf("Local Edge 未能在 127.0.0.1:%d 启动，请检查端口占用", c.LocalEdgePort)
	}
	a.edge.cancel = cancel
	a.edge.owned = true
	return nil
}

func (a *App) startEdgeIfConnected() {
	_, path, err := a.loadConfig()
	if err != nil {
		return
	}
	st, err := state.Load(config.StatePath(path))
	if err != nil || !st.Connected {
		return
	}
	if err := a.ensureEdge(); err != nil {
		slog.Warn("恢复 Local Edge 失败", "err", err)
	}
}

func (a *App) stopEdgeAndRestore() {
	a.edge.mu.Lock()
	cancel := a.edge.cancel
	owned := a.edge.owned
	a.edge.cancel = nil
	a.edge.owned = false
	a.edge.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if !owned {
		return
	}
	c, path, err := a.loadConfig()
	if err != nil || !c.RestoreCodexOnExit() {
		return
	}
	if err := restoreCodex(path); err != nil {
		slog.Warn("退出时恢复 Codex 配置失败", "err", err)
	}
}

func restoreCodex(configPath string) error {
	st, err := state.Load(config.StatePath(configPath))
	if err != nil {
		return err
	}
	if !st.Connected || st.CodexPath == "" {
		return nil
	}
	if _, err := codex.Rollback(st.CodexPath, st); err != nil {
		return err
	}
	st.Connected = false
	return state.Save(config.StatePath(configPath), st)
}

// ListProviders 返回脱敏后的供应商列表。
func (a *App) ListProviders() ([]ProviderView, error) {
	c, _, err := a.loadConfig()
	if err != nil {
		return nil, err
	}
	keys := a.keychain
	out := make([]ProviderView, 0, len(c.Providers))
	for _, p := range c.Providers {
		_, keyErr := keys.Get(keychain.ProviderAccount(p.ID))
		out = append(out, ProviderView{
			ID:       p.ID,
			Name:     p.Name,
			BaseURL:  p.BaseURL,
			Protocol: string(p.Protocol),
			Models:   p.Models,
			HasKey:   keyErr == nil,
			Active:   p.ID == c.ActiveProvider,
		})
	}
	return out, nil
}

// SaveProvider 新增或修改供应商；apiKey 为空表示保留钥匙串里的旧值。
func (a *App) SaveProvider(id, name, baseURL, protocol string, models []string, apiKey string) error {
	id = strings.TrimSpace(id)
	if !providerIDPattern.MatchString(id) {
		return fmt.Errorf("供应商 ID 只能包含小写字母、数字和连字符")
	}
	if strings.TrimSpace(baseURL) == "" {
		return fmt.Errorf("Base URL 不能为空")
	}
	if !config.Protocol(protocol).Valid() {
		return fmt.Errorf("不支持的协议 %q", protocol)
	}
	cleanModels := make([]string, 0, len(models))
	for _, m := range models {
		if m = strings.TrimSpace(m); m != "" {
			cleanModels = append(cleanModels, m)
		}
	}
	if len(cleanModels) == 0 {
		return fmt.Errorf("至少填写一个模型")
	}

	c, path, err := a.loadConfig()
	if err != nil {
		return err
	}
	_, existed := c.Provider(id)
	if !existed && strings.TrimSpace(apiKey) == "" {
		return fmt.Errorf("新供应商必须填写 API Key")
	}

	p := config.Provider{
		ID:       id,
		Name:     strings.TrimSpace(name),
		BaseURL:  config.NormalizeBaseURL(baseURL),
		Protocol: config.Protocol(protocol),
		Models:   cleanModels,
	}
	if p.Name == "" {
		p.Name = id
	}
	if err := c.UpsertProvider(p); err != nil {
		return err
	}
	if c.ActiveProvider == "" {
		c.ActiveProvider = id
	}
	if err := a.saveConfig(c, path); err != nil {
		return err
	}
	if strings.TrimSpace(apiKey) != "" {
		if err := a.keychain.Set(keychain.ProviderAccount(id), strings.TrimSpace(apiKey)); err != nil {
			return fmt.Errorf("写入系统钥匙串失败: %w", err)
		}
	}
	return nil
}

// DeleteProvider 删除供应商；正在被接入的 Agent 使用时拒绝删除。
func (a *App) DeleteProvider(id string) error {
	c, path, err := a.loadConfig()
	if err != nil {
		return err
	}
	st, err := state.Load(config.StatePath(path))
	if err != nil {
		return err
	}
	if st.Connected && (st.ProviderID == id || st.ProviderID == "") {
		return fmt.Errorf("供应商 %s 正在被 Codex 使用，请先断开 Codex", id)
	}
	if !c.RemoveProvider(id) {
		return fmt.Errorf("供应商 %s 不存在", id)
	}
	if err := a.saveConfig(c, path); err != nil {
		return err
	}
	if err := a.keychain.Delete(keychain.ProviderAccount(id)); err != nil {
		return fmt.Errorf("删除钥匙串条目失败: %w", err)
	}
	return nil
}

// ListAgents 返回本机检测到的编码 Agent 及其接入状态。
func (a *App) ListAgents() ([]AgentView, error) {
	c, path, err := a.loadConfig()
	if err != nil {
		return nil, err
	}
	st, err := state.Load(config.StatePath(path))
	if err != nil {
		return nil, err
	}

	agents := make([]AgentView, 0, 2)

	codexHome, _ := codex.Home()
	codexConfig := filepath.Join(codexHome, "config.toml")
	installed, _, _ := codex.Detect()
	cv := AgentView{
		ID:         "codex",
		Name:       "Codex",
		Detected:   installed,
		ConfigPath: codexConfig,
		Supported:  true,
		Protocol:   string(config.ProtocolOpenAIResponses),
	}
	switch {
	case !installed:
		cv.Status = "not_installed"
		cv.Message = "没有检测到 ~/.codex 配置目录"
	case st.Connected && st.CodexPath == codexConfig:
		cv.Connected = true
		cv.ProviderID = st.ProviderID
		cv.Model = st.Model
		cv.Status = "connected"
		if err := codex.Verify(codexConfig, st.Model, edgeBaseURL(c), c.LocalEdgeToken); err != nil {
			cv.Status = "drift"
			cv.Message = err.Error()
		}
	default:
		cv.Status = "ready"
	}
	agents = append(agents, cv)

	claudeHome := ""
	if home, err := os.UserHomeDir(); err == nil {
		claudeHome = filepath.Join(home, ".claude")
	}
	claudeDetected := false
	if claudeHome != "" {
		if _, err := os.Stat(claudeHome); err == nil {
			claudeDetected = true
		}
	}
	agents = append(agents, AgentView{
		ID:         "claude-code",
		Name:       "Claude Code",
		Detected:   claudeDetected,
		ConfigPath: filepath.Join(claudeHome, "settings.json"),
		Supported:  false,
		Protocol:   string(config.ProtocolAnthropic),
		Status:     "unsupported",
		Message:    "当前版本只支持 Codex；Claude Code 适配器尚未实现",
	})

	return agents, nil
}

// ConnectAgent 把一个本地 Agent 接到当前供应商（目前只支持 Codex）。
func (a *App) ConnectAgent(agentID, providerID, model string) error {
	if agentID != "codex" {
		return fmt.Errorf("暂不支持接入 %s", agentID)
	}

	c, configPath, err := a.loadConfig()
	if err != nil {
		return err
	}

	allProviders := providerID == ""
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
		providerID = scope[0].ID
	} else {
		provider, ok := c.Provider(providerID)
		if !ok {
			return fmt.Errorf("供应商 %s 不存在", providerID)
		}
		if provider.Protocol != config.ProtocolOpenAIResponses {
			return fmt.Errorf("Codex 只支持 Responses 协议，当前供应商是 %s", provider.Protocol)
		}
		scope = []config.Provider{provider}
	}

	models := make([]string, 0)
	for _, p := range scope {
		models = append(models, p.ModelSlugs()...)
	}
	if len(models) == 0 {
		return fmt.Errorf("供应商没有配置模型")
	}
	if strings.TrimSpace(model) == "" {
		model = models[0]
	} else if !strings.Contains(model, "/") {
		prefixed := scope[0].ID + "/" + model
		if !contains(models, prefixed) {
			return fmt.Errorf("模型 %s 不在供应商模型列表中", model)
		}
		model = prefixed
	}
	if !contains(models, model) {
		return fmt.Errorf("模型 %s 不在当前供应商模型列表中", model)
	}

	for _, p := range scope {
		if _, err := a.keychain.Get(keychain.ProviderAccount(p.ID)); err != nil {
			return fmt.Errorf("供应商 %s 的 API Key 不在系统钥匙串", p.ID)
		}
	}

	if err := ensureToken(&c); err != nil {
		return err
	}
	c.ActiveProvider = scope[0].ID
	if err := a.saveConfig(c, configPath); err != nil {
		return err
	}
	if err := a.ensureEdge(); err != nil {
		return err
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
			return fmt.Errorf("备份 Codex 配置失败: %w", err)
		}
	}

	result, err := codex.Apply(codexPath, codex.Wiring{
		Model:       model,
		EdgeBaseURL: edgeBaseURL(c),
		Token:       c.LocalEdgeToken,
		Models:      models,
	})
	if err != nil {
		return fmt.Errorf("写入 Codex 配置失败: %w", err)
	}
	if !fresh && st.CatalogOwned {
		result.CatalogOwned = true
	}
	if err := codex.Verify(codexPath, model, edgeBaseURL(c), c.LocalEdgeToken); err != nil {
		_, _ = codex.Rollback(codexPath, rollbackState(codexPath, result))
		return fmt.Errorf("校验 Codex 配置失败: %w", err)
	}

	if fresh {
		st = state.Codex{
			CodexPath:  codexPath,
			BackupPath: backup,
			Previous:   result.Previous,
		}
	}
	st.Connected = true
	if allProviders {
		st.ProviderID = ""
	} else {
		st.ProviderID = scope[0].ID
	}
	st.Model = model
	st.ConfigHash = result.ConfigHash
	st.CatalogPath = result.CatalogPath
	st.CatalogHash = result.CatalogHash
	st.CatalogOwned = result.CatalogOwned
	st.Applied = result.Applied
	st.EdgePID = 0
	st.EdgeStartedByUs = false
	if err := state.Save(statePath, st); err != nil {
		_, _ = codex.Rollback(codexPath, rollbackState(codexPath, result))
		return fmt.Errorf("保存 Agent 状态失败: %w", err)
	}
	return nil
}

// DisconnectAgent 恢复接入前的配置；Local Edge 继续运行，方便再次接入。
func (a *App) DisconnectAgent(agentID string) error {
	if agentID != "codex" {
		return fmt.Errorf("暂不支持断开 %s", agentID)
	}
	_, configPath, err := a.loadConfig()
	if err != nil {
		return err
	}
	statePath := config.StatePath(configPath)
	st, err := state.Load(statePath)
	if err != nil {
		return err
	}
	if !st.Connected {
		return nil
	}
	if st.CodexPath != "" {
		if _, err := codex.Rollback(st.CodexPath, st); err != nil {
			return fmt.Errorf("恢复 Codex 配置失败: %w", err)
		}
	}
	st.Connected = false
	return state.Save(statePath, st)
}

// GetEdgeState 返回 Local Edge 是否在运行。
func (a *App) GetEdgeState() (EdgeState, error) {
	c, _, err := a.loadConfig()
	if err != nil {
		return EdgeState{}, err
	}
	return EdgeState{
		Running:        edgeHealthy(c.LocalEdgePort),
		Address:        fmt.Sprintf("127.0.0.1:%d", c.LocalEdgePort),
		ActiveProvider: c.ActiveProvider,
	}, nil
}

func edgeBaseURL(c config.Config) string {
	return fmt.Sprintf("http://127.0.0.1:%d/v1", c.LocalEdgePort)
}

func rollbackState(path string, result codex.Result) state.Codex {
	return state.Codex{
		CodexPath:    path,
		Previous:     result.Previous,
		Applied:      result.Applied,
		CatalogPath:  result.CatalogPath,
		CatalogHash:  result.CatalogHash,
		CatalogOwned: result.CatalogOwned,
	}
}

func contains(list []string, item string) bool {
	for _, v := range list {
		if v == item {
			return true
		}
	}
	return false
}

func randomToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
