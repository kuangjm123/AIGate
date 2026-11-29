package control

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kuangjm123/AIGate/internal/hub/identity"
)

func TestControlDoesNotServeModelEndpoints(t *testing.T) {
	h := NewHandler(Deps{})
	for _, path := range []string{"/v1/messages", "/v1/chat/completions"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestControlAPIIsStubbedWithoutService(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(Deps{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tenants", nil))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", rec.Code)
	}
}

func TestRegisterAndLogin(t *testing.T) {
	h := newAuthHandler()
	const password = "a-long-enough-password"

	rec := postJSON(t, h, "/api/v1/auth/register", map[string]string{
		"email": "ZhangSan@Corp.com", "password": password, "name": "张三",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", rec.Code, rec.Body.String())
	}
	session := decodeSession(t, rec)
	if session.User.Email != "zhangsan@corp.com" || session.AccessToken == "" || session.RefreshToken == "" {
		t.Fatalf("unexpected session: %+v", session)
	}

	rec = postJSON(t, h, "/api/v1/auth/login", map[string]string{
		"email": "zhangsan@corp.com", "password": password,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestRegisterErrors(t *testing.T) {
	h := newAuthHandler()
	// 先注册一个账号，供重复邮箱用例使用。
	postJSON(t, h, "/api/v1/auth/register", map[string]string{
		"email": "a@b.com", "password": "a-long-enough-password", "name": "x",
	})

	cases := []struct {
		name     string
		body     map[string]string
		status   int
		wantCode string
	}{
		{"duplicate", map[string]string{"email": "a@b.com", "password": "a-long-enough-password", "name": "x"}, http.StatusConflict, "email_taken"},
		{"weak password", map[string]string{"email": "b@b.com", "password": "short", "name": "x"}, http.StatusBadRequest, "weak_password"},
		{"bad email", map[string]string{"email": "nope", "password": "a-long-enough-password", "name": "x"}, http.StatusBadRequest, "invalid_request"},
		{"empty name", map[string]string{"email": "c@b.com", "password": "a-long-enough-password", "name": " "}, http.StatusBadRequest, "invalid_request"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := postJSON(t, h, "/api/v1/auth/register", c.body)
			if rec.Code != c.status {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, c.status, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), c.wantCode) {
				t.Fatalf("body = %s, want code %q", rec.Body.String(), c.wantCode)
			}
		})
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	h := newAuthHandler()
	postJSON(t, h, "/api/v1/auth/register", map[string]string{
		"email": "a@b.com", "password": "a-long-enough-password", "name": "x",
	})

	rec := postJSON(t, h, "/api/v1/auth/login", map[string]string{
		"email": "a@b.com", "password": "wrong-password-value",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "invalid_credentials") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestMeRequiresToken(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(Deps{Identity: newTestService()}).ServeHTTP(
		rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil),
	)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "invalid_token") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestMeRefreshAndLogout(t *testing.T) {
	h := newAuthHandler()
	rec := postJSON(t, h, "/api/v1/auth/register", map[string]string{
		"email": "a@b.com", "password": "a-long-enough-password", "name": "x",
	})
	session := decodeSession(t, rec)

	rec = getWithBearer(t, h, "/api/v1/auth/me", session.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = postJSON(t, h, "/api/v1/auth/refresh", map[string]string{"refreshToken": session.RefreshToken})
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body = %s", rec.Code, rec.Body.String())
	}
	next := decodeSession(t, rec)
	if next.RefreshToken == session.RefreshToken {
		t.Fatal("refresh token 没有轮换")
	}

	rec = postJSON(t, h, "/api/v1/auth/logout", map[string]string{"refreshToken": next.RefreshToken})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = getWithBearer(t, h, "/api/v1/auth/me", session.AccessToken)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("登出后 me status = %d, want 401", rec.Code)
	}
	rec = postJSON(t, h, "/api/v1/auth/refresh", map[string]string{"refreshToken": next.RefreshToken})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("登出后 refresh status = %d, want 401", rec.Code)
	}
}

func TestRefreshRejectsReusedToken(t *testing.T) {
	h := newAuthHandler()
	rec := postJSON(t, h, "/api/v1/auth/register", map[string]string{
		"email": "a@b.com", "password": "a-long-enough-password", "name": "x",
	})
	session := decodeSession(t, rec)

	if r := postJSON(t, h, "/api/v1/auth/refresh", map[string]string{"refreshToken": session.RefreshToken}); r.Code != http.StatusOK {
		t.Fatalf("first refresh = %d", r.Code)
	}
	r := postJSON(t, h, "/api/v1/auth/refresh", map[string]string{"refreshToken": session.RefreshToken})
	if r.Code != http.StatusUnauthorized || !strings.Contains(r.Body.String(), "invalid_refresh_token") {
		t.Fatalf("reuse = %d %s", r.Code, r.Body.String())
	}
}

func TestRegisterRejectsMalformedBody(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader("{"))
	NewHandler(Deps{Identity: newTestService()}).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func newAuthHandler() http.Handler {
	return NewHandler(Deps{Identity: newTestService()})
}

func newTestService() *identity.Service {
	return identity.NewService(
		newMemStore(),
		newMemSessions(),
		identity.NewTokenIssuer([]byte("test-secret"), time.Minute),
		true,
	)
}

func postJSON(t *testing.T, h http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func getWithBearer(t *testing.T, h http.Handler, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	return rec
}

func decodeSession(t *testing.T, rec *httptest.ResponseRecorder) identity.Session {
	t.Helper()
	var session identity.Session
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	return session
}

type memStore struct {
	users  map[string]identity.User
	hashes map[string]string
}

func newMemStore() *memStore {
	return &memStore{users: map[string]identity.User{}, hashes: map[string]string{}}
}

func (m *memStore) CreateUser(_ context.Context, p identity.CreateUserParams) (identity.User, error) {
	key := strings.ToLower(p.Email)
	if _, ok := m.users[key]; ok {
		return identity.User{}, identity.ErrEmailTaken
	}
	user := identity.User{
		ID:            p.ID,
		Email:         p.Email,
		Name:          p.Name,
		EmailVerified: p.EmailVerifiedAt != nil,
		CreatedAt:     time.Now(),
	}
	m.users[key] = user
	m.hashes[key] = p.PasswordHash
	return user, nil
}

func (m *memStore) FindUserByEmail(_ context.Context, email string) (identity.User, string, error) {
	key := strings.ToLower(email)
	user, ok := m.users[key]
	if !ok {
		return identity.User{}, "", identity.ErrUserNotFound
	}
	return user, m.hashes[key], nil
}

func (m *memStore) FindUserByID(_ context.Context, id string) (identity.User, error) {
	for _, user := range m.users {
		if user.ID == id {
			return user, nil
		}
	}
	return identity.User{}, identity.ErrUserNotFound
}

type memSessions struct {
	rows map[string]identity.SessionRecord
}

func newMemSessions() *memSessions {
	return &memSessions{rows: map[string]identity.SessionRecord{}}
}

func (m *memSessions) CreateSession(_ context.Context, rec identity.SessionRecord) error {
	m.rows[rec.ID] = rec
	return nil
}

func (m *memSessions) FindSessionByHash(_ context.Context, hash string) (identity.SessionRecord, error) {
	for _, rec := range m.rows {
		if rec.TokenHash == hash {
			return rec, nil
		}
	}
	return identity.SessionRecord{}, identity.ErrSessionNotFound
}

func (m *memSessions) RotateSession(_ context.Context, oldID string, next identity.SessionRecord) error {
	old, ok := m.rows[oldID]
	if !ok {
		return identity.ErrSessionNotFound
	}
	if old.RotatedAt != nil || old.RevokedAt != nil {
		return identity.ErrSessionRotated
	}
	now := time.Now()
	old.RotatedAt = &now
	m.rows[oldID] = old
	m.rows[next.ID] = next
	return nil
}

func (m *memSessions) RevokeFamily(_ context.Context, familyID string) error {
	now := time.Now()
	for id, rec := range m.rows {
		if rec.FamilyID == familyID && rec.RevokedAt == nil {
			rec.RevokedAt = &now
			m.rows[id] = rec
		}
	}
	return nil
}

func (m *memSessions) FamilyActive(_ context.Context, familyID string) (bool, error) {
	for _, rec := range m.rows {
		if rec.FamilyID == familyID && rec.RevokedAt == nil && time.Now().Before(rec.ExpiresAt) {
			return true, nil
		}
	}
	return false, nil
}
