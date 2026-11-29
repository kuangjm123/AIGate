package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

const (
	// RefreshTokenTTL 是每次轮换后 refresh token 的有效期（滑动）。
	RefreshTokenTTL = 30 * 24 * time.Hour
	// SessionAbsoluteTTL 是整条会话链的上限，超过必须重新登录。
	SessionAbsoluteTTL = 90 * 24 * time.Hour

	refreshTokenBytes = 32
)

var (
	ErrInvalidRefreshToken = errors.New("invalid_refresh_token")
	ErrInvalidAccessToken  = errors.New("invalid_token")
	ErrSessionNotFound     = errors.New("session_not_found")
	ErrSessionRotated      = errors.New("session_rotated")
)

type SessionRecord struct {
	ID                string
	FamilyID          string
	ParentID          string
	UserID            string
	TokenHash         string
	ExpiresAt         time.Time
	AbsoluteExpiresAt time.Time
	RotatedAt         *time.Time
	RevokedAt         *time.Time
	CreatedAt         time.Time
}

type SessionStore interface {
	CreateSession(ctx context.Context, s SessionRecord) error
	FindSessionByHash(ctx context.Context, tokenHash string) (SessionRecord, error)
	// RotateSession 在旧行未被使用过的前提下标记 rotated_at 并插入新行。
	// 旧行已被使用过时返回 ErrSessionRotated。
	RotateSession(ctx context.Context, oldID string, next SessionRecord) error
	RevokeFamily(ctx context.Context, familyID string) error
	FamilyActive(ctx context.Context, familyID string) (bool, error)
}

func newRefreshToken() (string, error) {
	b := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
