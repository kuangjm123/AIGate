package tenant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/kuangjm123/AIGate/internal/hub/identity"
)

type Store interface {
	CreateTenant(ctx context.Context, id, name, slug, ownerID string) (Tenant, error)
	SlugExists(ctx context.Context, slug string) (bool, error)
	ListForUser(ctx context.Context, userID string) ([]Tenant, error)
	GetTenant(ctx context.Context, tenantID string) (Tenant, error)
	UpdateName(ctx context.Context, tenantID, name string) error
	Membership(ctx context.Context, tenantID, userID string) (Role, error)
	ListMembers(ctx context.Context, tenantID string) ([]Member, error)
	AddMember(ctx context.Context, tenantID, userID string, role Role) (Member, error)
	UpdateMemberRole(ctx context.Context, tenantID, userID string, role Role) error
	RemoveMember(ctx context.Context, tenantID, userID string) error
	CountOwners(ctx context.Context, tenantID string) (int, error)
	FindUserIDByEmail(ctx context.Context, email string) (string, error)
	CreateInvitation(ctx context.Context, rec InvitationRecord) error
	ListInvitations(ctx context.Context, tenantID string) ([]Invitation, error)
	RevokeInvitation(ctx context.Context, tenantID, invitationID string) error
	FindInvitationByHash(ctx context.Context, tokenHash string) (InvitationRecord, error)
	AcceptInvitation(ctx context.Context, invitationID, tenantID, userID string, role Role) error
}

type Service struct {
	store Store
	now   func() time.Time
}

func New(store Store) *Service {
	return &Service{store: store, now: time.Now}
}

func (s *Service) Create(ctx context.Context, name, ownerID string) (Tenant, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Tenant{}, ErrInvalidName
	}

	base := slugify(name)
	for i := 0; i < 50; i++ {
		slug := base
		if i > 0 {
			slug = fmt.Sprintf("%s-%d", base, i+1)
		}
		exists, err := s.store.SlugExists(ctx, slug)
		if err != nil {
			return Tenant{}, err
		}
		if exists {
			continue
		}
		tenant, err := s.store.CreateTenant(ctx, newID("ten"), name, slug, ownerID)
		if errors.Is(err, ErrSlugTaken) {
			continue
		}
		return tenant, err
	}
	return Tenant{}, errors.New("无法生成唯一的工作区地址")
}

func (s *Service) ListForUser(ctx context.Context, userID string) ([]Tenant, error) {
	return s.store.ListForUser(ctx, userID)
}

func (s *Service) Get(ctx context.Context, tenantID string) (Tenant, error) {
	return s.store.GetTenant(ctx, tenantID)
}

func (s *Service) UpdateName(ctx context.Context, tenantID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrInvalidName
	}
	return s.store.UpdateName(ctx, tenantID, name)
}

func (s *Service) Membership(ctx context.Context, tenantID, userID string) (Role, error) {
	return s.store.Membership(ctx, tenantID, userID)
}

func (s *Service) ListMembers(ctx context.Context, tenantID string) ([]Member, error) {
	return s.store.ListMembers(ctx, tenantID)
}

// AddMember 按邮箱添加成员：已注册用户直接加入，否则生成邀请。
func (s *Service) AddMember(ctx context.Context, tenantID, email string, role Role, actorRole Role) (AddResult, error) {
	if !role.Valid() {
		return AddResult{}, ErrInvalidRole
	}
	if role == RoleOwner && !actorRole.IsOwner() {
		return AddResult{}, ErrInvalidRole
	}

	normalized, err := normalizeEmail(email)
	if err != nil {
		return AddResult{}, err
	}

	userID, err := s.store.FindUserIDByEmail(ctx, normalized)
	if err == nil {
		member, addErr := s.store.AddMember(ctx, tenantID, userID, role)
		if addErr != nil {
			return AddResult{}, addErr
		}
		return AddResult{Kind: AddKindMember, Member: &member}, nil
	}
	if !errors.Is(err, identity.ErrUserNotFound) {
		return AddResult{}, err
	}

	token, hash, err := newInvitationToken()
	if err != nil {
		return AddResult{}, err
	}
	now := s.now()
	rec := InvitationRecord{
		ID:        newID("inv"),
		TenantID:  tenantID,
		Email:     normalized,
		Role:      role,
		TokenHash: hash,
		ExpiresAt: now.Add(InvitationTTL),
		CreatedAt: now,
	}
	if err := s.store.CreateInvitation(ctx, rec); err != nil {
		return AddResult{}, err
	}

	inv := Invitation{
		ID:        rec.ID,
		Email:     rec.Email,
		Role:      rec.Role,
		Status:    "pending",
		ExpiresAt: rec.ExpiresAt,
		CreatedAt: rec.CreatedAt,
	}
	return AddResult{Kind: AddKindInvitation, Invitation: &inv, Token: token}, nil
}

func (s *Service) UpdateRole(ctx context.Context, tenantID, userID string, role Role) error {
	if !role.Valid() {
		return ErrInvalidRole
	}
	current, err := s.store.Membership(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if current.IsOwner() && !role.IsOwner() {
		owners, err := s.store.CountOwners(ctx, tenantID)
		if err != nil {
			return err
		}
		if owners <= 1 {
			return ErrLastOwner
		}
	}
	return s.store.UpdateMemberRole(ctx, tenantID, userID, role)
}

func (s *Service) RemoveMember(ctx context.Context, tenantID, userID string) error {
	current, err := s.store.Membership(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if current.IsOwner() {
		owners, err := s.store.CountOwners(ctx, tenantID)
		if err != nil {
			return err
		}
		if owners <= 1 {
			return ErrLastOwner
		}
	}
	return s.store.RemoveMember(ctx, tenantID, userID)
}

func (s *Service) ListInvitations(ctx context.Context, tenantID string) ([]Invitation, error) {
	return s.store.ListInvitations(ctx, tenantID)
}

func (s *Service) RevokeInvitation(ctx context.Context, tenantID, invitationID string) error {
	return s.store.RevokeInvitation(ctx, tenantID, invitationID)
}

// AcceptInvitation 接受邀请。要求登录账号已验证邮箱，且与邀请邮箱一致。
func (s *Service) AcceptInvitation(ctx context.Context, token string, user identity.User) (Tenant, error) {
	if token == "" {
		return Tenant{}, ErrInvitationInvalid
	}
	rec, err := s.store.FindInvitationByHash(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, ErrInvitationInvalid) {
			return Tenant{}, ErrInvitationInvalid
		}
		return Tenant{}, err
	}
	if rec.AcceptedAt != nil || !s.now().Before(rec.ExpiresAt) {
		return Tenant{}, ErrInvitationInvalid
	}
	if !user.EmailVerified {
		return Tenant{}, ErrEmailNotVerified
	}
	if !strings.EqualFold(user.Email, rec.Email) {
		return Tenant{}, ErrEmailMismatch
	}

	if err := s.store.AcceptInvitation(ctx, rec.ID, rec.TenantID, user.ID, rec.Role); err != nil {
		return Tenant{}, err
	}
	return s.store.GetTenant(ctx, rec.TenantID)
}

func normalizeEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Name != "" || addr.Address != trimmed {
		return "", identity.ErrInvalidEmail
	}
	return strings.ToLower(addr.Address), nil
}

func slugify(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "team"
	}
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}
	return slug
}

func newID(prefix string) string {
	b := make([]byte, 9)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand 不可用: " + err.Error())
	}
	return prefix + "_" + hex.EncodeToString(b)
}

func newInvitationToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
