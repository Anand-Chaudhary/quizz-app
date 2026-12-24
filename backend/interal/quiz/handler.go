package quiz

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

func (h *Handler) Routes(mux *http.ServeMux) {
	protect := auth.RequireAuth(h.tokens)
	mux.Handle("POST /api/v1/quizzes", protect(http.HandlerFunc(h.create)))
	mux.Handle("GET /api/v1/quizzes", protect(http.HandlerFunc(h.list)))
	mux.Handle("GET /api/v1/quizzes/{quizId}", protect(http.HandlerFunc(h.get)))
	mux.Handle("PUT /api/v1/quizzes/{quizId}", protect(http.HandlerFunc(h.update)))
	mux.Handle("DELETE /api/v1/quizzes/{quizId}", protect(http.HandlerFunc(h.delete)))
	mux.Handle("POST /api/v1/quizzes/{quizId}/questions", protect(http.HandlerFunc(h.addQuestion)))
	mux.Handle("PUT /api/v1/quizzes/{quizId}/questions/{questionId}", protect(http.HandlerFunc(h.updateQuestion)))
	mux.Handle("DELETE /api/v1/quizzes/{quizId}/questions/{questionId}", protect(http.HandlerFunc(h.deleteQuestion)))
}

func NewHandler(svc *Service, tokens *auth.TokenManager, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, tokens: tokens, logger: logger}
}

func (h *Handler) ownerID(w http.ResponseWriter, r *http.Request) (string, bool) {
	claims, ok := auth.ClaimsFromContext(r.Context())

	if !ok || claims.Subject == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_token", "valid user claims are required")
		return "", false
	}

	return claims.Subject, true
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.DecodeJSON(w, r, dst); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", "request body is invalid")
		return false
	}
	return true
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, ErrUnauthorized):
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", err.Error())
	case errors.Is(err, ErrBadID):
		httpx.WriteError(w, http.StatusBadRequest, "bad_id", err.Error())
	case errors.Is(err, ErrInvalidRequest):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", err.Error())
	default:
		h.logger.Error("internal server error", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_server_error", "an unexpected error occurred")
	}
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)
	if !ok { return }

	var req CreateQuizRequest
	if !h.decode(w, r, &req) {
		return
	}

	q, err := h.svc.Create(r.Context(), owner, r.PathValue("quizId"), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, q)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)
	if !ok { return }

	items, err := h.svc.List(r.Context(), owner)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)
	if !ok { return }

	q, err := h.svc.Get(r.Context(), owner,  r.PathValue("quizId"))
	if err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, q)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)

	if !ok { return }

	var req UpdateQuizRequest
	if !h.decode(w, r, &req) {
		return
	}
	q, err := h.svc.Update(r.Context(), owner, r.PathValue("quizId"), req)
	if err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, q)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)
	if !ok { return }

	if err := h.svc.Delete(r.Context(), owner, r.PathValue("quizId")); err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, nil)
}

func (h *Handler) addQuestion(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)
	if !ok {return}

	var req QuestionRequest
	if !h.decode(w, r, &req) {
		return
	}

	q, err := h.svc.AddQuestion(r.Context(), owner, r.PathValue("quizId"), req)
	if err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, q)
}

func (h *Handler) updateQuestion(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)
	if !ok {return}

	var req QuestionRequest
	if !h.decode(w, r, &req) {
		return
	}

	q, err := h.svc.UpdateQuestion(r.Context(), owner, r.PathValue("quizId"), r.PathValue("questionId"), req)
	if err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, q)
}

func (h *Handler) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.ownerID(w, r)
	if !ok {return}

	if err := h.svc.DeleteQuestion(r.Context(), owner, r.PathValue("quizId"), r.PathValue("questionId")); err != nil {
		h.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, nil)
}

