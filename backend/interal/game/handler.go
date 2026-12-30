package game

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Anand-Chaudhary/quizz-app/interal/platform/httpx"
	"github.com/gorilla/websocket"
)

// VerifyFunc checks an access token and returns the id of the user it belongs to.
// It is injected so this package does not care how tokens are made.
type VerifyFunc func(token string) (userID string, err error)

type Handler struct {
	svc      *Service
	hub      *Hub
	board    Scoreboard
	verify   VerifyFunc
	upgrader websocket.Upgrader
	logger   *slog.Logger
}

func NewHandler(
	svc *Service,
	hub *Hub,
	board Scoreboard,
	verify VerifyFunc,
	allowedOrigins []string,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		svc:    svc,
		hub:    hub,
		board:  board,
		verify: verify,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     originChecker(allowedOrigins),
		},
		logger: logger,
	}
}

// originChecker allows non-browser clients (no Origin header), the listed
// origins, and same-origin requests. "*" allows everything (development only).
func originChecker(allowed []string) func(*http.Request) bool {
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		for _, a := range allowed {
			if a == "*" || strings.EqualFold(a, origin) {
				return true
			}
		}
		u, err := url.Parse(origin)
		return err == nil && strings.EqualFold(u.Host, r.Host)
	}
}

func (h *Handler) Routes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/games", h.requireAuth(http.HandlerFunc(h.create)))
	mux.Handle("GET /api/v1/games/{code}", h.requireAuth(http.HandlerFunc(h.get)))
	mux.Handle("GET /api/v1/games/{code}/scoreboard", h.requireAuth(http.HandlerFunc(h.scoreboard)))
	// The WebSocket route authenticates itself: browsers cannot set headers.
	mux.HandleFunc("GET /api/v1/games/{code}/ws", h.ws)
}

// ---- authentication ----

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxToken
)

func bearerToken(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return strings.TrimSpace(token)
}

func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			httpx.WriteError(w, http.StatusUnauthorized, "missing_token",
				"send an Authorization: Bearer <token> header")
			return
		}
		userID, err := h.verify(token)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_token",
				"token is invalid or expired")
			return
		}
		ctx := context.WithValue(r.Context(), ctxUser, userID)
		ctx = context.WithValue(ctx, ctxToken, token)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ---- REST ----

type createRequest struct {
	QuizID string `json:"quiz_id"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	userID, _ := r.Context().Value(ctxUser).(string)
	token, _ := r.Context().Value(ctxToken).(string)
	info, err := h.svc.CreateGame(r.Context(), userID, token, req.QuizID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, info)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	info, err := h.svc.Info(r.Context(), strings.ToUpper(r.PathValue("code")))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, info)
}

func (h *Handler) scoreboard(w http.ResponseWriter, r *http.Request) {
	info, err := h.svc.Info(r.Context(), strings.ToUpper(r.PathValue("code")))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	entries, err := h.board.Top(r.Context(), info.ID, 50)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"code": info.Code, "scoreboard": entries})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrQuizNotFound):
		httpx.WriteError(w, http.StatusNotFound, "quiz_not_found", "that quiz does not exist")
	case errors.Is(err, ErrQuizForbidden):
		httpx.WriteError(w, http.StatusForbidden, "quiz_forbidden", "you cannot host that quiz")
	case errors.Is(err, ErrQuizInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "quiz_invalid", err.Error())
	case errors.Is(err, ErrQuizUnavailable):
		h.logger.Error("quiz service unavailable", "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "quiz_service_unavailable",
			"the quiz service is not reachable")
	case errors.Is(err, ErrGameNotFound):
		httpx.WriteError(w, http.StatusNotFound, "game_not_found", "no game with that code")
	case errors.Is(err, ErrNotJoinable), errors.Is(err, ErrGameFull):
		httpx.WriteError(w, http.StatusConflict, "not_joinable", err.Error())
	default:
		h.logger.Error("unhandled error", "err", err, "method", r.Method, "path", r.URL.Path)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
	}
}

// ---- WebSocket ----

// wsToken accepts the token from the Authorization header or, because
// browsers cannot set headers on a WebSocket, from the ?token= query parameter.
func wsToken(r *http.Request) string {
	if t := bearerToken(r); t != "" {
		return t
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func (h *Handler) ws(w http.ResponseWriter, r *http.Request) {
	token := wsToken(r)
	if token == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "missing_token",
			"send the access token in ?token= or an Authorization header")
		return
	}
	userID, err := h.verify(token)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_token", "token is invalid or expired")
		return
	}
	room, err := h.hub.Room(r.Context(), strings.ToUpper(r.PathValue("code")))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Warn("websocket upgrade failed", "err", err)
		return // Upgrade has already replied to the client
	}
	client := NewClient(conn, userID, cleanName(r.URL.Query().Get("name"), userID))
	if err := room.Join(client); err != nil {
		code, msg := "join_failed", err.Error()
		if errors.Is(err, ErrNotJoinable) {
			code = "not_joinable"
		}
		_ = conn.WriteJSON(newError(code, msg))
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.ClosePolicyViolation, msg),
			time.Now().Add(time.Second),
		)
		_ = conn.Close()
		return
	}
	go client.WritePump()
	client.ReadPump(room) // blocks until the browser disconnects
}

// cleanName trims a nickname, drops control characters and limits its length.
func cleanName(raw, userID string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	name := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(name) > 24 {
		name = string([]rune(name)[:24])
	}
	if name == "" {
		suffix := userID
		if len(suffix) > 4 {
			suffix = suffix[len(suffix)-4:]
		}
		name = "Player-" + suffix
	}
	return name
}
