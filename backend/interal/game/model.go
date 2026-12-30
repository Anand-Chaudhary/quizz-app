package game

import "time"

type Status string

const (
	StatusLobby      Status = "lobby"
	StatusInProgress Status = "in_progress"
	StatusFinished   Status = "finished"
	StatusAbandoned  Status = "abandoned"
)

type Question struct {
	Text         string   `json:"text"`
	Options      []string `json:"options"`
	CorrectIndex int      `json:"correct_index"`
	TimeLimit    int      `json:"time_limit_seconds"`
}

type Quiz struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Questions []Question `json:"questions"`
}

type GameRecord struct {
	ID        string
	Code      string
	HostID    string
	Quiz      Quiz
	Status    Status
	CreatedAt time.Time
}

type GameInfo struct {
	ID             string `json:"id"`
	Code           string `json:"code"`
	Status         Status `json:"status"`
	QuizTitle      string `json:"quiz_title"`
	TotalQuestions int    `json:"total_questions"`
	Players        int    `json:"players"`
}

type PlayerResult struct {
	UserID         string `json:"user_id"`
	DisplayName    string `json:"display_name"`
	Score          int    `json:"score"`
	Rank           int    `json:"rank"`
	CorrectAnswers int    `json:"correct_answers"`
}
