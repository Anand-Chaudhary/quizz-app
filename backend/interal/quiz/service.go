package quiz

import (
	"context"
	"fmt"
	"strings"
)

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func validateQuestion(q *QuestionRequest) error {
	q.Prompt = strings.TrimSpace(q.Prompt)
	if len(q.Prompt) == 0 || len(q.Prompt) > 500 {
		return fmt.Errorf("prompt must be between 1 and 500 characters")
	}
	if len(q.Options) != 4 {
		return fmt.Errorf("there must be exactly 4 options")
	}
	for i := range q.Options {
		q.Options[i] = strings.TrimSpace(q.Options[i])
		if q.Options[i] == "" {
			return fmt.Errorf("option %d cannot be empty", i+1)
		}
	}

	if q.CorrectIndex < 0 || q.CorrectIndex > 3 {
		return fmt.Errorf("correct index must be between 0 and 3")
	}
	if q.TimeLimitSec < 5 || q.TimeLimitSec > 120 {
		return fmt.Errorf("time limit must be between 5 and 120 seconds")
	}
	if q.Points < 1 || q.Points > 10000 {
		return fmt.Errorf("points must be between 1 and 10000")
	}
	if q.Position < 0 {
		return fmt.Errorf("position must be non-negative")
	}
	return nil
}

func (s *Service) Create(ctx context.Context, ownerId string, quizId string, req CreateQuizRequest) (Quiz, error) {
	req.Title = strings.TrimSpace(req.Title)
	if len(req.Title) < 3 || len(req.Title) > 120 {
		return Quiz{}, fmt.Errorf("title must be between 3 and 120 characters")
	}
	return s.store.Create(ctx, ownerId, req)
}

func (s *Service) List(ctx context.Context, ownerId string) ([]Quiz, error) {
	return s.store.List(ctx, ownerId)
}

func (s *Service) Get(ctx context.Context, ownerId string, quizId string) (Quiz, error) {
	return s.store.Get(ctx, ownerId, quizId)
}

func (s *Service) Update(ctx context.Context, ownerId string, quizId string, req UpdateQuizRequest) (Quiz, error) {
	if req.Title != "" {
		v := strings.TrimSpace(req.Title)
		if len(v) < 3 || len(v) > 120 {
			return Quiz{}, fmt.Errorf("title must be between 3 and 120 characters")
		}
	}
	return s.store.Update(ctx, ownerId, quizId, req)
}

func (s *Service) Delete(ctx context.Context, ownerId string, quizId string) error {
	return s.store.Delete(ctx, ownerId, quizId)
}

func (s *Service) AddQuestion(ctx context.Context, ownerId string, quizId string, req QuestionRequest) (Question, error) {
	if err := validateQuestion(&req); err != nil {
		return Question{}, err
	}
	return s.store.AddQuestion(ctx, ownerId, quizId, req)
}

func (s *Service) UpdateQuestion(ctx context.Context, ownerId string, quizId string, questionId string, req QuestionRequest) (Question, error) {
	if err := validateQuestion(&req); err != nil {
		return Question{}, err
	}
	return s.store.UpdateQuestion(ctx, ownerId, quizId, questionId, req)
}

func (s *Service) DeleteQuestion(ctx context.Context, ownerId string, quizId string, questionId string) error {
	return s.store.DeleteQuestion(ctx, ownerId, quizId, questionId)
}