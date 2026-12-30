package game

import (
	"encoding/json"
	"testing"
	"time"
)

func newAnswerTestRoom() (*Room, *Client) {
	client := &Client{
		userID: "player-1",
		send:   make(chan []byte, 8),
	}
	participant := &player{
		userID:    client.userID,
		name:      "Player",
		client:    client,
		connected: true,
	}
	now := time.Now()
	r := &Room{
		game: GameRecord{
			Quiz: Quiz{Questions: []Question{{
				Options:      []string{"wrong", "right"},
				CorrectIndex: 1,
				TimeLimit:    20,
			}}},
		},
		deps: RoomDeps{Scoreboard: NopScoreboard{}},
		clients: map[*Client]struct{}{
			client: {},
		},
		players:  map[string]*player{participant.userID: participant},
		order:    []string{participant.userID},
		state:    stateQuestion,
		started:  now,
		deadline: now.Add(20 * time.Second),
		answers:  map[string]playerAnswer{},
	}
	return r, client
}

func TestHandleAnswerUsesSelectedOptionText(t *testing.T) {
	r, client := newAnswerTestRoom()

	r.handleAnswer(client, ClientMessage{Index: 0, Option: "right"})

	answer, ok := r.answers[client.userID]
	if !ok {
		t.Fatal("expected answer to be recorded")
	}
	if answer.option != 1 {
		t.Fatalf("answer option index = %d, want 1", answer.option)
	}
	if r.players[client.userID].correct != 1 {
		t.Fatalf("correct answer count = %d, want 1", r.players[client.userID].correct)
	}

	var reveal revealMsg
	if err := json.Unmarshal(r.lastReveal, &reveal); err != nil {
		t.Fatalf("decode reveal: %v", err)
	}
	if got := reveal.Results[0].Option; got != "right" {
		t.Fatalf("revealed option = %q, want %q", got, "right")
	}
}

func TestHandleAnswerRejectsUnknownOption(t *testing.T) {
	r, client := newAnswerTestRoom()

	r.handleAnswer(client, ClientMessage{Index: 0, Option: "not listed"})

	if _, ok := r.answers[client.userID]; ok {
		t.Fatal("unknown option was recorded")
	}
	var response errorMsg
	if err := json.Unmarshal(<-client.send, &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.Code != "invalid_option" {
		t.Fatalf("error code = %q, want %q", response.Code, "invalid_option")
	}
}
