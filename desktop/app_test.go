package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kuangjm123/AIGate/internal/agent/hubclient"
	"github.com/kuangjm123/AIGate/internal/platform/keychain"
)

type fakeKeychain struct {
	items map[string]string
}

func newFakeKeychain() *fakeKeychain {
	return &fakeKeychain{items: map[string]string{}}
}

func (f *fakeKeychain) Set(account, secret string) error {
	f.items[account] = secret
	return nil
}

func (f *fakeKeychain) Get(account string) (string, error) {
	secret, ok := f.items[account]
	if !ok {
		return "", keychain.ErrNotFound
	}
	return secret, nil
}

func (f *fakeKeychain) Delete(account string) error {
	delete(f.items, account)
	return nil
}

type fakeHub struct {
	server      *httptest.Server
	logoutCalls atomic.Int32
}

func newFakeHub(t *testing.T) *fakeHub {
	t.Helper()
	hub := &fakeHub{}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/register", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email string `json:"email"`
			Name  string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeSession(t, w, http.StatusCreated, req.Email, req.Name, "access-1", "refresh-1")
	})
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Password != "a-long-enough-password" {
			writeAPIFailure(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码不正确")
			return
		}
		writeSession(t, w, http.StatusOK, req.Email, "张三", "access-1", "refresh-1")
	})
	mux.HandleFunc("POST /api/v1/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RefreshToken string `json:"refreshToken"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.RefreshToken != "refresh-1" {
			writeAPIFailure(w, http.StatusUnauthorized, "invalid_refresh_token", "登录状态已失效")
			return
		}
		writeSession(t, w, http.StatusOK, "a@b.com", "张三", "access-2", "refresh-2")
	})
	mux.HandleFunc("POST /api/v1/auth/logout", func(w http.ResponseWriter, _ *http.Request) {
		hub.logoutCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})

	hub.server = httptest.NewServer(mux)
	t.Cleanup(hub.server.Close)
	return hub
}

func writeSession(t *testing.T, w http.ResponseWriter, status int, email, name, access, refresh string) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(hubclient.Session{
		User: hubclient.User{
			ID:            "usr_1",
			Email:         email,
			Name:          name,
			EmailVerified: true,
		},
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresAt:    time.Now().Add(15 * time.Minute),
	})
}

func writeAPIFailure(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{"code": code, "message": message},
	})
}

func newTestApp(t *testing.T, hub *fakeHub) (*App, *fakeKeychain) {
	t.Helper()
	app := NewApp()
	kc := newFakeKeychain()
	app.keychain = kc
	app.client = hubclient.New(hub.server.URL)
	t.Setenv("HUB_URL", hub.server.URL)
	return app, kc
}

func TestRegisterAndLogout(t *testing.T) {
	hub := newFakeHub(t)
	app, kc := newTestApp(t, hub)

	user, err := app.Register("a@b.com", "a-long-enough-password", "张三")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if user.Email != "a@b.com" || user.Name != "张三" {
		t.Fatalf("user = %+v", user)
	}
	if len(kc.items) != 1 {
		t.Fatalf("钥匙串条目 = %d, want 1", len(kc.items))
	}

	session := app.CurrentSession()
	if !session.LoggedIn || session.User == nil || session.User.Email != "a@b.com" {
		t.Fatalf("session = %+v", session)
	}

	app.Logout()
	if hub.logoutCalls.Load() != 1 {
		t.Fatalf("Hub logout 调用次数 = %d", hub.logoutCalls.Load())
	}
	if len(kc.items) != 0 {
		t.Fatal("登出后钥匙串没有清空")
	}
	if app.CurrentSession().LoggedIn {
		t.Fatal("登出后仍是登录状态")
	}
}

func TestCurrentSessionRestoresFromKeychain(t *testing.T) {
	hub := newFakeHub(t)
	app, kc := newTestApp(t, hub)
	kc.items[keychainAccount(hub.server.URL)] = "refresh-1"

	session := app.CurrentSession()
	if !session.LoggedIn || session.User == nil {
		t.Fatalf("session = %+v", session)
	}
	if got := kc.items[keychainAccount(hub.server.URL)]; got != "refresh-2" {
		t.Fatalf("钥匙串 = %q, want 轮换后的 refresh-2", got)
	}
}

func TestRestoreClearsRejectedToken(t *testing.T) {
	hub := newFakeHub(t)
	app, kc := newTestApp(t, hub)
	kc.items[keychainAccount(hub.server.URL)] = "stale-token"

	session := app.CurrentSession()
	if session.LoggedIn {
		t.Fatal("失效令牌不应恢复登录")
	}
	if len(kc.items) != 0 {
		t.Fatal("401 后应删除钥匙串条目")
	}
}

func TestRestoreKeepsTokenOnNetworkError(t *testing.T) {
	hub := newFakeHub(t)
	app, kc := newTestApp(t, hub)
	kc.items[keychainAccount(hub.server.URL)] = "refresh-1"
	hub.server.Close()

	session := app.CurrentSession()
	if session.LoggedIn {
		t.Fatal("Hub 不可达时不应登录")
	}
	if session.RestoreError == "" {
		t.Fatal("应提示无法连接 Hub")
	}
	if len(kc.items) != 1 {
		t.Fatal("网络错误时不应删除钥匙串条目")
	}
}

func TestLoginFailureKeepsLoggedOut(t *testing.T) {
	hub := newFakeHub(t)
	app, kc := newTestApp(t, hub)

	if _, err := app.Login("a@b.com", "wrong-password-value"); err == nil {
		t.Fatal("错误密码应返回错误")
	}
	if app.CurrentSession().LoggedIn {
		t.Fatal("登录失败后不应处于登录状态")
	}
	if len(kc.items) != 0 {
		t.Fatal("登录失败不应写入钥匙串")
	}
}

func TestKeychainAccountDependsOnHubURL(t *testing.T) {
	a := keychainAccount("https://hub.example.com/")
	b := keychainAccount("https://hub.example.com")
	c := keychainAccount("https://other.example.com")
	if a != b {
		t.Fatal("末尾斜杠不应影响账号名")
	}
	if a == c {
		t.Fatal("不同 Hub 应使用不同账号名")
	}
}
