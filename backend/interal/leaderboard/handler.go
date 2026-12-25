package leaderboard

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Anand-Chaudhary/quizz-app/interal/auth"
	"github.com/Anand-Chaudhary/quizz-app/interal/platform/httpx"
)

type Handler struct {
	svc    *Service
	tokens *auth.TokenManager
	logger *slog.Logger
}

func NewHandler(svc *Service, tokens *auth.TokenManager, logger *slog.Logger) *Handler {
	return &Handler{
		svc:    svc,
		tokens: tokens,
		logger: logger,
	}
}

func (h *Handler) Routes(mux *http.ServeMux) {
	protect := auth.RequireAuth(h.tokens)

	mux.Handle("POST /v1/leaderboards/{gameID}/results", protect(http.HandlerFunc(h.submit)))
	mux.HandleFunc("GET /v1/leaderboards/{gameID}", h.get)
	mux.HandleFunc("GET /v1/leaderboards", h.list)
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrBadID):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_id", "gameID must be a valid UUID")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "validation_error", err.Error())
	default:
		h.logger.Error("leaderboard request failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
	}
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	var req SubmitResultRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", "request body is invalid")
		return
	}

	items, err := h.svc.Submit(r.Context(), gameID, req)
	if err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"game_id": gameID,
		"results": items,
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.Get(r.Context(), r.PathValue("gameID"))
	if err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"results": items,
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"games": items,
	})
}
