package game

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type NewGame struct {
	Code   string
	HostID string
	Quiz   Quiz
}

type Store interface {
	CreateGame(ctx context.Context, g NewGame) (GameRecord, error)
	GetGameByCode(ctx context.Context, code string) (GameRecord, error)
	MarkStarted(ctx context.Context, gameID string) error
	UpsertPlayer(ctx context.Context, gameID string, userID string, displayName string) error
	FinishGame(ctx context.Context, gameID string, results []PlayerResult) error
	MarkAbandoned(ctx context.Context, gameID string) error
	Ping(ctx context.Context) error
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

const gameColumns = `id::text, code, host_id::text, quiz_snapshot, status, created_at`

func scanGame(row pgx.Row) (GameRecord, error) {
	var g GameRecord
	err := row.Scan(&g.ID, &g.Code, &g.HostID, &g.Quiz, &g.Status, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return GameRecord{}, ErrGameNotFound
	}

	return g, err
}

func (s *PostgresStore) CreateGame(ctx context.Context, g NewGame) (GameRecord, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO games (code, host_id, quiz_id, quiz_title, quiz_snapshot)
		VALUES ($1, $2::uuid, $3, $4, $5)
		RETURNING `+gameColumns,
		g.Code, g.HostID, g.Quiz.ID, g.Quiz.Title, g.Quiz)

	rec, err := scanGame(row)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return GameRecord{}, ErrCodeTaken
	}

	if err != nil {
		return GameRecord{}, fmt.Errorf("create game:%w", err)
	}

	return rec, nil
}

func (s *PostgresStore) GetGameByCode(ctx context.Context, code string) (GameRecord, error) {
	rec, err := scanGame(s.pool.QueryRow(ctx, `
		SELECT `+gameColumns+`
		FROM games
		WHERE code = $1`, code))
	if err != nil {
		return GameRecord{}, fmt.Errorf("get game by code:%w", err)
	}
	return rec, err
}

func (s *PostgresStore) MarkStarted(ctx context.Context, gameID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE games
		SET status = 'in_progress'
		WHERE id = $1`, gameID)
	if err != nil {
		return fmt.Errorf("mark game as started:%w", err)
	}
	return nil
}

func (s *PostgresStore) UpsertPlayer(ctx context.Context, gameID string, userID string, displayName string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO game_players (game_id, user_id, display_name)
		VALUES ($1, $2::uuid, $3)
		ON CONFLICT (game_id, user_id) DO UPDATE SET display_name = EXCLUDED.display_name`, gameID, userID, displayName)
	if err != nil {
		return fmt.Errorf("upsert player:%w", err)
	}
	return nil
}

func (s *PostgresStore) FinishGame(ctx context.Context, gameID string, results []PlayerResult) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("finish game: %w", err)
	}
	defer tx.Rollback(ctx)

	for _, r := range results {
		_, err := tx.Exec(ctx, `
				UPDATE game_players
				SET score = $3, correct_answers = $4, final_rank = $5
				WHERE game_id = $1 AND user_id = $2::uuid`, gameID, r.UserID, r.Score, r.CorrectAnswers, r.Rank)
		if err != nil {
			return fmt.Errorf("finish game: %w", err)
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE games
		SET status = 'finished', finished_at = NOW()
		WHERE id = $1`, gameID)
	if err != nil {
		return fmt.Errorf("finish game: %w", err)
	}

	return tx.Commit(ctx)
}

func (s *PostgresStore) MarkAbandoned(ctx context.Context, gameID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE games
		SET status = 'abandoned', finished_at = NOW()
		WHERE id = $1`, gameID)
	if err != nil {
		return fmt.Errorf("mark game as abandoned: %w", err)
	}
	return nil
}