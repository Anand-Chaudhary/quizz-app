package game

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"sync/atomic"
	"time"
)

const (
	maxPlayers  = 200
	answerGrace = 300 * time.Millisecond // network slack when accepting answers
)

// idleTimeout is a variable only so tests can shorten it.
var idleTimeout = 15 * time.Minute

type roomState int32

const (
	stateLobby roomState = iota
	stateQuestion
	stateReveal
	stateFinished
	stateAbandoned
)

// RoomDeps are the services a room talks to.
type RoomDeps struct {
	Store      Store
	Publisher  Publisher
	Scoreboard Scoreboard
	Logger     *slog.Logger
	OnClosed   func(code string)
}

type player struct {
	userID    string
	name      string
	score     int
	correct   int
	client    *Client
	connected bool
}

type playerAnswer struct {
	option int
	at     time.Time
}

// Commands handled by the room goroutine.
type (
	joinCmd struct {
		client *Client
		reply  chan error
	}
	leaveCmd struct {
		client *Client
	}
	msgCmd struct {
		client *Client
		msg    ClientMessage
	}
	shutdownCmd struct{}
)

// Room runs one game. A single goroutine owns all of its state, so nothing
// inside needs a lock: other goroutines talk to it through the cmds channel.
type Room struct {
	game GameRecord
	deps RoomDeps
	cmds chan any
	done chan struct{}

	// Owned by run():
	clients    map[*Client]struct{}
	host       *Client
	players    map[string]*player
	order      []string // user ids in join order
	state      roomState
	current    int
	started    time.Time
	deadline   time.Time
	qTimer     *time.Timer
	answers    map[string]playerAnswer
	lastReveal []byte

	// Readable from any goroutine:
	stateView   atomic.Int32
	playerCount atomic.Int32
}

func NewRoom(game GameRecord, deps RoomDeps) *Room {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.Publisher == nil {
		deps.Publisher = NoPublisher{}
	}
	if deps.Scoreboard == nil {
		deps.Scoreboard = NopScoreboard{}
	}

	r := &Room{
		game:    game,
		deps:    deps,
		cmds:    make(chan any, 64),
		done:    make(chan struct{}),
		clients: map[*Client]struct{}{},
		players: map[string]*player{},
		answers: map[string]playerAnswer{},
	}
	go r.run()
	return r
}

// ---- API used by other goroutines ----

// Join registers a connection. It returns an error if the game cannot accept it.
func (r *Room) Join(c *Client) error {
	reply := make(chan error, 1)
	select {
	case r.cmds <- joinCmd{client: c, reply: reply}:
	case <-r.done:
		return ErrRoomClosed
	}
	select {
	case err := <-reply:
		return err
	case <-r.done:
		return ErrRoomClosed
	}
}

func (r *Room) Leave(c *Client) {
	select {
	case r.cmds <- leaveCmd{client: c}:
	case <-r.done:
	}
}

func (r *Room) Message(c *Client, m ClientMessage) {
	select {
	case r.cmds <- msgCmd{client: c, msg: m}:
	case <-r.done:
	}
}

func (r *Room) Shutdown() {
	select {
	case r.cmds <- shutdownCmd{}:
	case <-r.done:
	}
}

func (r *Room) Done() <-chan struct{} { return r.done }

// Info reports the public state of the game without touching room internals.
func (r *Room) Info() (Status, int) {
	switch roomState(r.stateView.Load()) {
	case stateLobby:
		return StatusLobby, int(r.playerCount.Load())
	case stateFinished:
		return StatusFinished, int(r.playerCount.Load())
	case stateAbandoned:
		return StatusAbandoned, int(r.playerCount.Load())
	default:
		return StatusInProgress, int(r.playerCount.Load())
	}
}

// ---- the room goroutine ----

func (r *Room) run() {
	defer func() {
		if v := recover(); v != nil {
			r.deps.Logger.Error("room panicked", "code", r.game.Code, "panic", v)
		}
		r.closeAll()
		close(r.done)
		if r.deps.OnClosed != nil {
			r.deps.OnClosed(r.game.Code)
		}
	}()

	idle := time.NewTimer(idleTimeout)
	defer idle.Stop()

	for {
		var timerC <-chan time.Time
		if r.qTimer != nil {
			timerC = r.qTimer.C
		}
		select {
		case cmd := <-r.cmds:
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			idle.Reset(idleTimeout)
			if r.handle(cmd) {
				return
			}
		case <-timerC:
			r.qTimer = nil
			r.closeQuestion()
		case <-idle.C:
			if len(r.clients) == 0 {
				r.abandon("idle")
				return
			}
			idle.Reset(idleTimeout)
		}
	}
}

// handle processes one command and reports whether the room is finished.
func (r *Room) handle(cmd any) bool {
	switch c := cmd.(type) {
	case joinCmd:
		c.reply <- r.join(c.client)
	case leaveCmd:
		r.leave(c.client)
	case msgCmd:
		return r.message(c.client, c.msg)
	case shutdownCmd:
		r.abandon("server shutting down")
		return true
	}
	return false
}

func (r *Room) join(c *Client) error {
	if r.state == stateFinished {
		return ErrRoomClosed
	}
	if c.userID == r.game.HostID {
		c.host = true
		c.name = "Host"
		if r.host != nil {
			r.drop(r.host, "you opened this game in another window")
		}
		r.host = c
	} else {
		p, known := r.players[c.userID]
		if !known {
			if r.state != stateLobby {
				return ErrNotJoinable
			}
			if len(r.players) >= maxPlayers {
				return ErrGameFull
			}
			p = &player{userID: c.userID, name: c.name}
			r.players[c.userID] = p
			r.order = append(r.order, c.userID)
			r.playerCount.Store(int32(len(r.players)))
			r.persistPlayer(p)
		} else if p.client != nil {
			r.drop(p.client, "you opened this game in another window")
		}
		c.name = p.name // reconnecting players keep their original name
		p.client = c
		p.connected = true
	}
	r.clients[c] = struct{}{}
	r.sendTo(c, welcomeMsg{
		Type: msgWelcome,
		You:  youView{UserID: c.userID, Name: c.name, Host: c.host},
		Game: gameView{
			Code:           r.game.Code,
			Status:         r.publicStatus(),
			QuizTitle:      r.game.Quiz.Title,
			TotalQuestions: len(r.game.Quiz.Questions),
		},
	})
	r.broadcastLobby()
	r.catchUp(c)
	return nil
}

// catchUp brings a (re)connecting client up to date with the current phase.
func (r *Room) catchUp(c *Client) {
	switch r.state {
	case stateQuestion:
		_, answered := r.answers[c.userID]
		r.sendTo(c, r.questionMsg(answered))
		r.sendTo(c, r.progress())
	case stateReveal:
		if len(r.lastReveal) > 0 {
			r.sendRaw(c, r.lastReveal)
		}
	}
}

func (r *Room) leave(c *Client) {
	if _, ok := r.clients[c]; !ok {
		return // already dropped
	}
	r.drop(c, "")
	r.broadcastLobby()
	if r.state == stateQuestion && r.allAnswered() {
		r.closeQuestion()
	}
}

func (r *Room) message(c *Client, m ClientMessage) bool {
	if _, ok := r.clients[c]; !ok {
		return false
	}

	switch m.Type {
	case "start":
		switch {
		case !c.host:
			r.sendTo(c, newError("not_host", "only the host can start the game"))
		case r.state != stateLobby:
			r.sendTo(c, newError("bad_state", "the game has already started"))
		case r.connectedPlayers() == 0:
			r.sendTo(c, newError("no_players", "wait for at least one player to join"))
		default:
			if !r.start() {
				r.sendTo(c, newError("start_failed", "the game could not be started; try again"))
			}
		}
	case "next":
		switch {
		case !c.host:
			r.sendTo(c, newError("not_host", "only the host can continue the game"))
		case r.state != stateReveal:
			r.sendTo(c, newError("bad_state", "the question is still open"))
		case r.current >= len(r.game.Quiz.Questions)-1:
			r.finish()
			return true
		default:
			r.current++
			r.askQuestion()
		}
	case "answer":
		r.handleAnswer(c, m)
	default:
		r.sendTo(c, newError("unknown_message", "unknown message type"))
	}
	return false
}

// ---- game flow ----

func (r *Room) start() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.deps.Store.MarkStarted(ctx, r.game.ID); err != nil {
		r.deps.Logger.Error("mark started failed", "game", r.game.ID, "err", err)
		return false
	}
	r.current = 0
	r.askQuestion()
	return true
}

func (r *Room) askQuestion() {
	q := r.game.Quiz.Questions[r.current]
	limit := time.Duration(q.TimeLimit) * time.Second
	r.answers = map[string]playerAnswer{}
	r.started = time.Now()
	r.deadline = r.started.Add(limit)
	r.qTimer = time.NewTimer(limit + answerGrace)
	r.setState(stateQuestion)
	r.broadcast(r.questionMsg(false))
	r.broadcast(r.progress())
}

func (r *Room) handleAnswer(c *Client, m ClientMessage) {
	p := r.players[c.userID]
	q := r.game.Quiz.Questions[r.current]
	now := time.Now()
	option := -1
	for i, answer := range q.Options {
		if answer == m.Option {
			option = i
			break
		}
	}

	switch {
	case c.host || p == nil:
		r.sendTo(c, newError("not_player", "only players can answer"))
	case r.state != stateQuestion:
		r.sendTo(c, newError("bad_state", "no question is open"))
	case m.Index != r.current:
		r.sendTo(c, newError("wrong_question", "that question is not open"))
	case option < 0:
		r.sendTo(c, newError("invalid_option", "choose one of the listed options"))
	case now.After(r.deadline.Add(answerGrace)):
		r.sendTo(c, newError("too_late", "time is up"))
	default:
		if _, done := r.answers[c.userID]; done {
			r.sendTo(c, newError("already_answered", "you already answered this question"))
			return
		}
		r.answers[c.userID] = playerAnswer{option: option, at: now}
		r.sendTo(c, ackMsg{Type: msgAck, Index: r.current})
		r.broadcast(r.progress())
		if r.allAnswered() {
			r.closeQuestion()
		}
	}
}

// closeQuestion scores the open question and reveals the result.
func (r *Room) closeQuestion() {
	if r.state != stateQuestion {
		return
	}
	r.stopTimer()
	q := r.game.Quiz.Questions[r.current]
	limit := time.Duration(q.TimeLimit) * time.Second
	results := make([]resultView, 0, len(r.order))
	for _, uid := range r.order {
		p := r.players[uid]
		rv := resultView{UserID: uid, Name: p.name}
		if a, answered := r.answers[uid]; answered {
			rv.Option = q.Options[a.option]
			rv.Correct = a.option == q.CorrectIndex
			rv.Points = Score(rv.Correct, a.at.Sub(r.started), limit)
			if rv.Correct {
				p.correct++
			}
			p.score += rv.Points
		}
		rv.Total = p.score
		results = append(results, rv)
	}
	board := r.ranked()
	r.setState(stateReveal)
	r.lastReveal = mustJSON(revealMsg{
		Type:         msgReveal,
		Index:        r.current,
		CorrectIndex: q.CorrectIndex,
		LastQuestion: r.current == len(r.game.Quiz.Questions)-1,
		Results:      results,
		Scoreboard:   board,
	})
	r.broadcastRaw(r.lastReveal)
	r.saveScoreboard(board)
}

// finish stores the results, announces them to the world and closes the room.
func (r *Room) finish() {
	r.setState(stateFinished)
	board := r.ranked()
	results := make([]PlayerResult, 0, len(board))
	for _, e := range board {
		results = append(results, PlayerResult{
			UserID:         e.UserId,
			DisplayName:    e.Name,
			Score:          e.Score,
			Rank:           e.Rank,
			CorrectAnswers: e.CorrectAnswers,
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := r.deps.Store.FinishGame(ctx, r.game.ID, results); err != nil {
		r.deps.Logger.Error("saving results failed", "game", r.game.ID, "err", err)
	}
	ev := FinishedEvent{
		GameID:     r.game.ID,
		Code:       r.game.Code,
		QuizID:     r.game.Quiz.ID,
		HostID:     r.game.HostID,
		FinishedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Players:    results,
	}
	if err := r.deps.Publisher.PublishGameFinished(ctx, ev); err != nil {
		r.deps.Logger.Error("publishing game.finished failed", "game", r.game.ID, "err", err)
	}
	r.saveScoreboard(board)
	r.broadcast(finishedMsg{Type: msgFinished, Scoreboard: board})
	r.closeAll()
}

// abandon ends a game that will never be completed.
func (r *Room) abandon(reason string) {
	r.stopTimer()
	r.setState(stateAbandoned)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.deps.Store.MarkAbandoned(ctx, r.game.ID); err != nil {
		r.deps.Logger.Error("mark abandoned failed", "game", r.game.ID, "err", err)
	}
	r.deps.Logger.Info("game abandoned", "code", r.game.Code, "reason", reason)
	r.broadcast(newError("game_closed", "this game was closed: "+reason))
	r.closeAll()
}

// ---- helpers ----

func (r *Room) setState(s roomState) {
	r.state = s
	r.stateView.Store(int32(s))
}

func (r *Room) publicStatus() Status {
	if r.state == stateLobby {
		return StatusLobby
	}
	if r.state == stateFinished {
		return StatusFinished
	}
	if r.state == stateAbandoned {
		return StatusAbandoned
	}
	return StatusInProgress
}

func (r *Room) stopTimer() {
	if r.qTimer != nil {
		r.qTimer.Stop()
		r.qTimer = nil
	}
}

func (r *Room) persistPlayer(p *player) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := r.deps.Store.UpsertPlayer(ctx, r.game.ID, p.userID, p.name); err != nil {
		r.deps.Logger.Error("saving player failed", "game", r.game.ID, "err", err)
	}
}

func (r *Room) saveScoreboard(board []ScoreEntry) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := r.deps.Scoreboard.Set(ctx, r.game.ID, board); err != nil {
		r.deps.Logger.Warn("saving live scoreboard failed", "game", r.game.ID, "err", err)
	}
}

func (r *Room) connectedPlayers() int {
	n := 0
	for _, p := range r.players {
		if p.connected {
			n++
		}
	}
	return n
}

// allAnswered is true when every connected player has answered.
func (r *Room) allAnswered() bool {
	connected, answered := 0, 0
	for uid, p := range r.players {
		if p.connected {
			connected++
			if _, ok := r.answers[uid]; ok {
				answered++
			}
		}
	}
	return connected > 0 && answered == connected
}

func (r *Room) questionMsg(answered bool) questionMsg {
	q := r.game.Quiz.Questions[r.current]
	return questionMsg{
		Type:       msgQuestion,
		Index:      r.current,
		Total:      len(r.game.Quiz.Questions),
		Text:       q.Text,
		Options:    q.Options,
		TimeLimit:  q.TimeLimit,
		DeadlineMs: r.deadline.UnixMilli(),
		Answered:   answered,
	}
}

func (r *Room) progress() progressMsg {
	return progressMsg{
		Type:     msgProgress,
		Index:    r.current,
		Answered: len(r.answers),
		Players:  len(r.players),
	}
}

// ranked returns the standings with tied scores sharing a rank (1, 1, 3, ...).
func (r *Room) ranked() []ScoreEntry {
	entries := make([]ScoreEntry, 0, len(r.players))
	for _, p := range r.players {
		entries = append(entries, ScoreEntry{
			UserId:         p.userID,
			Name:           p.name,
			Score:          p.score,
			CorrectAnswers: p.correct,
		})
	}
	return rankEntries(entries)
}

func rankEntries(entries []ScoreEntry) []ScoreEntry {
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.UserId < b.UserId
	})
	for i := range entries {
		if i > 0 && entries[i].Score == entries[i-1].Score {
			entries[i].Rank = entries[i-1].Rank
		} else {
			entries[i].Rank = i + 1
		}
	}
	return entries
}

func (r *Room) broadcastLobby() {
	views := make([]playerView, 0, len(r.order))
	for _, uid := range r.order {
		p := r.players[uid]
		views = append(views, playerView{UserID: uid, Name: p.name, Connected: p.connected})
	}
	r.broadcast(lobbyMsg{Type: msgLobby, HostConnected: r.host != nil, Players: views})
}

// ---- sending (only ever called from the room goroutine) ----

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // our own message types always marshal
	}
	return b
}

func (r *Room) broadcast(v any) { r.broadcastRaw(mustJSON(v)) }

func (r *Room) broadcastRaw(b []byte) {
	for c := range r.clients {
		r.sendRaw(c, b)
	}
}

func (r *Room) sendTo(c *Client, v any) { r.sendRaw(c, mustJSON(v)) }

func (r *Room) sendRaw(c *Client, b []byte) {
	select {
	case c.send <- b:
	default: // the browser is not keeping up: cut it loose
		r.drop(c, "")
	}
}

// drop removes a connection. If reason is set, the client is told why first.
func (r *Room) drop(c *Client, reason string) {
	if _, ok := r.clients[c]; !ok {
		return
	}
	delete(r.clients, c)
	if r.host == c {
		r.host = nil
	}
	if p := r.players[c.userID]; p != nil && p.client == c {
		p.client = nil
		p.connected = false
	}
	if reason != "" {
		select {
		case c.send <- mustJSON(newError("disconnected", reason)):
		default:
		}
	}
	c.closeSend()
}

func (r *Room) closeAll() {
	for c := range r.clients {
		delete(r.clients, c)
		c.closeSend()
	}
	r.host = nil
}
