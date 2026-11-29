package identity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) CreateUser(ctx context.Context, p CreateUserParams) (User, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, password_updated_at, email_verified_at)
		VALUES ($1, $2, $3, $4, now(), $5)
		RETURNING id, email, display_name, email_verified_at IS NOT NULL, created_at`,
		p.ID, p.Email, p.Name, p.PasswordHash, p.EmailVerifiedAt)

	user, err := scanUser(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	return user, nil
}

func (s *PostgresStore) FindUserByEmail(ctx context.Context, email string) (User, string, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, email, display_name, email_verified_at IS NOT NULL, created_at, COALESCE(password_hash, '')
		FROM users
		WHERE lower(email) = lower($1)`, email)

	var (
		user User
		hash string
	)
	err := row.Scan(&user.ID, &user.Email, &user.Name, &user.EmailVerified, &user.CreatedAt, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrUserNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	return user, hash, nil
}

func (s *PostgresStore) FindUserByID(ctx context.Context, id string) (User, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, email, display_name, email_verified_at IS NOT NULL, created_at
		FROM users
		WHERE id = $1`, id)

	user, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, err
	}
	return user, nil
}

func scanUser(row pgx.Row) (User, error) {
	var user User
	err := row.Scan(&user.ID, &user.Email, &user.Name, &user.EmailVerified, &user.CreatedAt)
	return user, err
}
