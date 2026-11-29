package tenant

import (
	"errors"
	"fmt"
	"time"
)

type Role string

const (
	RoleOwner   Role = "owner"
	RoleAdmin   Role = "admin"
	RoleMember  Role = "member"
	RoleBilling Role = "billing"
	RoleViewer  Role = "viewer"
)

var (
	ErrTenantNotFound    = errors.New("tenant_not_found")
	ErrMemberNotFound    = errors.New("member_not_found")
	ErrNotMember         = errors.New("not_a_member")
	ErrLastOwner         = errors.New("last_owner")
	ErrInvalidRole       = errors.New("invalid_role")
	ErrInvalidName       = errors.New("invalid_name")
	ErrInvitationInvalid = errors.New("invitation_invalid")
	ErrEmailMismatch     = errors.New("email_mismatch")
	ErrEmailNotVerified  = errors.New("email_not_verified")
	ErrSlugTaken         = errors.New("slug_taken")
)

func ParseRole(s string) (Role, error) {
	role := Role(s)
	if !role.Valid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidRole, s)
	}
	return role, nil
}

func (r Role) Valid() bool {
	switch r {
	case RoleOwner, RoleAdmin, RoleMember, RoleBilling, RoleViewer:
		return true
	}
	return false
}

// ConsoleAllowed 表示该角色可以登录 Web 控制台。Member 只能使用 Agent 客户端。
func (r Role) ConsoleAllowed() bool {
	return r.Valid() && r != RoleMember
}

func (r Role) CanManageMembers() bool {
	return r == RoleOwner || r == RoleAdmin
}

func (r Role) CanManageTenant() bool {
	return r == RoleOwner || r == RoleAdmin
}

func (r Role) IsOwner() bool {
	return r == RoleOwner
}

type Tenant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Plan      string    `json:"plan"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type Member struct {
	UserID   string    `json:"userId"`
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	Role     Role      `json:"role"`
	Status   string    `json:"status"`
	JoinedAt time.Time `json:"joinedAt"`
}

type Invitation struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      Role      `json:"role"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

type InvitationRecord struct {
	ID         string
	TenantID   string
	Email      string
	Role       Role
	TokenHash  string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	AcceptedAt *time.Time
}

const (
	InvitationTTL = 7 * 24 * time.Hour

	AddKindMember     = "member"
	AddKindInvitation = "invitation"
)

// AddResult 描述“添加成员”的结果：直接加入，或生成邀请。
type AddResult struct {
	Kind       string      `json:"kind"`
	Member     *Member     `json:"member,omitempty"`
	Invitation *Invitation `json:"invitation,omitempty"`
	Token      string      `json:"-"`
}
