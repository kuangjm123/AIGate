package control

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kuangjm123/AIGate/internal/hub/consoleauth"
	"github.com/kuangjm123/AIGate/internal/hub/identity"
	"github.com/kuangjm123/AIGate/internal/hub/tenant"
)

// ---------- 内存存储 ----------

type memUsers struct {
	mu     sync.Mutex
	users  map[string]identity.User
	hashes map[string]string
}

func newMemUsers() *memUsers {
	return &memUsers{users: map[string]identity.User{}, hashes: map[string]string{}}
}

func (m *memUsers) CreateUser(_ context.Context, p identity.CreateUserParams) (identity.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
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

func (m *memUsers) FindUserByEmail(_ context.Context, email string) (identity.User, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.ToLower(email)
	user, ok := m.users[key]
	if !ok {
		return identity.User{}, "", identity.ErrUserNotFound
	}
	return user, m.hashes[key], nil
}

func (m *memUsers) FindUserByID(_ context.Context, id string) (identity.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, user := range m.users {
		if user.ID == id {
			return user, nil
		}
	}
	return identity.User{}, identity.ErrUserNotFound
}

func (m *memUsers) byEmail(email string) (identity.User, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[strings.ToLower(email)]
	return user, ok
}

func (m *memUsers) byID(id string) (identity.User, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, user := range m.users {
		if user.ID == id {
			return user, true
		}
	}
	return identity.User{}, false
}

type memWebSessions struct {
	mu   sync.Mutex
	rows map[string]consoleauth.SessionRecord
}

func newMemWebSessions() *memWebSessions {
	return &memWebSessions{rows: map[string]consoleauth.SessionRecord{}}
}

func (m *memWebSessions) CreateSession(_ context.Context, rec consoleauth.SessionRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[rec.ID] = rec
	return nil
}

func (m *memWebSessions) FindSessionByHash(_ context.Context, hash string) (consoleauth.SessionRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rec := range m.rows {
		if rec.TokenHash == hash {
			return rec, nil
		}
	}
	return consoleauth.SessionRecord{}, consoleauth.ErrSessionNotFound
}

func (m *memWebSessions) TouchSession(_ context.Context, id string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.rows[id]
	if !ok {
		return nil
	}
	rec.ExpiresAt = expiresAt
	m.rows[id] = rec
	return nil
}

func (m *memWebSessions) RevokeSession(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.rows[id]
	if !ok {
		return nil
	}
	now := time.Now()
	rec.RevokedAt = &now
	m.rows[id] = rec
	return nil
}

type memTenants struct {
	mu          sync.Mutex
	users       *memUsers
	tenants     map[string]tenant.Tenant
	memberships map[string]map[string]tenant.Role
	invitations map[string]tenant.InvitationRecord
}

func newMemTenants(users *memUsers) *memTenants {
	return &memTenants{
		users:       users,
		tenants:     map[string]tenant.Tenant{},
		memberships: map[string]map[string]tenant.Role{},
		invitations: map[string]tenant.InvitationRecord{},
	}
}

func (m *memTenants) CreateTenant(_ context.Context, id, name, slug, ownerID string) (tenant.Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tenants {
		if t.Slug == slug {
			return tenant.Tenant{}, tenant.ErrSlugTaken
		}
	}
	created := tenant.Tenant{ID: id, Name: name, Slug: slug, Plan: "team", Role: tenant.RoleOwner, CreatedAt: time.Now()}
	m.tenants[id] = created
	m.memberships[id] = map[string]tenant.Role{ownerID: tenant.RoleOwner}
	return created, nil
}

func (m *memTenants) SlugExists(_ context.Context, slug string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tenants {
		if t.Slug == slug {
			return true, nil
		}
	}
	return false, nil
}

func (m *memTenants) ListForUser(_ context.Context, userID string) ([]tenant.Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []tenant.Tenant
	for id, members := range m.memberships {
		if role, ok := members[userID]; ok {
			t := m.tenants[id]
			t.Role = role
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *memTenants) GetTenant(_ context.Context, tenantID string) (tenant.Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tenants[tenantID]
	if !ok {
		return tenant.Tenant{}, tenant.ErrTenantNotFound
	}
	return t, nil
}

func (m *memTenants) UpdateName(_ context.Context, tenantID, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tenants[tenantID]
	if !ok {
		return tenant.ErrTenantNotFound
	}
	t.Name = name
	m.tenants[tenantID] = t
	return nil
}

func (m *memTenants) Membership(_ context.Context, tenantID, userID string) (tenant.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	members, ok := m.memberships[tenantID]
	if !ok {
		return "", tenant.ErrTenantNotFound
	}
	role, ok := members[userID]
	if !ok {
		return "", tenant.ErrNotMember
	}
	return role, nil
}

func (m *memTenants) ListMembers(_ context.Context, tenantID string) ([]tenant.Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	members, ok := m.memberships[tenantID]
	if !ok {
		return nil, tenant.ErrTenantNotFound
	}
	var out []tenant.Member
	for userID, role := range members {
		user, ok := m.users.byID(userID)
		if !ok {
			continue
		}
		out = append(out, tenant.Member{
			UserID: userID, Email: user.Email, Name: user.Name,
			Role: role, Status: "active", JoinedAt: time.Now(),
		})
	}
	return out, nil
}

func (m *memTenants) AddMember(_ context.Context, tenantID, userID string, role tenant.Role) (tenant.Member, error) {
	m.mu.Lock()
	members, ok := m.memberships[tenantID]
	if !ok {
		m.mu.Unlock()
		return tenant.Member{}, tenant.ErrTenantNotFound
	}
	members[userID] = role
	m.mu.Unlock()

	user, ok := m.users.byID(userID)
	if !ok {
		return tenant.Member{}, identity.ErrUserNotFound
	}
	return tenant.Member{UserID: userID, Email: user.Email, Name: user.Name, Role: role, Status: "active", JoinedAt: time.Now()}, nil
}

func (m *memTenants) UpdateMemberRole(_ context.Context, tenantID, userID string, role tenant.Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	members, ok := m.memberships[tenantID]
	if !ok {
		return tenant.ErrTenantNotFound
	}
	if _, ok := members[userID]; !ok {
		return tenant.ErrMemberNotFound
	}
	members[userID] = role
	return nil
}

func (m *memTenants) RemoveMember(_ context.Context, tenantID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	members, ok := m.memberships[tenantID]
	if !ok {
		return tenant.ErrTenantNotFound
	}
	if _, ok := members[userID]; !ok {
		return tenant.ErrMemberNotFound
	}
	delete(members, userID)
	return nil
}

func (m *memTenants) CountOwners(_ context.Context, tenantID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, role := range m.memberships[tenantID] {
		if role == tenant.RoleOwner {
			count++
		}
	}
	return count, nil
}

func (m *memTenants) FindUserIDByEmail(_ context.Context, email string) (string, error) {
	user, ok := m.users.byEmail(email)
	if !ok {
		return "", identity.ErrUserNotFound
	}
	return user.ID, nil
}

func (m *memTenants) CreateInvitation(_ context.Context, rec tenant.InvitationRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invitations[rec.ID] = rec
	return nil
}

func (m *memTenants) ListInvitations(_ context.Context, tenantID string) ([]tenant.Invitation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []tenant.Invitation
	for _, rec := range m.invitations {
		if rec.TenantID != tenantID {
			continue
		}
		status := "pending"
		if rec.AcceptedAt != nil {
			status = "accepted"
		} else if !time.Now().Before(rec.ExpiresAt) {
			status = "expired"
		}
		out = append(out, tenant.Invitation{
			ID: rec.ID, Email: rec.Email, Role: rec.Role, Status: status,
			ExpiresAt: rec.ExpiresAt, CreatedAt: rec.CreatedAt,
		})
	}
	return out, nil
}

func (m *memTenants) RevokeInvitation(_ context.Context, tenantID, invitationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.invitations[invitationID]
	if !ok || rec.TenantID != tenantID {
		return tenant.ErrInvitationInvalid
	}
	delete(m.invitations, invitationID)
	return nil
}

func (m *memTenants) FindInvitationByHash(_ context.Context, tokenHash string) (tenant.InvitationRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rec := range m.invitations {
		if rec.TokenHash == tokenHash {
			return rec, nil
		}
	}
	return tenant.InvitationRecord{}, tenant.ErrInvitationInvalid
}

func (m *memTenants) AcceptInvitation(_ context.Context, invitationID, tenantID, userID string, role tenant.Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.invitations[invitationID]
	if !ok || rec.TenantID != tenantID || rec.AcceptedAt != nil {
		return tenant.ErrInvitationInvalid
	}
	now := time.Now()
	rec.AcceptedAt = &now
	m.invitations[invitationID] = rec
	if m.memberships[tenantID] == nil {
		m.memberships[tenantID] = map[string]tenant.Role{}
	}
	if _, exists := m.memberships[tenantID][userID]; !exists {
		m.memberships[tenantID][userID] = role
	}
	return nil
}

// ---------- 测试环境 ----------

type consoleEnv struct {
	server  *httptest.Server
	handler http.Handler
	users   *memUsers
	tenants *memTenants
}

func newConsoleEnv(t *testing.T) *consoleEnv {
	t.Helper()
	users := newMemUsers()
	identityService := identity.NewService(
		users,
		nil,
		identity.NewTokenIssuer([]byte("test-secret"), time.Minute),
		true,
	)
	consoleService := consoleauth.New(identityService, newMemWebSessions())
	tenantStore := newMemTenants(users)
	tenantService := tenant.New(tenantStore)

	h := NewHandler(Deps{
		Identity:      identityService,
		Console:       consoleService,
		Tenant:        tenantService,
		ConsoleOrigin: "http://console.test",
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &consoleEnv{server: srv, handler: h, users: users, tenants: tenantStore}
}

func (e *consoleEnv) client(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 10 * time.Second}
}

func (e *consoleEnv) request(t *testing.T, client *http.Client, method, path string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, data
}

func decodeBody[T any](t *testing.T, data []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return v
}

type meResponse struct {
	User        identity.User   `json:"user"`
	Memberships []tenant.Tenant `json:"memberships"`
}

func (e *consoleEnv) register(t *testing.T, client *http.Client, email, name string) identity.User {
	t.Helper()
	status, data := e.request(t, client, http.MethodPost, "/api/v1/console/auth/register", map[string]string{
		"email": email, "password": "a-long-enough-password", "name": name,
	})
	if status != http.StatusCreated {
		t.Fatalf("register %s: %d %s", email, status, data)
	}
	return decodeBody[struct {
		User identity.User `json:"user"`
	}](t, data).User
}

func (e *consoleEnv) me(t *testing.T, client *http.Client) meResponse {
	t.Helper()
	status, data := e.request(t, client, http.MethodGet, "/api/v1/console/me", nil)
	if status != http.StatusOK {
		t.Fatalf("me: %d %s", status, data)
	}
	return decodeBody[meResponse](t, data)
}

func (e *consoleEnv) createTenant(t *testing.T, client *http.Client, name string) tenant.Tenant {
	t.Helper()
	status, data := e.request(t, client, http.MethodPost, "/api/v1/tenants", map[string]string{"name": name})
	if status != http.StatusCreated {
		t.Fatalf("create tenant: %d %s", status, data)
	}
	return decodeBody[struct {
		Tenant tenant.Tenant `json:"tenant"`
	}](t, data).Tenant
}

// ---------- 用例 ----------

func TestConsoleRegisterLoginAndCreateTenant(t *testing.T) {
	env := newConsoleEnv(t)
	owner := env.client(t)

	status, _ := env.request(t, owner, http.MethodGet, "/api/v1/console/me", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("未登录 me = %d, want 401", status)
	}

	env.register(t, owner, "owner@corp.com", "Owner")
	me := env.me(t, owner)
	if me.User.Email != "owner@corp.com" || len(me.Memberships) != 0 {
		t.Fatalf("me = %+v", me)
	}

	created := env.createTenant(t, owner, "R&D Team")
	if created.ID == "" || created.Slug == "" {
		t.Fatalf("tenant = %+v", created)
	}

	me = env.me(t, owner)
	if len(me.Memberships) != 1 || me.Memberships[0].Role != tenant.RoleOwner {
		t.Fatalf("memberships = %+v", me.Memberships)
	}

	status, data := env.request(t, owner, http.MethodGet, "/api/v1/tenants/"+created.ID+"/members", nil)
	if status != http.StatusOK {
		t.Fatalf("members = %d %s", status, data)
	}
	members := decodeBody[struct {
		Members []tenant.Member `json:"members"`
	}](t, data).Members
	if len(members) != 1 || members[0].Role != tenant.RoleOwner {
		t.Fatalf("members = %+v", members)
	}
}

func TestConsoleAddExistingMemberAndInviteNewUser(t *testing.T) {
	env := newConsoleEnv(t)
	owner := env.client(t)
	env.register(t, owner, "owner@corp.com", "Owner")
	created := env.createTenant(t, owner, "Team")

	// 已注册用户直接加入。
	memberClient := env.client(t)
	env.register(t, memberClient, "member@corp.com", "Member")
	status, data := env.request(t, owner, http.MethodPost, "/api/v1/tenants/"+created.ID+"/members", map[string]string{
		"email": "member@corp.com", "role": "admin",
	})
	if status != http.StatusOK {
		t.Fatalf("add existing: %d %s", status, data)
	}
	added := decodeBody[struct {
		Kind string `json:"kind"`
	}](t, data)
	if added.Kind != "member" {
		t.Fatalf("kind = %q, want member", added.Kind)
	}

	// 未注册邮箱生成邀请。
	status, data = env.request(t, owner, http.MethodPost, "/api/v1/tenants/"+created.ID+"/members", map[string]string{
		"email": "new@corp.com", "role": "viewer",
	})
	if status != http.StatusOK {
		t.Fatalf("invite: %d %s", status, data)
	}
	invite := decodeBody[struct {
		Kind string `json:"kind"`
		Link string `json:"link"`
	}](t, data)
	if invite.Kind != "invitation" || !strings.Contains(invite.Link, "/invite/") {
		t.Fatalf("invite = %+v", invite)
	}

	token := invite.Link[strings.LastIndex(invite.Link, "/")+1:]
	newClient := env.client(t)
	env.register(t, newClient, "new@corp.com", "New User")

	status, data = env.request(t, newClient, http.MethodPost, "/api/v1/invitations/"+token+"/accept", nil)
	if status != http.StatusOK {
		t.Fatalf("accept: %d %s", status, data)
	}
	accepted := decodeBody[struct {
		Tenant tenant.Tenant `json:"tenant"`
	}](t, data)
	if accepted.Tenant.ID != created.ID || accepted.Tenant.Role != tenant.RoleViewer {
		t.Fatalf("accepted tenant = %+v", accepted.Tenant)
	}

	// 重复接受失败。
	status, _ = env.request(t, newClient, http.MethodPost, "/api/v1/invitations/"+token+"/accept", nil)
	if status != http.StatusGone {
		t.Fatalf("重复接受 = %d, want 410", status)
	}
}

func TestConsoleInvitationEmailMustMatch(t *testing.T) {
	env := newConsoleEnv(t)
	owner := env.client(t)
	env.register(t, owner, "owner@corp.com", "Owner")
	created := env.createTenant(t, owner, "Team")

	_, data := env.request(t, owner, http.MethodPost, "/api/v1/tenants/"+created.ID+"/members", map[string]string{
		"email": "target@corp.com", "role": "viewer",
	})
	link := decodeBody[struct {
		Link string `json:"link"`
	}](t, data).Link
	token := link[strings.LastIndex(link, "/")+1:]

	other := env.client(t)
	env.register(t, other, "other@corp.com", "Other")

	status, _ := env.request(t, other, http.MethodPost, "/api/v1/invitations/"+token+"/accept", nil)
	if status != http.StatusForbidden {
		t.Fatalf("邮箱不一致 = %d, want 403", status)
	}
}

func TestConsoleRolePermissions(t *testing.T) {
	env := newConsoleEnv(t)
	owner := env.client(t)
	env.register(t, owner, "owner@corp.com", "Owner")
	created := env.createTenant(t, owner, "Team")

	viewerClient := env.client(t)
	env.register(t, viewerClient, "viewer@corp.com", "Viewer")
	env.request(t, owner, http.MethodPost, "/api/v1/tenants/"+created.ID+"/members", map[string]string{
		"email": "viewer@corp.com", "role": "viewer",
	})

	// Viewer 可以读成员，不能写。
	if status, _ := env.request(t, viewerClient, http.MethodGet, "/api/v1/tenants/"+created.ID+"/members", nil); status != http.StatusOK {
		t.Fatalf("viewer 读成员 = %d", status)
	}
	status, _ := env.request(t, viewerClient, http.MethodPost, "/api/v1/tenants/"+created.ID+"/members", map[string]string{
		"email": "x@corp.com", "role": "viewer",
	})
	if status != http.StatusForbidden {
		t.Fatalf("viewer 写成员 = %d, want 403", status)
	}

	// Member 不能进控制台。
	memberClient := env.client(t)
	env.register(t, memberClient, "member@corp.com", "Member")
	env.request(t, owner, http.MethodPost, "/api/v1/tenants/"+created.ID+"/members", map[string]string{
		"email": "member@corp.com", "role": "member",
	})
	status, _ = env.request(t, memberClient, http.MethodGet, "/api/v1/tenants/"+created.ID+"/members", nil)
	if status != http.StatusForbidden {
		t.Fatalf("member 访问 = %d, want 403", status)
	}
}

func TestConsoleLastOwnerProtection(t *testing.T) {
	env := newConsoleEnv(t)
	owner := env.client(t)
	user := env.register(t, owner, "owner@corp.com", "Owner")
	created := env.createTenant(t, owner, "Team")

	status, _ := env.request(t, owner, http.MethodPatch, "/api/v1/tenants/"+created.ID+"/members/"+user.ID, map[string]string{"role": "admin"})
	if status != http.StatusConflict {
		t.Fatalf("降级最后一个 Owner = %d, want 409", status)
	}
	status, _ = env.request(t, owner, http.MethodDelete, "/api/v1/tenants/"+created.ID+"/members/"+user.ID, nil)
	if status != http.StatusConflict {
		t.Fatalf("移除最后一个 Owner = %d, want 409", status)
	}
}

func TestConsoleCrossTenantIsolation(t *testing.T) {
	env := newConsoleEnv(t)
	ownerA := env.client(t)
	env.register(t, ownerA, "a@corp.com", "A")
	tenantA := env.createTenant(t, ownerA, "Team A")

	ownerB := env.client(t)
	env.register(t, ownerB, "b@corp.com", "B")
	env.createTenant(t, ownerB, "Team B")

	status, _ := env.request(t, ownerB, http.MethodGet, "/api/v1/tenants/"+tenantA.ID+"/members", nil)
	if status != http.StatusForbidden {
		t.Fatalf("跨租户访问 = %d, want 403", status)
	}
}

func TestConsoleOriginCheck(t *testing.T) {
	env := newConsoleEnv(t)
	client := env.client(t)
	env.register(t, client, "owner@corp.com", "Owner")

	req, _ := http.NewRequest(http.MethodPost, env.server.URL+"/api/v1/tenants", strings.NewReader(`{"name":"X"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://evil.test")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("跨站写请求 = %d, want 403", resp.StatusCode)
	}
}

func TestOriginAllowsSameOriginAndForwardedHost(t *testing.T) {
	h := &handler{consoleOrigin: "http://localhost:5173"}

	same := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/v1/tenants", nil)
	same.Host = "localhost:8080"
	same.Header.Set("Origin", "http://localhost:8080")
	if !h.originAllowed(same, "http://localhost:8080") {
		t.Fatal("同源请求应放行")
	}

	configured := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/v1/tenants", nil)
	if !h.originAllowed(configured, "http://localhost:5173") {
		t.Fatal("配置的开发来源应放行")
	}

	forwarded := httptest.NewRequest(http.MethodPost, "http://hub.internal/api/v1/tenants", nil)
	forwarded.Host = "hub.internal"
	forwarded.Header.Set("X-Forwarded-Proto", "https")
	forwarded.Header.Set("X-Forwarded-Host", "hub.example.com")
	if !h.originAllowed(forwarded, "https://hub.example.com") {
		t.Fatal("反向代理后的同源请求应放行")
	}

	if h.originAllowed(same, "http://evil.test") {
		t.Fatal("异源请求应拒绝")
	}
}
