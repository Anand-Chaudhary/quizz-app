package quiz

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	Create(ctx context.Context, ownerId string, req CreateQuizRequest) (Quiz, error)
	List(ctx context.Context, ownerId string) ([]Quiz, error)
	Get(ctx context.Context, ownerId string, quizId string) (Quiz, error)
	Update(ctx context.Context, ownerId string, quizId string, req UpdateQuizRequest) (Quiz, error)
	Delete(ctx context.Context, ownerId string, quizId string) error

	AddQuestion(ctx context.Context, ownerId string, quizId string, req QuestionRequest) (Question, error)
	UpdateQuestion(ctx context.Context, ownerId string, quizId string, questionId string, req QuestionRequest) (Question, error)
	DeleteQuestion(ctx context.Context, ownerId string, quizId string, questionId string) error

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

func (s *PostgresStore) Create(ctx context.Context, ownerId string, req CreateQuizRequest) (Quiz, error) {
	var quiz Quiz
	err := s.pool.QueryRow(ctx, `
			INSERT INTO quizzes (owner_id, title, description)
			VALUES ($1, $2, $3)
			RETURNING id, owner_id, title, description, is_published, created_at, updated_at
		`, ownerId, req.Title, req.Description).Scan(
		&quiz.ID,
		&quiz.OwnerID,
		&quiz.Title,
		&quiz.Description,
		&quiz.IsPublished,
		&quiz.CreatedAt,
		&quiz.UpdatedAt,
	)
	if err != nil {
		return Quiz{}, err
	}
	quiz.Questions = []Question{}
	return quiz, nil
}

func (s *PostgresStore) List(ctx context.Context, ownerId string) ([]Quiz, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, owner_id, title, description, is_published, created_at, updated_at
		FROM quizzes
		WHERE owner_id = $1
		ORDER BY created_at DESC
	`, ownerId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	quizzes := make([]Quiz, 0)

	for rows.Next() {
		var quiz Quiz
		err := rows.Scan(
			&quiz.ID,
			&quiz.OwnerID,
			&quiz.Title,
			&quiz.Description,
			&quiz.IsPublished,
			&quiz.CreatedAt,
			&quiz.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		quiz.Questions = []Question{}
		quizzes = append(quizzes, quiz)
	}

	return quizzes, nil
}

func (s *PostgresStore) Get(ctx context.Context, ownerId string, quizId string) (Quiz, error) {
	var quiz Quiz

	err := s.pool.QueryRow(ctx, `
		SELECT id, owner_id, title, description, is_published, created_at, updated_at
		FROM quizzes
		WHERE id = $1 AND owner_id = $2
	`, quizId, ownerId).Scan(
		&quiz.ID,
		&quiz.OwnerID,
		&quiz.Title,
		&quiz.Description,
		&quiz.IsPublished,
		&quiz.CreatedAt,
		&quiz.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return Quiz{}, ErrNotFound
	}

	if err != nil {
		return Quiz{}, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, quiz_id, prompt, options, correct_index, time_limit_sec, points, position, created_at, updated_at
		FROM quiz_questions
		WHERE quiz_id = $1
		ORDER BY position
	`, quizId)

	if err != nil {
		return Quiz{}, err
	}
	defer rows.Close()

	quiz.Questions = []Question{}
	for rows.Next() {
		var question Question
		err := rows.Scan(
			&question.ID,
			&question.QuizID,
			&question.Prompt,
			&question.Options,
			&question.CorrectIndex,
			&question.TimeLimitSec,
			&question.Points,
			&question.Position,
			&question.CreatedAt,
			&question.UpdatedAt,
		)
		if err != nil {
			return Quiz{}, err
		}

		quiz.Questions = append(quiz.Questions, question)
	}
	return quiz, nil
}

func (s *PostgresStore) Update(ctx context.Context, ownerId string, quizId string, req UpdateQuizRequest) (Quiz, error) {
	var quiz Quiz

	err := s.pool.QueryRow(ctx, `
		UPDATE quizzes
		SET
			 title = $1, description = $2, is_published = $3, updated_at = NOW()
		WHERE id = $4 AND owner_id = $5
		RETURNING id, owner_id, title, description, is_published, created_at, updated_at
	`, req.Title, req.Description, req.IsPublished, quizId, ownerId).Scan(
		&quiz.ID,
		&quiz.OwnerID,
		&quiz.Title,
		&quiz.Description,
		&quiz.IsPublished,
		&quiz.CreatedAt,
		&quiz.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return Quiz{}, ErrNotFound
	}

	if err != nil {
		return Quiz{}, err
	}

	quiz.Questions = []Question{}
	return quiz, nil
}

func (s *PostgresStore) Delete(ctx context.Context, ownerId string, quizId string) error {
	result, err := s.pool.Exec(ctx, `
			DELETE FROM quizzes
			WHERE id = $1 AND owner_id = $2
		`, quizId, ownerId)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *PostgresStore) AddQuestion(ctx context.Context, ownerId string, quizId string, req QuestionRequest) (Question, error) {
	optionsJSON, err := json.Marshal(req.Options)
	if err != nil {
		return Question{}, err
	}

	var question Question
	err = s.pool.QueryRow(ctx, `
		INSERT INTO quiz_questions (quiz_id, prompt, options, correct_index, time_limit_sec, points, position)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, quiz_id, prompt, options, correct_index, time_limit_sec, points, position, created_at, updated_at
	`, quizId, req.Prompt, optionsJSON, req.CorrectIndex, req.TimeLimitSec, req.Points, req.Position).Scan(
		&question.ID,
		&question.QuizID,
		&question.Prompt,
		&optionsJSON,
		&question.CorrectIndex,
		&question.TimeLimitSec,
		&question.Points,
		&question.Position,
		&question.CreatedAt,
		&question.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows){
		return Question{}, ErrNotFound
	}

	if err != nil {
		return Question{}, err
	}

	if err := json.Unmarshal(optionsJSON, &question.Options); err != nil {
		return Question{}, err
	}

	return question, nil
}

func (s *PostgresStore) UpdateQuestion(ctx context.Context, ownerId string, quizId string, questionId string, req QuestionRequest) (Question, error) {
	optionsJSON, err := json.Marshal(req.Options)
	if err != nil {
		return Question{}, err
	}

	var question Question

	err = s.pool.QueryRow(ctx, `
		UPDATE quiz_questions
		SET prompt = $1, options = $2, correct_index = $3, time_limit_sec = $4, points = $5, position = $6, updated_at = NOW()
		WHERE id = $7 AND quiz_id = $8
		RETURNING id, quiz_id, prompt, options, correct_index, time_limit_sec, points, position, created_at, updated_at
	`, req.Prompt, optionsJSON, req.CorrectIndex, req.TimeLimitSec, req.Points, req.Position, questionId, quizId).Scan(
		&question.ID,
		&question.QuizID,
		&question.Prompt,
		&optionsJSON,
		&question.CorrectIndex,
		&question.TimeLimitSec,
		&question.Points,
		&question.Position,
		&question.CreatedAt,
		&question.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Question{}, ErrNotFound
	}
	if err != nil {
		return Question{}, err
	}

	if err := json.Unmarshal(optionsJSON, &question.Options); err != nil {
		return Question{}, err
	}

	return question, nil
}

func (s *PostgresStore) DeleteQuestion(ctx context.Context, ownerId string, quizId string, questionId string) error {
	result, err := s.pool.Exec(ctx, `
		DELETE FROM quiz_questions
		WHERE id = $1 AND quiz_id = $2
	`, questionId, quizId)

	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return ErrNotFound
	}


	return nil
}