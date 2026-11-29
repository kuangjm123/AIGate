package control

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/kuangjm123/AIGate/internal/hub/consoleauth"
	"github.com/kuangjm123/AIGate/internal/hub/identity"
	"github.com/kuangjm123/AIGate/internal/hub/tenant"
	"github.com/kuangjm123/AIGate/internal/platform/httpx"
)

const consoleCookieName = "tg_session"

type consoleHandlerFunc func(http.ResponseWriter, *http.Request, identity.User)

func (h *handler) requireConsole(w http.ResponseWriter) bool {
	if h.console == nil || h.tenant == nil {
		httpx.WriteError(w, http.StatusNotImplemented, httpx.CodeNotImplemented, "控制台服务未配置", false)
		return false
	}
	return true
}

// withConsole 校验 Cookie 会话和请求来源，再把用户传给处理函数。
func (h *handler) withConsole(next consoleHandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.requireConsole(w) {
			return
		}
		if !h.checkOrigin(w, r) {
			return
		}
		user, err := h.consoleUser(r)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, httpx.CodeInvalidToken, "登录状态已失效，请重新登录", false)
			return
		}
		next(w, r, user)
	}
}

func (h *handler) consoleUser(r *http.Request) (identity.User, error) {
	cookie, err := r.Cookie(consoleCookieName)
	if err != nil {
		return identity.User{}, consoleauth.ErrSessionInvalid
	}
	return h.console.Authenticate(r.Context(), cookie.Value)
}

// checkOrigin 拒绝跨站写请求。GET 不检查；没有 Origin 的请求（CLI、测试）放行。
func (h *handler) checkOrigin(w http.ResponseWriter, r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}

	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if h.originAllowed(r, origin) {
		return true
	}
	slog.Warn("拒绝跨站写请求", "origin", origin, "host", r.Host, "configured", h.consoleOrigin)
	httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "请求来源不被允许", false)
	return false
}

// originAllowed 接受显式配置的控制台来源，以及和当前请求同源的来源。
// 同源判断支持反向代理的 X-Forwarded-Proto / X-Forwarded-Host。
func (h *handler) originAllowed(r *http.Request, origin string) bool {
	origin = strings.TrimRight(origin, "/")
	if h.consoleOrigin != "" && strings.EqualFold(origin, h.consoleOrigin) {
		return true
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := firstHeaderValue(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	}

	host := r.Host
	if forwarded := firstHeaderValue(r.Header.Get("X-Forwarded-Host")); forwarded != "" {
		host = forwarded
	}
	return strings.EqualFold(origin, scheme+"://"+host)
}

func firstHeaderValue(value string) string {
	if i := strings.IndexByte(value, ','); i >= 0 {
		value = value[:i]
	}
	return strings.TrimSpace(value)
}

func (h *handler) setConsoleCookie(w http.ResponseWriter, token consoleauth.Token) {
	maxAge := int(time.Until(token.ExpiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     consoleCookieName,
		Value:    token.Value,
		Path:     "/",
		Expires:  token.ExpiresAt,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *handler) clearConsoleCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     consoleCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *handler) consoleRegister(w http.ResponseWriter, r *http.Request) {
	if !h.requireConsole(w) || !h.checkOrigin(w, r) {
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

	user, token, err := h.console.Register(r.Context(), identity.RegisterInput{
		Email:    req.Email,
		Password: req.Password,
		Name:     req.Name,
	})
	if err != nil {
		writeAuthError(w, err)
		return
	}
	h.setConsoleCookie(w, token)
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (h *handler) consoleLogin(w http.ResponseWriter, r *http.Request) {
	if !h.requireConsole(w) || !h.checkOrigin(w, r) {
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

	user, token, err := h.console.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	h.setConsoleCookie(w, token)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (h *handler) consoleLogout(w http.ResponseWriter, r *http.Request) {
	if !h.requireConsole(w) || !h.checkOrigin(w, r) {
		return
	}

	if cookie, err := r.Cookie(consoleCookieName); err == nil {
		if err := h.console.Logout(r.Context(), cookie.Value); err != nil {
			writeTenantError(w, err)
			return
		}
	}
	h.clearConsoleCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) consoleMe(w http.ResponseWriter, r *http.Request) {
	if !h.requireConsole(w) {
		return
	}

	user, err := h.consoleUser(r)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, httpx.CodeInvalidToken, "登录状态已失效，请重新登录", false)
		return
	}

	memberships, err := h.tenant.ListForUser(r.Context(), user.ID)
	if err != nil {
		writeTenantError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user":        user,
		"memberships": memberships,
	})
}

func (h *handler) listTenants(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenants, err := h.tenant.ListForUser(r.Context(), user.ID)
	if err != nil {
		writeTenantError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

func (h *handler) createTenant(w http.ResponseWriter, r *http.Request, user identity.User) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}

	created, err := h.tenant.Create(r.Context(), req.Name, user.ID)
	if err != nil {
		writeTenantError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"tenant": created})
}

func (h *handler) updateTenant(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenantID := r.PathValue("id")
	if _, ok := h.requireRole(w, r, tenantID, user, tenant.Role.CanManageTenant); !ok {
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}
	if err := h.tenant.UpdateName(r.Context(), tenantID, req.Name); err != nil {
		writeTenantError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listMembers(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenantID := r.PathValue("id")
	if _, ok := h.requireRole(w, r, tenantID, user, nil); !ok {
		return
	}

	members, err := h.tenant.ListMembers(r.Context(), tenantID)
	if err != nil {
		writeTenantError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (h *handler) addMember(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenantID := r.PathValue("id")
	actorRole, ok := h.requireRole(w, r, tenantID, user, tenant.Role.CanManageMembers)
	if !ok {
		return
	}

	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}

	role, err := tenant.ParseRole(req.Role)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "角色不正确", false)
		return
	}
	if role.IsOwner() && !actorRole.IsOwner() {
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "只有 Owner 可以授予 Owner 角色", false)
		return
	}

	result, err := h.tenant.AddMember(r.Context(), tenantID, req.Email, role, actorRole)
	if err != nil {
		writeTenantError(w, err)
		return
	}

	link := ""
	if result.Kind == tenant.AddKindInvitation {
		link = h.consoleOrigin + "/invite/" + result.Token
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"kind":       result.Kind,
		"member":     result.Member,
		"invitation": result.Invitation,
		"link":       link,
	})
}

func (h *handler) updateMemberRole(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenantID := r.PathValue("id")
	actorRole, ok := h.requireRole(w, r, tenantID, user, tenant.Role.CanManageMembers)
	if !ok {
		return
	}

	targetID := r.PathValue("userId")
	targetRole, err := h.tenant.Membership(r.Context(), tenantID, targetID)
	if err != nil {
		writeTenantError(w, err)
		return
	}
	if targetRole.IsOwner() && !actorRole.IsOwner() {
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "只有 Owner 可以修改 Owner", false)
		return
	}

	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "请求体格式不正确", false)
		return
	}
	role, err := tenant.ParseRole(req.Role)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "角色不正确", false)
		return
	}
	if role.IsOwner() && !actorRole.IsOwner() {
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "只有 Owner 可以授予 Owner 角色", false)
		return
	}

	if err := h.tenant.UpdateRole(r.Context(), tenantID, targetID, role); err != nil {
		writeTenantError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) removeMember(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenantID := r.PathValue("id")
	actorRole, ok := h.requireRole(w, r, tenantID, user, tenant.Role.CanManageMembers)
	if !ok {
		return
	}

	targetID := r.PathValue("userId")
	targetRole, err := h.tenant.Membership(r.Context(), tenantID, targetID)
	if err != nil {
		writeTenantError(w, err)
		return
	}
	if targetRole.IsOwner() && !actorRole.IsOwner() {
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "只有 Owner 可以移除 Owner", false)
		return
	}

	if err := h.tenant.RemoveMember(r.Context(), tenantID, targetID); err != nil {
		writeTenantError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listInvitations(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenantID := r.PathValue("id")
	if _, ok := h.requireRole(w, r, tenantID, user, nil); !ok {
		return
	}

	invitations, err := h.tenant.ListInvitations(r.Context(), tenantID)
	if err != nil {
		writeTenantError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"invitations": invitations})
}

func (h *handler) revokeInvitation(w http.ResponseWriter, r *http.Request, user identity.User) {
	tenantID := r.PathValue("id")
	if _, ok := h.requireRole(w, r, tenantID, user, tenant.Role.CanManageMembers); !ok {
		return
	}

	if err := h.tenant.RevokeInvitation(r.Context(), tenantID, r.PathValue("invitationId")); err != nil {
		writeTenantError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) acceptInvitation(w http.ResponseWriter, r *http.Request, user identity.User) {
	accepted, err := h.tenant.AcceptInvitation(r.Context(), r.PathValue("token"), user)
	if err != nil {
		writeTenantError(w, err)
		return
	}

	if role, err := h.tenant.Membership(r.Context(), accepted.ID, user.ID); err == nil {
		accepted.Role = role
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tenant": accepted})
}

// requireRole 校验调用者属于该租户且角色允许进入控制台。
// allow 为 nil 表示只要求控制台角色。
func (h *handler) requireRole(w http.ResponseWriter, r *http.Request, tenantID string, user identity.User, allow func(tenant.Role) bool) (tenant.Role, bool) {
	role, err := h.tenant.Membership(r.Context(), tenantID, user.ID)
	if err != nil {
		writeTenantError(w, err)
		return "", false
	}
	if !role.ConsoleAllowed() {
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeConsoleForbidden, "普通成员请使用 Agent 客户端", false)
		return "", false
	}
	if allow != nil && !allow(role) {
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "没有执行该操作的权限", false)
		return "", false
	}
	return role, true
}

func writeTenantError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, tenant.ErrTenantNotFound), errors.Is(err, tenant.ErrMemberNotFound):
		httpx.WriteError(w, http.StatusNotFound, httpx.CodeNotFound, "资源不存在", false)
	case errors.Is(err, tenant.ErrNotMember):
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "不属于该工作区", false)
	case errors.Is(err, tenant.ErrLastOwner):
		httpx.WriteError(w, http.StatusConflict, httpx.CodeLastOwner, "不能移除或降级最后一个 Owner", false)
	case errors.Is(err, tenant.ErrInvitationInvalid):
		httpx.WriteError(w, http.StatusGone, httpx.CodeInvitationInvalid, "邀请链接无效或已过期", false)
	case errors.Is(err, tenant.ErrEmailMismatch):
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeForbidden, "请使用邀请邮箱对应的账号登录", false)
	case errors.Is(err, tenant.ErrEmailNotVerified):
		httpx.WriteError(w, http.StatusForbidden, httpx.CodeEmailNotVerified, "请先验证邮箱后再接受邀请", false)
	case errors.Is(err, tenant.ErrInvalidRole), errors.Is(err, tenant.ErrInvalidName),
		errors.Is(err, identity.ErrInvalidEmail):
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error(), false)
	case errors.Is(err, tenant.ErrSlugTaken):
		httpx.WriteError(w, http.StatusConflict, httpx.CodeConflict, "工作区地址已被占用", false)
	default:
		slog.Error("租户请求失败", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, httpx.CodeInternal, "服务暂时不可用", true)
	}
}
