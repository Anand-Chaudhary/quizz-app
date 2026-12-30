package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	CreateUser(ctx context.Context, email, displayName, passwordHash string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByID(ctx context.Context, id string) (User, error)

	SaveRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt int64) error
	ConsumeRefreshToken(ctx context.Context, tokenHash string) (userId string, err error)
	RevokeRefreshToken(ctx context.Context, tokenHash string) error

	Ping(ctx context.Context) error
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

var _ Store = (*PostgresStore)(nil)

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

const userColumns = "id, email, display_name, password_hash, role, created_at"

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}

	return u, err
}

func (s *PostgresStore) CreateUser(
	ctx context.Context,
	email, displayName, passwordHash string,
) (User, error) {
	row := s.pool.QueryRow(ctx,
		`INSERT INTO users (email, display_name, password_hash)
		VALUES ($1, $2, $3)
		RETURNING `+userColumns,
		email, displayName, passwordHash,
	)
	u, err := scanUser(row)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return User{}, ErrEmailTaken
	}

	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}

	return u, nil
}

func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE email = $1`,
		email,
	))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return User{}, fmt.Errorf("get user by email: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) GetUserByID(ctx context.Context, id string) (User, error) {
	u, err := scanUser(s.pool.QueryRow(
		ctx,
		`SELECT `+userColumns+` FROM users WHERE id = $1`,
		id,
	))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return User{}, fmt.Errorf("get user by ID: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) SaveRefreshToken(
	ctx context.Context,
	userID, tokenHash string,
	expiresAt int64,
) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, to_timestamp($3))`,
		userID, tokenHash, expiresAt,
	)

	if err != nil {
		return fmt.Errorf("save refresh token: %w", err)
	}
	return nil
}

func (s *PostgresStore) ConsumeRefreshToken(ctx context.Context, tokenHash string) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx,
		`UPDATE refresh_tokens
		SET revoked_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()
		RETURNING user_id::text`, tokenHash).Scan(&userID)

	if err == nil {
		return userID, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("consume refresh token: %w", err)
	}

	var owner string
	err = s.pool.QueryRow(ctx,
		`SELECT user_id::text FROM refresh_tokens WHERE token_hash = $1 AND revoked_at IS NOT NULL`, tokenHash).Scan(&owner)

	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidToken
	}

	if err != nil {
		return "", fmt.Errorf("consume refresh token: %w", err)
	}

	_, err = s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		WHERE user_id = $1::uuid AND revoked_at IS NULL`, owner)

	if err != nil {
		return "", fmt.Errorf("consume refresh token: %w", err)
	}
	return "", ErrTokenReused
}

func (s *PostgresStore) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}

	return nil
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}
