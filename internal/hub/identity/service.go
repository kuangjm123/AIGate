package identity

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

const (
	MinPasswordLength = 12
	MaxPasswordLength = 1024
)

var (
	ErrEmailTaken         = errors.New("email_taken")
	ErrWeakPassword       = errors.New("weak_password")
	ErrInvalidEmail       = errors.New("invalid_email")
	ErrInvalidName        = errors.New("invalid_name")
	ErrInvalidCredentials = errors.New("invalid_credentials")
	ErrUserNotFound       = errors.New("user_not_found")
)

type User struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	Name          string    `json:"name"`
	EmailVerified bool      `json:"emailVerified"`
	CreatedAt     time.Time `json:"createdAt"`
}

type CreateUserParams struct {
	ID              string
	Email           string
	Name            string
	PasswordHash    string
	EmailVerifiedAt *time.Time
}

// Store 是身份数据的持久化接口。
type Store interface {
	CreateUser(ctx context.Context, p CreateUserParams) (User, error)
	FindUserByEmail(ctx context.Context, email string) (User, string, error)
	FindUserByID(ctx context.Context, id string) (User, error)
}

type RegisterInput struct {
	Email    string
	Password string
	Name     string
}

type Session struct {
	User         User      `json:"user"`
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

type Service struct {
	store         Store
	sessions      SessionStore
	tokens        *TokenIssuer
	devAutoVerify bool
	now           func() time.Time
}

// NewService 创建认证服务。devAutoVerify 为 true 时，注册即视为邮箱已验证。
func NewService(store Store, sessions SessionStore, tokens *TokenIssuer, devAutoVerify bool) *Service {
	return &Service{
		store:         store,
		sessions:      sessions,
		tokens:        tokens,
		devAutoVerify: devAutoVerify,
		now:           time.Now,
	}
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (Session, error) {
	user, err := s.RegisterUser(ctx, in)
	if err != nil {
		return Session{}, err
	}
	return s.startSession(ctx, user)
}

// RegisterUser 只创建用户，不创建 Agent 会话。控制台注册用它。
func (s *Service) RegisterUser(ctx context.Context, in RegisterInput) (User, error) {
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return User{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return User{}, ErrInvalidName
	}
	if len([]byte(in.Password)) < MinPasswordLength {
		return User{}, ErrWeakPassword
	}
	if len([]byte(in.Password)) > MaxPasswordLength {
		return User{}, ErrWeakPassword
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return User{}, fmt.Errorf("哈希密码: %w", err)
	}

	params := CreateUserParams{
		ID:           newID("usr"),
		Email:        email,
		Name:         name,
		PasswordHash: hash,
	}
	if s.devAutoVerify {
		now := s.now()
		params.EmailVerifiedAt = &now
	}
	return s.store.CreateUser(ctx, params)
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	user, err := s.VerifyCredentials(ctx, email, password)
	if err != nil {
		return Session{}, err
	}
	return s.startSession(ctx, user)
}

// VerifyCredentials 校验邮箱和密码，供 Agent 登录和控制台会话共用。
func (s *Service) VerifyCredentials(ctx context.Context, email, password string) (User, error) {
	normalized, err := normalizeEmail(email)
	if err != nil {
		// 不暴露邮箱格式问题，统一按凭据错误处理。
		return User{}, ErrInvalidCredentials
	}

	user, hash, err := s.store.FindUserByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return User{}, ErrInvalidCredentials
		}
		return User{}, err
	}
	if hash == "" || !VerifyPassword(hash, password) {
		return User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (s *Service) GetUser(ctx context.Context, id string) (User, error) {
	return s.store.FindUserByID(ctx, id)
}

// Refresh 轮换 refresh token。旧 token 被再次使用时吊销整个会话链。
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	if refreshToken == "" {
		return Session{}, ErrInvalidRefreshToken
	}

	rec, err := s.sessions.FindSessionByHash(ctx, hashRefreshToken(refreshToken))
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return Session{}, ErrInvalidRefreshToken
		}
		return Session{}, err
	}

	now := s.now()
	if rec.RevokedAt != nil || !now.Before(rec.ExpiresAt) {
		return Session{}, ErrInvalidRefreshToken
	}
	if rec.RotatedAt != nil {
		// 旧 token 被重放：整条链作废。
		if err := s.sessions.RevokeFamily(ctx, rec.FamilyID); err != nil {
			return Session{}, err
		}
		return Session{}, ErrInvalidRefreshToken
	}

	user, err := s.store.FindUserByID(ctx, rec.UserID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			_ = s.sessions.RevokeFamily(ctx, rec.FamilyID)
			return Session{}, ErrInvalidRefreshToken
		}
		return Session{}, err
	}

	nextToken, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	expiresAt := now.Add(RefreshTokenTTL)
	if expiresAt.After(rec.AbsoluteExpiresAt) {
		expiresAt = rec.AbsoluteExpiresAt
	}
	if !now.Before(expiresAt) {
		// 已达到会话绝对上限。
		_ = s.sessions.RevokeFamily(ctx, rec.FamilyID)
		return Session{}, ErrInvalidRefreshToken
	}

	next := SessionRecord{
		ID:                newID("ses"),
		FamilyID:          rec.FamilyID,
		ParentID:          rec.ID,
		UserID:            rec.UserID,
		TokenHash:         hashRefreshToken(nextToken),
		ExpiresAt:         expiresAt,
		AbsoluteExpiresAt: rec.AbsoluteExpiresAt,
		CreatedAt:         now,
	}
	if err := s.sessions.RotateSession(ctx, rec.ID, next); err != nil {
		if errors.Is(err, ErrSessionRotated) {
			_ = s.sessions.RevokeFamily(ctx, rec.FamilyID)
			return Session{}, ErrInvalidRefreshToken
		}
		return Session{}, err
	}

	accessToken, accessExpiresAt, err := s.tokens.Issue(user.ID, rec.FamilyID)
	if err != nil {
		return Session{}, fmt.Errorf("签发令牌: %w", err)
	}
	return Session{
		User:         user,
		AccessToken:  accessToken,
		RefreshToken: nextToken,
		ExpiresAt:    accessExpiresAt,
	}, nil
}

// Logout 吊销 refresh token 所属的整个会话链。未知 token 视为成功。
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	rec, err := s.sessions.FindSessionByHash(ctx, hashRefreshToken(refreshToken))
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return nil
		}
		return err
	}
	return s.sessions.RevokeFamily(ctx, rec.FamilyID)
}

// Me 校验访问令牌并返回当前用户。会话链被吊销后立即失效。
func (s *Service) Me(ctx context.Context, accessToken string) (User, error) {
	if accessToken == "" {
		return User{}, ErrInvalidAccessToken
	}
	claims, err := s.tokens.Verify(accessToken)
	if err != nil {
		return User{}, ErrInvalidAccessToken
	}

	active, err := s.sessions.FamilyActive(ctx, claims.SessionID)
	if err != nil {
		return User{}, err
	}
	if !active {
		return User{}, ErrInvalidAccessToken
	}

	user, err := s.store.FindUserByID(ctx, claims.Subject)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return User{}, ErrInvalidAccessToken
		}
		return User{}, err
	}
	return user, nil
}

func (s *Service) startSession(ctx context.Context, user User) (Session, error) {
	refreshToken, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}

	now := s.now()
	familyID := newID("fam")
	rec := SessionRecord{
		ID:                newID("ses"),
		FamilyID:          familyID,
		UserID:            user.ID,
		TokenHash:         hashRefreshToken(refreshToken),
		ExpiresAt:         now.Add(RefreshTokenTTL),
		AbsoluteExpiresAt: now.Add(SessionAbsoluteTTL),
		CreatedAt:         now,
	}
	if err := s.sessions.CreateSession(ctx, rec); err != nil {
		return Session{}, fmt.Errorf("创建会话: %w", err)
	}

	accessToken, expiresAt, err := s.tokens.Issue(user.ID, familyID)
	if err != nil {
		return Session{}, fmt.Errorf("签发令牌: %w", err)
	}
	return Session{
		User:         user,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func normalizeEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Name != "" || addr.Address != trimmed {
		return "", ErrInvalidEmail
	}
	return strings.ToLower(addr.Address), nil
}

func newID(prefix string) string {
	b := make([]byte, 9)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand 不可用: " + err.Error())
	}
	return prefix + "_" + hex.EncodeToString(b)
}
