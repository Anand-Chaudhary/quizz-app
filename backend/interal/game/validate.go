package game

import (
	"fmt"
	"strings"
)

var minTimeLimit = 5

const (
	defaultTimeLimit = 20
	maxTimeLimit     = 120
	maxQuestions     = 100
)

func validateQuiz(q Quiz) (Quiz, error) {
	q.Title = strings.TrimSpace(q.Title)
	if q.Title == "" {
		q.Title = "Untitled Quiz"
	}

	if len(q.Questions) == 0 {
		return Quiz{}, fmt.Errorf("%w: quiz has no questions", ErrQuizInvalid)
	}

	if len(q.Questions) > maxQuestions {
		return Quiz{}, fmt.Errorf("%w: quiz has more than %d questions", ErrQuizInvalid, maxQuestions)
	}

	for i := range q.Questions {
		qq := &q.Questions[i]
		qq.Text = strings.TrimSpace(qq.Text)

		if qq.Text == "" {
			return Quiz{}, fmt.Errorf("%w: question %d has no text", ErrQuizInvalid, i+1)
		}

		if len(qq.Options) < 2 || len(qq.Options) > 4 {
			return Quiz{}, fmt.Errorf("%w: question %d has invalid number of options (%d)", ErrQuizInvalid, i+1, len(qq.Options))
		}

		switch {
		case qq.TimeLimit <= 0:
			qq.TimeLimit = defaultTimeLimit
		case qq.TimeLimit < minTimeLimit:
			qq.TimeLimit = minTimeLimit
		case qq.TimeLimit > maxTimeLimit:
			qq.TimeLimit = maxTimeLimit
		}
	}

	return q, nil
}