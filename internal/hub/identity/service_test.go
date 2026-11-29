package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	users  map[string]User
	hashes map[string]string
}

func newFakeStore() *fakeStore {
	return &fakeStore{users: map[string]User{}, hashes: map[string]string{}}
}

func (f *fakeStore) CreateUser(_ context.Context, p CreateUserParams) (User, error) {
	key := strings.ToLower(p.Email)
	if _, ok := f.users[key]; ok {
		return User{}, ErrEmailTaken
	}
	user := User{
		ID:            p.ID,
		Email:         p.Email,
		Name:          p.Name,
		EmailVerified: p.EmailVerifiedAt != nil,
		CreatedAt:     time.Now(),
	}
	f.users[key] = user
	f.hashes[key] = p.PasswordHash
	return user, nil
}

func (f *fakeStore) FindUserByEmail(_ context.Context, email string) (User, string, error) {
	key := strings.ToLower(email)
	user, ok := f.users[key]
	if !ok {
		return User{}, "", ErrUserNotFound
	}
	return user, f.hashes[key], nil
}

func (f *fakeStore) FindUserByID(_ context.Context, id string) (User, error) {
	for _, user := range f.users {
		if user.ID == id {
			return user, nil
		}
	}
	return User{}, ErrUserNotFound
}

type fakeSessions struct {
	rows map[string]SessionRecord
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{rows: map[string]SessionRecord{}}
}

func (f *fakeSessions) CreateSession(_ context.Context, rec SessionRecord) error {
	f.rows[rec.ID] = rec
	return nil
}

func (f *fakeSessions) FindSessionByHash(_ context.Context, hash string) (SessionRecord, error) {
	for _, rec := range f.rows {
		if rec.TokenHash == hash {
			return rec, nil
		}
	}
	return SessionRecord{}, ErrSessionNotFound
}

func (f *fakeSessions) RotateSession(_ context.Context, oldID string, next SessionRecord) error {
	old, ok := f.rows[oldID]
	if !ok {
		return ErrSessionNotFound
	}
	if old.RotatedAt != nil || old.RevokedAt != nil {
		return ErrSessionRotated
	}
	now := time.Now()
	old.RotatedAt = &now
	f.rows[oldID] = old
	f.rows[next.ID] = next
	return nil
}

func (f *fakeSessions) RevokeFamily(_ context.Context, familyID string) error {
	now := time.Now()
	for id, rec := range f.rows {
		if rec.FamilyID == familyID && rec.RevokedAt == nil {
			rec.RevokedAt = &now
			f.rows[id] = rec
		}
	}
	return nil
}

func (f *fakeSessions) FamilyActive(_ context.Context, familyID string) (bool, error) {
	for _, rec := range f.rows {
		if rec.FamilyID == familyID && rec.RevokedAt == nil && time.Now().Before(rec.ExpiresAt) {
			return true, nil
		}
	}
	return false, nil
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewService(
		newFakeStore(),
		newFakeSessions(),
		NewTokenIssuer([]byte("test-secret"), time.Minute),
		true,
	)
}

func registerTestUser(t *testing.T, svc *Service) Session {
	t.Helper()
	session, err := svc.Register(context.Background(), RegisterInput{
		Email:    "a@b.com",
		Password: "a-long-enough-password",
		Name:     "x",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	return session
}

func TestRegister(t *testing.T) {
	svc := newTestService(t)

	session, err := svc.Register(context.Background(), RegisterInput{
		Email:    "  ZhangSan@Corp.COM ",
		Password: "a-long-enough-password",
		Name:     " 张三 ",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if session.User.Email != "zhangsan@corp.com" {
		t.Fatalf("email = %q", session.User.Email)
	}
	if session.User.Name != "张三" {
		t.Fatalf("name = %q", session.User.Name)
	}
	if !session.User.EmailVerified {
		t.Fatal("开发模式应自动标记邮箱已验证")
	}
	if session.AccessToken == "" || session.RefreshToken == "" {
		t.Fatal("没有签发令牌")
	}
	if _, err := svc.tokens.Verify(session.AccessToken); err != nil {
		t.Fatalf("令牌无法验证: %v", err)
	}
}

func TestRegisterRejectsBadInput(t *testing.T) {
	svc := newTestService(t)

	cases := []struct {
		name string
		in   RegisterInput
		want error
	}{
		{"bad email", RegisterInput{Email: "not-an-email", Password: "a-long-enough-password", Name: "x"}, ErrInvalidEmail},
		{"empty name", RegisterInput{Email: "a@b.com", Password: "a-long-enough-password", Name: " "}, ErrInvalidName},
		{"short password", RegisterInput{Email: "a@b.com", Password: "short", Name: "x"}, ErrWeakPassword},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := svc.Register(context.Background(), c.in); !errors.Is(err, c.want) {
				t.Fatalf("error = %v, want %v", err, c.want)
			}
		})
	}
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	svc := newTestService(t)
	in := RegisterInput{Email: "a@b.com", Password: "a-long-enough-password", Name: "x"}

	if _, err := svc.Register(context.Background(), in); err != nil {
		t.Fatalf("first register: %v", err)
	}
	in.Email = "A@B.COM"
	if _, err := svc.Register(context.Background(), in); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate error = %v", err)
	}
}

func TestLogin(t *testing.T) {
	svc := newTestService(t)
	const password = "a-long-enough-password"
	if _, err := svc.Register(context.Background(), RegisterInput{
		Email: "a@b.com", Password: password, Name: "x",
	}); err != nil {
		t.Fatalf("register: %v", err)
	}

	session, err := svc.Login(context.Background(), "A@B.com", password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if session.User.Email != "a@b.com" {
		t.Fatalf("email = %q", session.User.Email)
	}

	if _, err := svc.Login(context.Background(), "a@b.com", "wrong-password-value"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password error = %v", err)
	}
	if _, err := svc.Login(context.Background(), "missing@b.com", password); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user error = %v", err)
	}
	if _, err := svc.Login(context.Background(), "not-an-email", password); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("invalid email error = %v", err)
	}
}

func TestProductionDoesNotAutoVerify(t *testing.T) {
	svc := NewService(
		newFakeStore(),
		newFakeSessions(),
		NewTokenIssuer([]byte("s"), time.Minute),
		false,
	)
	session, err := svc.Register(context.Background(), RegisterInput{
		Email: "a@b.com", Password: "a-long-enough-password", Name: "x",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if session.User.EmailVerified {
		t.Fatal("生产模式不应自动标记邮箱已验证")
	}
}

func TestRefreshRotatesTokens(t *testing.T) {
	svc := newTestService(t)
	first := registerTestUser(t, svc)

	second, err := svc.Refresh(context.Background(), first.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token 没有轮换")
	}
	if second.User.ID != first.User.ID {
		t.Fatal("刷新后用户不一致")
	}

	// 新令牌可以继续使用。
	if _, err := svc.Refresh(context.Background(), second.RefreshToken); err != nil {
		t.Fatalf("第二次刷新: %v", err)
	}
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	svc := newTestService(t)
	first := registerTestUser(t, svc)

	second, err := svc.Refresh(context.Background(), first.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	// 重放旧令牌。
	if _, err := svc.Refresh(context.Background(), first.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("重放 error = %v", err)
	}
	// 整条链被吊销，新令牌也不能再用。
	if _, err := svc.Refresh(context.Background(), second.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("吊销后 error = %v", err)
	}
}

func TestRefreshRejectsExpiredToken(t *testing.T) {
	svc := newTestService(t)
	session := registerTestUser(t, svc)

	issuedAt := time.Now()
	svc.now = func() time.Time { return issuedAt.Add(31 * 24 * time.Hour) }

	if _, err := svc.Refresh(context.Background(), session.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("过期 refresh error = %v", err)
	}
}

func TestRefreshRespectsAbsoluteLifetime(t *testing.T) {
	svc := newTestService(t)
	issuedAt := time.Now()
	svc.now = func() time.Time { return issuedAt }
	session := registerTestUser(t, svc)

	svc.now = func() time.Time { return issuedAt.Add(SessionAbsoluteTTL + time.Hour) }
	if _, err := svc.Refresh(context.Background(), session.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("超过绝对上限 error = %v", err)
	}
}

func TestMeAndLogout(t *testing.T) {
	svc := newTestService(t)
	session := registerTestUser(t, svc)

	user, err := svc.Me(context.Background(), session.AccessToken)
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if user.ID != session.User.ID {
		t.Fatalf("user = %+v", user)
	}

	if err := svc.Logout(context.Background(), session.RefreshToken); err != nil {
		t.Fatalf("Logout: %v", err)
	}

	if _, err := svc.Me(context.Background(), session.AccessToken); !errors.Is(err, ErrInvalidAccessToken) {
		t.Fatalf("登出后 Me error = %v", err)
	}
	if _, err := svc.Refresh(context.Background(), session.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("登出后 Refresh error = %v", err)
	}
}

func TestMeRejectsBadToken(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Me(context.Background(), ""); !errors.Is(err, ErrInvalidAccessToken) {
		t.Fatalf("空 token error = %v", err)
	}
	if _, err := svc.Me(context.Background(), "not-a-token"); !errors.Is(err, ErrInvalidAccessToken) {
		t.Fatalf("坏 token error = %v", err)
	}
}

func TestLogoutUnknownTokenIsNoop(t *testing.T) {
	svc := newTestService(t)
	if err := svc.Logout(context.Background(), "unknown-token"); err != nil {
		t.Fatalf("Logout unknown: %v", err)
	}
}
