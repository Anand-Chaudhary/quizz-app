package leaderboard

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type Service struct {
	store Store
}

var gameIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Submit(ctx context.Context, gameID string, req SubmitResultRequest) ([]Result, error) {
	if !gameIDPattern.MatchString(gameID) {
		return nil, fmt.Errorf("%w: gameID must be a UUID", ErrBadID)
	}
	if len(req.Results) < 1 || len(req.Results) > 500 {
		return nil, fmt.Errorf("%w: results must contain 1 to 500 players", ErrInvalid)
	}

	seen := make(map[string]struct{}, len(req.Results))
	for i := range req.Results {
		req.Results[i].PlayerName = strings.TrimSpace(req.Results[i].PlayerName)
		name := strings.ToLower(req.Results[i].PlayerName)

		if len(req.Results[i].PlayerName) < 1 || len(req.Results[i].PlayerName) > 50 {
			return nil, fmt.Errorf("%w: player_name must be 1 to 50 characters", ErrInvalid)
		}
		if req.Results[i].Score < 0 {
			return nil, fmt.Errorf("%w: score cannot be negative", ErrInvalid)
		}
		if _, ok := seen[name]; ok {
			return nil, fmt.Errorf("%w: player names must be unique within a game", ErrInvalid)
		}
		seen[name] = struct{}{}
	}

	// Stable sorting makes equal-score ranks deterministic and preserves input order for ties.
	sort.SliceStable(req.Results, func(i, j int) bool {
		return req.Results[i].Score > req.Results[j].Score
	})

	return s.store.ReplaceGameResults(ctx, gameID, req.Results)
}

func (s *Service) Get(ctx context.Context, id string) ([]Result, error) {
	if !gameIDPattern.MatchString(id) {
		return nil, fmt.Errorf("%w: gameID must be a UUID", ErrBadID)
	}
	return s.store.GetGameResults(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]string, error) {
	return s.store.ListGames(ctx)
}
