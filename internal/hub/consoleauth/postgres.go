package consoleauth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) CreateSession(ctx context.Context, rec SessionRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO web_sessions (id, user_id, token_hash, expires_at, absolute_expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		rec.ID, rec.UserID, rec.TokenHash, rec.ExpiresAt, rec.AbsoluteExpiresAt, rec.CreatedAt)
	return err
}

func (s *PostgresStore) FindSessionByHash(ctx context.Context, tokenHash string) (SessionRecord, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, user_id, token_hash, expires_at, absolute_expires_at, revoked_at, created_at
		FROM web_sessions
		WHERE token_hash = $1`, tokenHash)

	var (
		rec     SessionRecord
		revoked pgtype.Timestamptz
	)
	err := row.Scan(&rec.ID, &rec.UserID, &rec.TokenHash, &rec.ExpiresAt,
		&rec.AbsoluteExpiresAt, &revoked, &rec.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionRecord{}, ErrSessionNotFound
	}
	if err != nil {
		return SessionRecord{}, err
	}
	if revoked.Valid {
		t := revoked.Time
		rec.RevokedAt = &t
	}
	return rec, nil
}

func (s *PostgresStore) TouchSession(ctx context.Context, id string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE web_sessions
		SET expires_at = $2, last_seen_at = now()
		WHERE id = $1 AND revoked_at IS NULL`, id, expiresAt)
	return err
}

func (s *PostgresStore) RevokeSession(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE web_sessions SET revoked_at = now()
		WHERE id = $1 AND revoked_at IS NULL`, id)
	return err
}

var _ Store = (*PostgresStore)(nil)
