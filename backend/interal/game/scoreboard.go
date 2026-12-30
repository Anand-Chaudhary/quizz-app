package game

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type ScoreEntry struct {
	Rank           int    `json:"rank"`
	UserId         string `json:"user_id"`
	Name           string `json:"name"`
	Score          int    `json:"score"`
	CorrectAnswers int    `json:"correct_answers"`
}

type Scoreboard interface {
	Set(ctx context.Context, gameID string, entries []ScoreEntry) error
	Top(ctx context.Context, gameID string, n int) ([]ScoreEntry, error)
}

type NopScoreboard struct{}

func (NopScoreboard) Set(context.Context, string, []ScoreEntry) error {
	return nil
}

func (NopScoreboard) Top(context.Context, string, int) ([]ScoreEntry, error) {
	return []ScoreEntry{}, nil
}

const scoreboardTTL = 24 * time.Hour

type RedisScoreboard struct {
	rdb *redis.Client
}

// RedisScorebooard is kept as an alias for source compatibility.
type RedisScorebooard = RedisScoreboard

func NewRedisScoreboard(rdb *redis.Client, url string) (*RedisScoreboard, error) {
	owned := rdb == nil
	if rdb == nil {
		opt, err := redis.ParseURL(url)
		if err != nil {
			return nil, fmt.Errorf("redis url: %w", err)
		}
		rdb = redis.NewClient(opt)
	}

	if err := rdb.Ping(context.Background()).Err(); err != nil {
		if owned {
			rdb.Close()
		}
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &RedisScoreboard{rdb: rdb}, nil
}

func scoresKey(gameID string) string { return "game:" + gameID + ":scores" }
func namesKey(gameID string) string  { return "game:" + gameID + ":names" }
func correctAnswersKey(gameID string) string {
	return "game:" + gameID + ":correct_answers"
}

func (s *RedisScoreboard) Set(ctx context.Context, gameID string, entries []ScoreEntry) error {
	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, scoresKey(gameID), namesKey(gameID), correctAnswersKey(gameID))
	for _, e := range entries {
		pipe.ZAdd(ctx, scoresKey(gameID), redis.Z{
			Score:  float64(e.Score),
			Member: e.UserId,
		})
		pipe.HSet(ctx, namesKey(gameID), e.UserId, e.Name)
		pipe.HSet(ctx, correctAnswersKey(gameID), e.UserId, e.CorrectAnswers)
	}
	pipe.Expire(ctx, scoresKey(gameID), scoreboardTTL)
	pipe.Expire(ctx, namesKey(gameID), scoreboardTTL)
	pipe.Expire(ctx, correctAnswersKey(gameID), scoreboardTTL)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("set scoreboard: %w", err)
	}
	return nil
}

func (s *RedisScoreboard) Top(ctx context.Context, gameID string, n int) ([]ScoreEntry, error) {
	if n <= 0 {
		return []ScoreEntry{}, nil
	}

	zs, err := s.rdb.ZRevRangeWithScores(ctx, scoresKey(gameID), 0, int64(n-1)).Result()
	if err != nil {
		return nil, fmt.Errorf("get scoreboard: %w", err)
	}

	out := make([]ScoreEntry, 0, len(zs))
	for i, z := range zs {
		id, ok := z.Member.(string)
		if !ok {
			id = fmt.Sprint(z.Member)
		}

		name, err := s.rdb.HGet(ctx, namesKey(gameID), id).Result()
		if err != nil && err != redis.Nil {
			return nil, fmt.Errorf("get scoreboard name: %w", err)
		}

		correctAnswers := 0
		correctAnswersText, err := s.rdb.HGet(ctx, correctAnswersKey(gameID), id).Result()
		if err != nil && err != redis.Nil {
			return nil, fmt.Errorf("get scoreboard correct answers: %w", err)
		}
		if err == nil {
			correctAnswers, err = strconv.Atoi(correctAnswersText)
			if err != nil {
				return nil, fmt.Errorf("parse scoreboard correct answers: %w", err)
			}
		}

		out = append(out, ScoreEntry{
			Rank:           i + 1,
			UserId:         id,
			Name:           name,
			Score:          int(z.Score),
			CorrectAnswers: correctAnswers,
		})
	}
	return out, nil
}

func (s *RedisScoreboard) Close() error {
	if s == nil || s.rdb == nil {
		return nil
	}
	return s.rdb.Close()
}
