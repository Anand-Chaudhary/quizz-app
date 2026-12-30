package game

import (
	"context"
	"errors"
	"testing"
)

type quizClientFunc func(context.Context, string, string) (Quiz, error)

func (f quizClientFunc) GetQuiz(ctx context.Context, quizID, bearerToken string) (Quiz, error) {
	return f(ctx, quizID, bearerToken)
}

func TestCreateGamePassesQuizIDAndPreservesQuizClientErrors(t *testing.T) {
	clientErr := ErrQuizNotFound
	client := quizClientFunc(func(_ context.Context, quizID, bearerToken string) (Quiz, error) {
		if quizID != "quiz-123" {
			t.Errorf("quiz ID = %q, want quiz-123", quizID)
		}
		if bearerToken != "host-token" {
			t.Errorf("bearer token = %q, want host-token", bearerToken)
		}
		return Quiz{}, clientErr
	})

	service := NewService(nil, client, nil)
	_, err := service.CreateGame(context.Background(), "host-123", "host-token", "quiz-123")
	if !errors.Is(err, ErrQuizNotFound) {
		t.Fatalf("CreateGame error = %v, want ErrQuizNotFound", err)
	}
	if errors.Is(err, ErrQuizInvalid) {
		t.Fatalf("CreateGame incorrectly wrapped quiz lookup error as ErrQuizInvalid: %v", err)
	}
}
