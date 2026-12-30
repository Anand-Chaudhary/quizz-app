package game

type ClientMessage struct {
	Type string `json:"type"`
	Index int    `json:"index"`
	Option string `json:"option"`
}

const (
	msgWelcome = "welcome"
	msgLobby = "lobby"
	msgQuestion = "question"
	msgAck = "answer_ack"
	msgProgress = "progress"
	msgReveal = "reveal"
	msgFinished = "finished"
	msgError = "error"
)

type youView struct {
	UserID string `json:"user_id"`
	Name string `json:"name"`
	Host bool `json:"host"`
}

type gameView struct {
	Code string `json:"code"`
	Status Status `json:"status"`
	QuizTitle string `json:"quiz_title"`
	TotalQuestions int `json:"total_questions"`
}

type welcomeMsg struct {
	Type string `json:"type"`
	You youView `json:"you"`
	Game gameView `json:"game"`
}

type playerView struct {
	UserID string `json:"user_id"`
	Name string `json:"name"`
	Connected bool `json:"connected"`
}

type lobbyMsg struct {
	Type string `json:"type"`
	HostConnected bool `json:"host_connected"`
	Players []playerView `json:"players"`
}

type questionMsg struct {
	Type string `json:"type"`
	Index int `json:"index"`
	Total int `json:"total"`
	Text string `json:"text"`
	Options []string `json:"options"`
	TimeLimit int `json:"time_limit_seconds"`
	DeadlineMs int64 `json:"deadline_ms"`
	Answered bool `json:"answered"`
}

type ackMsg struct {
	Type string `json:"type"`
	Index int `json:"index"`
}

type progressMsg struct {
	Type string `json:"type"`
	Index int `json:"index"`
	Answered int `json:"answered"`
	Players int `json:"players"`
}

type resultView struct {
	UserID string `json:"user_id"`
	Name string `json:"name"`
	Option string `json:"option"`
	Correct bool `json:"correct"`
	Points int `json:"points"`
	Total int `json:"total"`
}

type revealMsg struct {
	Type string `json:"type"`
	Index int `json:"index"`
	CorrectIndex int `json:"correct_index"`
	LastQuestion bool `json:"last"`
	Results []resultView `json:"results"`
	Scoreboard []ScoreEntry `json:"scoreboard"`
}

type finishedMsg struct {
	Type string `json:"type"`
	Scoreboard []ScoreEntry `json:"scoreboard"`
}

type errorMsg struct {
	Type string `json:"type"`
	Code string `json:"code"`
	Message string `json:"message"`
}

func newError(code, message string) errorMsg {
	return errorMsg{
		Type: msgError,
		Code: code,
		Message: message,
	}
}