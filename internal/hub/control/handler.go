// Package control 是 Hub 控制面的 HTTP 入口（DESIGN.md §9.2、§9.3）。
// 控制面与数据面路由互不共享；模型调用端点不在此暴露。
package control

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/kuangjm123/AIGate/internal/hub/consoleauth"
	"github.com/kuangjm123/AIGate/internal/hub/identity"
	"github.com/kuangjm123/AIGate/internal/hub/tenant"
	"github.com/kuangjm123/AIGate/internal/platform/httpx"
)

const maxBodyBytes = 64 << 10

type Deps struct {
	Identity      *identity.Service
	Console       *consoleauth.Service
	Tenant        *tenant.Service
	ConsoleOrigin string
	SecureCookies bool
	ConsoleUI     http.Handler
}

type handler struct {
	identity      *identity.Service
	console       *consoleauth.Service
	tenant        *tenant.Service
	consoleOrigin string
	secureCookies bool
	consoleUI     http.Handler
}

func NewHandler(deps Deps) http.Handler {
	h := &handler{
		identity:      deps.Identity,
		console:       deps.Console,
		tenant:        deps.Tenant,
		consoleOrigin: strings.TrimRight(deps.ConsoleOrigin, "/"),
		secureCookies: deps.SecureCookies,
		consoleUI:     deps.ConsoleUI,
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.Healthz())
	mux.Handle("POST /api/v1/auth/register", http.HandlerFunc(h.register))
	mux.Handle("POST /api/v1/auth/login", http.HandlerFunc(h.login))
	mux.Handle("POST /api/v1/auth/refresh", http.HandlerFunc(h.refresh))
	mux.Handle("POST /api/v1/auth/logout", http.HandlerFunc(h.logout))
	mux.Handle("GET /api/v1/auth/me", http.HandlerFunc(h.me))

	mux.Handle("POST /api/v1/console/auth/register", http.HandlerFunc(h.consoleRegister))
	mux.Handle("POST /api/v1/console/auth/login", http.HandlerFunc(h.consoleLogin))
	mux.Handle("POST /api/v1/console/auth/logout", http.HandlerFunc(h.consoleLogout))
	mux.Handle("GET /api/v1/console/me", http.HandlerFunc(h.consoleMe))

	mux.Handle("GET /api/v1/tenants", http.HandlerFunc(h.withConsole(h.listTenants)))
	mux.Handle("POST /api/v1/tenants", http.HandlerFunc(h.withConsole(h.createTenant)))
	mux.Handle("PATCH /api/v1/tenants/{id}", http.HandlerFunc(h.withConsole(h.updateTenant)))
	mux.Handle("GET /api/v1/tenants/{id}/members", http.HandlerFunc(h.withConsole(h.listMembers)))
	mux.Handle("POST /api/v1/tenants/{id}/members", http.HandlerFunc(h.withConsole(h.addMember)))
	mux.Handle("PATCH /api/v1/tenants/{id}/members/{userId}", http.HandlerFunc(h.withConsole(h.updateMemberRole)))
	mux.Handle("DELETE /api/v1/tenants/{id}/members/{userId}", http.HandlerFunc(h.withConsole(h.removeMember)))
	mux.Handle("GET /api/v1/tenants/{id}/invitations", http.HandlerFunc(h.withConsole(h.listInvitations)))
	mux.Handle("DELETE /api/v1/tenants/{id}/invitations/{invitationId}", http.HandlerFunc(h.withConsole(h.revokeInvitation)))
	mux.Handle("POST /api/v1/invitations/{token}/accept", http.HandlerFunc(h.withConsole(h.acceptInvitation)))

	mux.Handle("/api/v1/", httpx.NotImplemented())
	mux.Handle("/agent/v1/", httpx.NotImplemented())

	// 控制台静态文件兜底；API 路由比 "/" 更具体，会优先匹配。
	if h.consoleUI != nil {
		mux.Handle("/", h.consoleUI)
	}
	return mux
}

func (h *handler) register(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}

	session, err := h.identity.Register(r.Context(), identity.RegisterInput{
		Email:    req.Email,
		Password: req.Password,
		Name:     req.Name,
	})
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, session)
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}

	session, err := h.identity.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

func (h *handler) refresh(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	var req struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}

	session, err := h.identity.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	var req struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}

	if err := h.identity.Logout(r.Context(), req.RefreshToken); err != nil {
		writeAuthError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) me(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	user, err := h.identity.Me(r.Context(), bearerToken(r))
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (h *handler) requireService(w http.ResponseWriter) bool {
	if h.identity == nil {
		httpx.WriteError(w, http.StatusNotImplemented, httpx.CodeNotImplemented, "认证服务未配置", false)
		return false
	}
	return true
}

func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrEmailTaken):
		httpx.WriteError(w, http.StatusConflict, httpx.CodeEmailTaken, "该邮箱已注册", false)
	case errors.Is(err, identity.ErrWeakPassword):
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeWeakPassword, "密码至少 12 个字符", false)
	case errors.Is(err, identity.ErrInvalidEmail):
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "邮箱格式不正确", false)
	case errors.Is(err, identity.ErrInvalidName):
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请填写姓名", false)
	case errors.Is(err, identity.ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, httpx.CodeInvalidCredentials, "邮箱或密码不正确", false)
	case errors.Is(err, identity.ErrInvalidAccessToken):
		httpx.WriteError(w, http.StatusUnauthorized, httpx.CodeInvalidToken, "登录状态已失效", false)
	case errors.Is(err, identity.ErrInvalidRefreshToken):
		httpx.WriteError(w, http.StatusUnauthorized, httpx.CodeInvalidRefreshToken, "登录状态已失效，请重新登录", false)
	default:
		slog.Error("认证请求失败", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, httpx.CodeInternal, "服务暂时不可用", true)
	}
}

func bearerToken(r *http.Request) string {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("请求体包含多余内容")
	}
	return nil
}
