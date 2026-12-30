package game

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPQuizClientMapsQuizAPIResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/quizzes/quiz-123" {
			t.Errorf("request path = %q, want /api/v1/quizzes/quiz-123", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer host-token" {
			t.Errorf("authorization = %q, want Bearer host-token", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"quiz-123",
			"title":"Sample",
			"questions":[{
				"prompt":"Question prompt",
				"options":["a","b","c","d"],
				"correct_index":2,
				"time_limit_sec":30
			}]
		}`))
	}))
	defer server.Close()

	client := NewHTTPQuizClient(server.URL)
	got, err := client.GetQuiz(context.Background(), "quiz-123", "host-token")
	if err != nil {
		t.Fatalf("GetQuiz returned error: %v", err)
	}

	if got.ID != "quiz-123" || got.Title != "Sample" || len(got.Questions) != 1 {
		t.Fatalf("GetQuiz returned unexpected quiz: %+v", got)
	}
	question := got.Questions[0]
	if question.Text != "Question prompt" || question.TimeLimit != 30 || question.CorrectIndex != 2 {
		t.Fatalf("GetQuiz returned unexpected question: %+v", question)
	}
}
