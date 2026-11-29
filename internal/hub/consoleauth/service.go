// Package consoleauth 负责 Web 控制台的 Cookie 会话：登录、注册、校验和登出。
// 浏览器只持有不透明会话令牌，服务端只存哈希；不复用 Agent 的 access/refresh 令牌。
package consoleauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/kuangjm123/AIGate/internal/hub/identity"
)

const (
	// SessionTTL 是控制台会话的滑动有效期。
	SessionTTL = 8 * time.Hour
	// SessionAbsoluteTTL 是会话的绝对上限。
	SessionAbsoluteTTL = 7 * 24 * time.Hour

	tokenBytes = 32
)

var (
	ErrSessionInvalid  = errors.New("console_session_invalid")
	ErrSessionNotFound = errors.New("console_session_not_found")
)

type Token struct {
	Value     string
	ExpiresAt time.Time
}

type SessionRecord struct {
	ID                string
	UserID            string
	TokenHash         string
	ExpiresAt         time.Time
	AbsoluteExpiresAt time.Time
	RevokedAt         *time.Time
	CreatedAt         time.Time
}

type Store interface {
	CreateSession(ctx context.Context, rec SessionRecord) error
	FindSessionByHash(ctx context.Context, tokenHash string) (SessionRecord, error)
	TouchSession(ctx context.Context, id string, expiresAt time.Time) error
	RevokeSession(ctx context.Context, id string) error
}

type Service struct {
	users *identity.Service
	store Store
	now   func() time.Time
}

func New(users *identity.Service, store Store) *Service {
	return &Service{users: users, store: store, now: time.Now}
}

func (s *Service) Login(ctx context.Context, email, password string) (identity.User, Token, error) {
	user, err := s.users.VerifyCredentials(ctx, email, password)
	if err != nil {
		return identity.User{}, Token{}, err
	}
	return s.start(ctx, user)
}

func (s *Service) Register(ctx context.Context, in identity.RegisterInput) (identity.User, Token, error) {
	user, err := s.users.RegisterUser(ctx, in)
	if err != nil {
		return identity.User{}, Token{}, err
	}
	return s.start(ctx, user)
}

// Authenticate 校验会话令牌，返回用户；顺带做滑动续期。
func (s *Service) Authenticate(ctx context.Context, token string) (identity.User, error) {
	if token == "" {
		return identity.User{}, ErrSessionInvalid
	}

	rec, err := s.store.FindSessionByHash(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return identity.User{}, ErrSessionInvalid
		}
		return identity.User{}, err
	}

	now := s.now()
	if rec.RevokedAt != nil || !now.Before(rec.ExpiresAt) {
		return identity.User{}, ErrSessionInvalid
	}

	user, err := s.users.GetUser(ctx, rec.UserID)
	if err != nil {
		if errors.Is(err, identity.ErrUserNotFound) {
			return identity.User{}, ErrSessionInvalid
		}
		return identity.User{}, err
	}

	// 剩余时间不足一半时续期，避免每个请求都写库。
	if now.Add(SessionTTL / 2).After(rec.ExpiresAt) {
		expiresAt := now.Add(SessionTTL)
		if expiresAt.After(rec.AbsoluteExpiresAt) {
			expiresAt = rec.AbsoluteExpiresAt
		}
		if now.Before(expiresAt) {
			if err := s.store.TouchSession(ctx, rec.ID, expiresAt); err != nil {
				return identity.User{}, err
			}
		}
	}

	return user, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	rec, err := s.store.FindSessionByHash(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return nil
		}
		return err
	}
	return s.store.RevokeSession(ctx, rec.ID)
}

func (s *Service) start(ctx context.Context, user identity.User) (identity.User, Token, error) {
	value, err := newToken()
	if err != nil {
		return identity.User{}, Token{}, err
	}

	now := s.now()
	rec := SessionRecord{
		ID:                "wses_" + randomHex(9),
		UserID:            user.ID,
		TokenHash:         hashToken(value),
		ExpiresAt:         now.Add(SessionTTL),
		AbsoluteExpiresAt: now.Add(SessionAbsoluteTTL),
		CreatedAt:         now,
	}
	if err := s.store.CreateSession(ctx, rec); err != nil {
		return identity.User{}, Token{}, err
	}
	return user, Token{Value: value, ExpiresAt: rec.ExpiresAt}, nil
}

func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand 不可用: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
