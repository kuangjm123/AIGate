package identity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresSessionStore struct {
	pool *pgxpool.Pool
}

func NewPostgresSessionStore(pool *pgxpool.Pool) *PostgresSessionStore {
	return &PostgresSessionStore{pool: pool}
}

func (s *PostgresSessionStore) CreateSession(ctx context.Context, rec SessionRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO auth_sessions
			(id, family_id, parent_id, user_id, token_hash, expires_at, absolute_expires_at, created_at)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8)`,
		rec.ID, rec.FamilyID, rec.ParentID, rec.UserID, rec.TokenHash,
		rec.ExpiresAt, rec.AbsoluteExpiresAt, rec.CreatedAt)
	return err
}

func (s *PostgresSessionStore) FindSessionByHash(ctx context.Context, tokenHash string) (SessionRecord, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, family_id, COALESCE(parent_id, ''), user_id, token_hash,
		       expires_at, absolute_expires_at, rotated_at, revoked_at, created_at
		FROM auth_sessions
		WHERE token_hash = $1`, tokenHash)

	var (
		rec     SessionRecord
		rotated pgtype.Timestamptz
		revoked pgtype.Timestamptz
	)
	err := row.Scan(&rec.ID, &rec.FamilyID, &rec.ParentID, &rec.UserID, &rec.TokenHash,
		&rec.ExpiresAt, &rec.AbsoluteExpiresAt, &rotated, &revoked, &rec.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionRecord{}, ErrSessionNotFound
	}
	if err != nil {
		return SessionRecord{}, err
	}
	if rotated.Valid {
		t := rotated.Time
		rec.RotatedAt = &t
	}
	if revoked.Valid {
		t := revoked.Time
		rec.RevokedAt = &t
	}
	return rec, nil
}

func (s *PostgresSessionStore) RotateSession(ctx context.Context, oldID string, next SessionRecord) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE auth_sessions
		SET rotated_at = now(), last_seen_at = now()
		WHERE id = $1 AND rotated_at IS NULL AND revoked_at IS NULL AND expires_at > now()`, oldID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrSessionRotated
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_sessions
			(id, family_id, parent_id, user_id, token_hash, expires_at, absolute_expires_at, created_at)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8)`,
		next.ID, next.FamilyID, next.ParentID, next.UserID, next.TokenHash,
		next.ExpiresAt, next.AbsoluteExpiresAt, next.CreatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PostgresSessionStore) RevokeFamily(ctx context.Context, familyID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = now()
		WHERE family_id = $1 AND revoked_at IS NULL`, familyID)
	return err
}

func (s *PostgresSessionStore) FamilyActive(ctx context.Context, familyID string) (bool, error) {
	var active bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM auth_sessions
			WHERE family_id = $1 AND revoked_at IS NULL AND expires_at > now()
		)`, familyID).Scan(&active)
	return active, err
}

var _ SessionStore = (*PostgresSessionStore)(nil)
