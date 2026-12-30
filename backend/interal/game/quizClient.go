package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type QuizClient interface {
	GetQuiz(ctx context.Context, quizID, bearerToken string) (Quiz, error)
}

type quizResponse struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Questions []struct {
		Prompt       string   `json:"prompt"`
		Options      []string `json:"options"`
		CorrectIndex int      `json:"correct_index"`
		TimeLimitSec int      `json:"time_limit_sec"`
	} `json:"questions"`
}

func (r quizResponse) toQuiz() Quiz {
	q := Quiz{ID: r.ID, Title: r.Title}
	for _, question := range r.Questions {
		q.Questions = append(q.Questions, Question{
			Text:         question.Prompt,
			Options:      question.Options,
			CorrectIndex: question.CorrectIndex,
			TimeLimit:    question.TimeLimitSec,
		})
	}
	return q
}

type HTTPQuizClient struct {
	baseURL string
	http    *http.Client
}

func NewHTTPQuizClient(baseURL string) *HTTPQuizClient {
	return &HTTPQuizClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *HTTPQuizClient) GetQuiz(ctx context.Context, quizID, bearerToken string) (Quiz, error) {
	endpoint := c.baseURL + "/api/v1/quizzes/" + url.PathEscape(quizID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)

	if err != nil {
		return Quiz{}, err
	}

	req.Header.Set("Accept", "application/json")

	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return Quiz{}, fmt.Errorf("%w: %v", ErrQuizUnavailable, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Quiz{}, ErrQuizNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return Quiz{}, ErrQuizForbidden
	case resp.StatusCode >= 500:
		return Quiz{}, fmt.Errorf("%w: server error %d", ErrQuizUnavailable, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return Quiz{}, fmt.Errorf("%w: unexpected status code %d", ErrQuizUnavailable, resp.StatusCode)
	}

	var body quizResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Quiz{}, fmt.Errorf("%w: failed to decode response body: %v", ErrQuizUnavailable, err)
	}

	q := body.toQuiz()
	if q.ID == "" {
		q.ID = quizID
	}

	return q, nil
}

type SampleQuizClient struct {}

func (SampleQuizClient) GetQuiz(_ context.Context, quizID, _ string) (Quiz, error) {
	if quizID == "" {
		return Quiz{}, errors.New("quiz id is required")
	}

	return Quiz{
		ID:   quizID,
		Title: "Sample Quiz",
		Questions: []Question{
			{
				Text:         "What is the capital of France?",
				Options:      []string{"Berlin", "Madrid", "Paris", "Rome"},
				CorrectIndex: 2,
				TimeLimit:    30,
			},
			{
				Text:         "What is 2 + 2?",
				Options:      []string{"3", "4", "5"},
				CorrectIndex: 1,
				TimeLimit:    15,
			},
			{
				Text:         "Which planet is known as the Red Planet?",
				Options:      []string{"Earth", "Mars", "Jupiter", "Venus"},
				CorrectIndex: 1,
				TimeLimit:    20,
			},
		},
	}, nil
}
