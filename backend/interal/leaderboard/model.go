package leaderboard

import "context"

type ResultInput struct {
	PlayerName string `json:"player_name"`
	Score      int    `json:"score"`
}

type Result struct {
	ID          string `json:"id"`
	GameID      string `json:"game_id"`
	PlayerName  string `json:"player_name"`
	Score       int    `json:"score"`
	Rank        int    `json:"rank"`
	SubmittedAt string `json:"submitted_at"`
}

type SubmitResultRequest struct {
	Results []ResultInput `json:"results"`
}

type Store interface {
	ReplaceGameResults(ctx context.Context, gameID string, results []ResultInput) ([]Result, error)
	GetGameResults(ctx context.Context, gameID string) ([]Result, error)
	ListGames(ctx context.Context) ([]string, error)
	Ping(ctx context.Context) error
}
