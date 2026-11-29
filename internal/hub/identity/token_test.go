package identity

import (
	"errors"
	"testing"
	"time"
)

func TestTokenRoundTrip(t *testing.T) {
	issuer := NewTokenIssuer([]byte("test-secret"), 15*time.Minute)
	token, expiresAt, err := issuer.Issue("usr_1", "fam_1")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if time.Until(expiresAt) <= 0 {
		t.Fatal("过期时间不在未来")
	}

	claims, err := issuer.Verify(token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Subject != "usr_1" || claims.SessionID != "fam_1" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestTokenRejectsTampering(t *testing.T) {
	issuer := NewTokenIssuer([]byte("test-secret"), 15*time.Minute)
	token, _, _ := issuer.Issue("usr_1", "fam_1")

	if _, err := issuer.Verify(token + "x"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("追加字符后 error = %v", err)
	}

	other := NewTokenIssuer([]byte("other-secret"), 15*time.Minute)
	if _, err := other.Verify(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("换密钥后 error = %v", err)
	}
}

func TestTokenExpires(t *testing.T) {
	issuer := NewTokenIssuer([]byte("test-secret"), time.Minute)
	issuedAt := time.Now()
	issuer.now = func() time.Time { return issuedAt }
	token, _, _ := issuer.Issue("usr_1", "fam_1")

	issuer.now = func() time.Time { return issuedAt.Add(2 * time.Minute) }
	if _, err := issuer.Verify(token); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("过期令牌 error = %v", err)
	}
}
