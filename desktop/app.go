package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kuangjm123/AIGate/internal/agent/config"
	"github.com/kuangjm123/AIGate/internal/agent/hubclient"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

// App 是绑定到前端的对象。前端通过 Wails 生成的 wailsjs 绑定调用它的方法。
type App struct {
	mu          sync.Mutex
	client      *hubclient.Client
	session     *hubclient.Session
	restoreOnce sync.Once
	restoreErr  string
	keychain    keychain.Store
	edge        edgeRuntime
}

func NewApp() *App {
	return &App{keychain: keychain.OSStore{}}
}

// startup 是 Wails 的生命周期回调。上次退出时 Codex 仍处于接入状态的话，
// 这里把 Local Edge 拉起来，避免用户打开 Codex 时请求失败。
func (a *App) startup(context.Context) {
	a.startEdgeIfConnected()
}

// shutdown 在桌面进程退出时停止 Local Edge，并按配置恢复 Codex 接线。
func (a *App) shutdown(context.Context) {
	a.stopEdgeAndRestore()
}

// AgentState 描述本机 Agent 的状态，供界面顶部状态栏使用。
type AgentState struct {
	Configured     bool   `json:"configured"`
	Mode           string `json:"mode"`
	EdgeAddress    string `json:"edgeAddress"`
	ConfigPath     string `json:"configPath"`
	Running        bool   `json:"running"`
	ActiveProvider string `json:"activeProvider,omitempty"`
}

// SessionState 描述桌面客户端当前的登录状态。令牌只保存在 Go 进程和系统钥匙串中。
type SessionState struct {
	LoggedIn     bool            `json:"loggedIn"`
	User         *hubclient.User `json:"user,omitempty"`
	RestoreError string          `json:"restoreError,omitempty"`
}

// GetAgentState 读取 Agent 配置文件，并返回 Local Edge 是否正在运行。
func (a *App) GetAgentState() (AgentState, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return AgentState{}, err
	}

	state := AgentState{
		EdgeAddress: fmt.Sprintf("127.0.0.1:%d", config.DefaultLocalEdgePort),
		ConfigPath:  path,
		Running:     edgeHealthy(config.DefaultLocalEdgePort),
	}

	cfg, err := config.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return AgentState{}, err
	}

	state.Configured = true
	state.Mode = string(cfg.Mode)
	state.EdgeAddress = fmt.Sprintf("127.0.0.1:%d", cfg.LocalEdgePort)
	state.Running = edgeHealthy(cfg.LocalEdgePort)
	state.ActiveProvider = cfg.ActiveProvider
	return state, nil
}

// CurrentSession 返回登录状态。第一次调用会尝试用钥匙串里的 refresh token 恢复会话。
func (a *App) CurrentSession() SessionState {
	a.restoreOnce.Do(a.restore)

	a.mu.Lock()
	defer a.mu.Unlock()

	state := SessionState{RestoreError: a.restoreErr}
	if a.session != nil {
		user := a.session.User
		state.LoggedIn = true
		state.User = &user
	}
	return state
}

// Register 在 Hub 创建账号并登录。
func (a *App) Register(email, password, name string) (hubclient.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	session, err := a.clientFor().Register(ctx, email, password, name)
	if err != nil {
		return hubclient.User{}, err
	}
	a.persistSession(session)
	return session.User, nil
}

// Login 用邮箱和密码登录。
func (a *App) Login(email, password string) (hubclient.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	session, err := a.clientFor().Login(ctx, email, password)
	if err != nil {
		return hubclient.User{}, err
	}
	a.persistSession(session)
	return session.User, nil
}

// Logout 吊销服务端会话，删除钥匙串条目并清空内存。
func (a *App) Logout() {
	a.mu.Lock()
	session := a.session
	a.mu.Unlock()

	if session != nil && session.RefreshToken != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := a.clientFor().Logout(ctx, session.RefreshToken); err != nil {
			slog.Warn("通知 Hub 登出失败", "err", err)
		}
		cancel()
	}

	if err := a.keychain.Delete(keychainAccount(a.hubURL())); err != nil {
		slog.Warn("删除钥匙串条目失败", "err", err)
	}

	a.mu.Lock()
	a.session = nil
	a.restoreErr = ""
	a.mu.Unlock()
}

// persistSession 把 refresh token 写入钥匙串，并把会话保存在内存。
// 钥匙串不可用时仍然保留内存会话，但重启后需要重新登录。
func (a *App) persistSession(session hubclient.Session) {
	if err := a.keychain.Set(keychainAccount(a.hubURL()), session.RefreshToken); err != nil {
		slog.Warn("写入钥匙串失败，本次登录仅在内存中有效", "err", err)
	}

	a.mu.Lock()
	a.session = &session
	a.restoreErr = ""
	a.mu.Unlock()
}

// restore 用钥匙串里的 refresh token 恢复会话。
func (a *App) restore() {
	account := keychainAccount(a.hubURL())
	token, err := a.keychain.Get(account)
	if err != nil {
		if !errors.Is(err, keychain.ErrNotFound) {
			slog.Warn("读取钥匙串失败", "err", err)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	session, err := a.clientFor().Refresh(ctx, token)
	if err != nil {
		if isUnauthorized(err) {
			_ = a.keychain.Delete(account)
			return
		}
		slog.Warn("恢复会话失败", "err", err)
		a.mu.Lock()
		a.restoreErr = "无法连接 Hub，请稍后重试"
		a.mu.Unlock()
		return
	}

	a.persistSession(session)
}

func (a *App) clientFor() *hubclient.Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == nil {
		a.client = hubclient.New(a.hubURL())
	}
	return a.client
}

// hubURL 优先使用 HUB_URL，其次 Agent 配置里的 hubUrl，最后是本机默认地址。
func (a *App) hubURL() string {
	if v := os.Getenv("HUB_URL"); v != "" {
		return v
	}
	if path, err := config.DefaultPath(); err == nil {
		if cfg, err := config.Load(path); err == nil && cfg.HubURL != "" {
			return cfg.HubURL
		}
	}
	return "http://127.0.0.1:8080"
}

// keychainAccount 按 Hub 地址区分条目，切换 Hub 时不会误用另一台的令牌。
func keychainAccount(hubURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(hubURL, "/")))
	return "refresh:" + hex.EncodeToString(sum[:8])
}

func isUnauthorized(err error) bool {
	var apiErr *hubclient.APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized
}
