package leaderboard

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

const resultColumns = `id::text, game_id::text, player_name::text, score::int, rank::int, submitted_at::timestamptz`

func scanResult(row pgx.Row) (Result, error) {
	var r Result
	err := row.Scan(&r.ID, &r.GameID, &r.PlayerName, &r.Score, &r.Rank, &r.SubmittedAt)
	return r, err
}

func (s *PostgresStore) ReplaceGameResults(ctx context.Context, gameID string, results []ResultInput) ([]Result, error) {
	txt, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin result replacement: %w", err)
	}
	defer func() { _ = txt.Rollback(ctx) }()

	if _, err = txt.Exec(ctx, `DELETE FROM game_results WHERE game_id=$1::uuid`, gameID); err != nil {
		return nil, fmt.Errorf("delete existing results: %w", err)
	}

	out := make([]Result, 0, len(results))
	for i, input := range results {
		item, insertErr := scanResult(txt.QueryRow(ctx, `INSERT INTO game_results(game_id, player_name, score, rank) VALUES($1::uuid,$2,$3,$4) RETURNING`+resultColumns, gameID, input.PlayerName, input.Score, i+1))
		if insertErr != nil {
			return nil, fmt.Errorf("insert result: %w", insertErr)
		}
		out = append(out, item)
	}
	if err = txt.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit result replacement: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) GetGameResults(ctx context.Context, gameID string) ([]Result, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+resultColumns+` FROM game_results WHERE game_id=$1::uuid ORDER BY rank ASC`, gameID)
	if err != nil {
		return nil, fmt.Errorf("query game results: %w", err)
	}
	defer rows.Close()

	out := make([]Result, 0)
	for rows.Next(){
		item, e := scanResult(rows)
		if e != nil {
			return nil, fmt.Errorf("scan result: %w", e)
		}
		out = append(out, item)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate results: %w", rows.Err())
	}
	return out, nil
}

func (s *PostgresStore) ListGames(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT game_id::text FROM game_results GROUP BY game_id ORDER BY max(submitted_at) DESC`)
	if err != nil {
		return nil, fmt.Errorf("query games: %w", err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var gameID string
		if err = rows.Scan(&gameID); err != nil {
			return nil, fmt.Errorf("scan game ID: %w", err)
		}
		out = append(out, gameID)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate games: %w", rows.Err())
	}
	return out, nil
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}