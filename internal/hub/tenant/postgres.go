package tenant

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kuangjm123/AIGate/internal/hub/identity"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) CreateTenant(ctx context.Context, id, name, slug, ownerID string) (Tenant, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Tenant{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var createdAt time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO tenants (id, name, slug, plan)
		VALUES ($1, $2, $3, 'team')
		RETURNING created_at`, id, name, slug).Scan(&createdAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Tenant{}, ErrSlugTaken
		}
		return Tenant{}, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships (tenant_id, user_id, role, status)
		VALUES ($1, $2, 'owner', 'active')`, id, ownerID); err != nil {
		return Tenant{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Tenant{}, err
	}
	return Tenant{ID: id, Name: name, Slug: slug, Plan: "team", Role: RoleOwner, CreatedAt: createdAt}, nil
}

func (s *PostgresStore) SlugExists(ctx context.Context, slug string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tenants WHERE slug = $1)`, slug).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) ListForUser(ctx context.Context, userID string) ([]Tenant, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.name, t.slug, t.plan, m.role, t.created_at
		FROM memberships m
		JOIN tenants t ON t.id = m.tenant_id
		WHERE m.user_id = $1 AND m.status = 'active' AND t.status = 'active'
		ORDER BY t.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tenants := []Tenant{}
	for rows.Next() {
		var t Tenant
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.Plan, &t.Role, &t.CreatedAt); err != nil {
			return nil, err
		}
		tenants = append(tenants, t)
	}
	return tenants, rows.Err()
}

func (s *PostgresStore) GetTenant(ctx context.Context, tenantID string) (Tenant, error) {
	var t Tenant
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, slug, plan, created_at FROM tenants WHERE id = $1 AND status = 'active'`,
		tenantID).Scan(&t.ID, &t.Name, &t.Slug, &t.Plan, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, ErrTenantNotFound
	}
	return t, err
}

func (s *PostgresStore) UpdateName(ctx context.Context, tenantID, name string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tenants SET name = $2 WHERE id = $1 AND status = 'active'`, tenantID, name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrTenantNotFound
	}
	return nil
}

func (s *PostgresStore) Membership(ctx context.Context, tenantID, userID string) (Role, error) {
	var role Role
	err := s.pool.QueryRow(ctx, `
		SELECT role FROM memberships
		WHERE tenant_id = $1 AND user_id = $2 AND status = 'active'`, tenantID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotMember
	}
	return role, err
}

func (s *PostgresStore) ListMembers(ctx context.Context, tenantID string) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.email, u.display_name, m.role, m.status, m.created_at
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id = $1
		ORDER BY m.created_at`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Email, &m.Name, &m.Role, &m.Status, &m.JoinedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func (s *PostgresStore) AddMember(ctx context.Context, tenantID, userID string, role Role) (Member, error) {
	var m Member
	err := s.pool.QueryRow(ctx, `
		WITH upsert AS (
			INSERT INTO memberships (tenant_id, user_id, role, status)
			VALUES ($1, $2, $3, 'active')
			ON CONFLICT (tenant_id, user_id)
			DO UPDATE SET role = EXCLUDED.role, status = 'active'
			RETURNING user_id, role, status, created_at
		)
		SELECT u.id, u.email, u.display_name, upsert.role, upsert.status, upsert.created_at
		FROM upsert JOIN users u ON u.id = upsert.user_id`,
		tenantID, userID, role).Scan(&m.UserID, &m.Email, &m.Name, &m.Role, &m.Status, &m.JoinedAt)
	return m, err
}

func (s *PostgresStore) UpdateMemberRole(ctx context.Context, tenantID, userID string, role Role) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE memberships SET role = $3
		WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID, role)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMemberNotFound
	}
	return nil
}

func (s *PostgresStore) RemoveMember(ctx context.Context, tenantID, userID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMemberNotFound
	}
	return nil
}

func (s *PostgresStore) CountOwners(ctx context.Context, tenantID string) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM memberships
		WHERE tenant_id = $1 AND role = 'owner' AND status = 'active'`, tenantID).Scan(&count)
	return count, err
}

func (s *PostgresStore) FindUserIDByEmail(ctx context.Context, email string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE lower(email) = lower($1)`, email).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", identity.ErrUserNotFound
	}
	return id, err
}

func (s *PostgresStore) CreateInvitation(ctx context.Context, rec InvitationRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO invitations (id, tenant_id, email, role, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		rec.ID, rec.TenantID, rec.Email, rec.Role, rec.TokenHash, rec.ExpiresAt, rec.CreatedAt)
	return err
}

func (s *PostgresStore) ListInvitations(ctx context.Context, tenantID string) ([]Invitation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, email, role, expires_at, created_at, accepted_at
		FROM invitations
		WHERE tenant_id = $1
		ORDER BY created_at DESC
		LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now()
	invitations := []Invitation{}
	for rows.Next() {
		var (
			inv      Invitation
			accepted pgtype.Timestamptz
		)
		if err := rows.Scan(&inv.ID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.CreatedAt, &accepted); err != nil {
			return nil, err
		}
		switch {
		case accepted.Valid:
			inv.Status = "accepted"
		case !now.Before(inv.ExpiresAt):
			inv.Status = "expired"
		default:
			inv.Status = "pending"
		}
		invitations = append(invitations, inv)
	}
	return invitations, rows.Err()
}

func (s *PostgresStore) RevokeInvitation(ctx context.Context, tenantID, invitationID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM invitations WHERE tenant_id = $1 AND id = $2`, tenantID, invitationID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInvitationInvalid
	}
	return nil
}

func (s *PostgresStore) FindInvitationByHash(ctx context.Context, tokenHash string) (InvitationRecord, error) {
	var (
		rec      InvitationRecord
		accepted pgtype.Timestamptz
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, tenant_id, email, role, token_hash, expires_at, created_at, accepted_at
		FROM invitations WHERE token_hash = $1`, tokenHash).Scan(
		&rec.ID, &rec.TenantID, &rec.Email, &rec.Role, &rec.TokenHash,
		&rec.ExpiresAt, &rec.CreatedAt, &accepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return InvitationRecord{}, ErrInvitationInvalid
	}
	if err != nil {
		return InvitationRecord{}, err
	}
	if accepted.Valid {
		t := accepted.Time
		rec.AcceptedAt = &t
	}
	return rec, nil
}

func (s *PostgresStore) AcceptInvitation(ctx context.Context, invitationID, tenantID, userID string, role Role) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE invitations SET accepted_at = now()
		WHERE id = $1 AND tenant_id = $2 AND accepted_at IS NULL`, invitationID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInvitationInvalid
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships (tenant_id, user_id, role, status)
		VALUES ($1, $2, $3, 'active')
		ON CONFLICT (tenant_id, user_id) DO NOTHING`, tenantID, userID, role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var _ Store = (*PostgresStore)(nil)
