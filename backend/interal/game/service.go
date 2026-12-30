package game

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type Service struct {
	store   Store
	quizzes QuizClient
	hub     *Hub
}

func NewService(store Store, quizzes QuizClient, hub *Hub) *Service {
	return &Service{
		store:   store,
		quizzes: quizzes,
		hub:     hub,
	}
}

func (s *Service) CreateGame(ctx context.Context, hostID, hostToken, quizID string) (GameInfo, error) {
	quizID = strings.TrimSpace(quizID)
	if quizID == "" {
		return GameInfo{}, fmt.Errorf("%w: quiz_id is required", ErrQuizInvalid)
	}

	quiz, err := s.quizzes.GetQuiz(ctx, hostToken, quizID)
	if err != nil {
		return GameInfo{}, fmt.Errorf("%w: %v", ErrQuizInvalid, err)
	}

	if quiz.ID == "" {
		quiz.ID = quizID
	}

	quiz, err = validateQuiz(quiz)
	if err != nil {
		return GameInfo{}, fmt.Errorf("%w: %v", ErrQuizInvalid, err)
	}

	for attempt := 0; attempt < 5; attempt++ {
		code, err := NewJoinCode()
		if err != nil {
			return GameInfo{}, fmt.Errorf("failed to generate join code: %v", err)
		}
		rec, err := s.store.CreateGame(ctx, NewGame{Code: code, HostID: hostID, Quiz: quiz})
		if errors.Is(err, ErrCodeTaken){
			continue
		}
		if err != nil {
			return GameInfo{}, fmt.Errorf("failed to create game: %v", err)
		}
		s.hub.Open(rec)
		return infoFromRecord(rec, 0), nil
	}
	return GameInfo{}, errors.New("could not generate a unique joining code")
}

func (s *Service) Info(ctx context.Context, code string) (GameInfo, error) {
	if room, ok := s.hub.Lookup(code); ok {
		status, players := room.Info()
		rec := room.game
		info := infoFromRecord(rec, players)
		info.Status = status
		return info, nil
	}
	rec, err := s.store.GetGameByCode(ctx, code)
	if err != nil {
		return GameInfo{}, err
	}
	return infoFromRecord(rec, 0), nil
}

func infoFromRecord(rec GameRecord, players int) GameInfo {
	return GameInfo{
		ID: rec.ID, 
		Code: rec.Code,
		Status: rec.Status,
		QuizTitle: rec.Quiz.Title,
		TotalQuestions: len(rec.Quiz.Questions),
		Players: players,
	}
}