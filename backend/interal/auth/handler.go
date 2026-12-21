package auth

import (
	"log/slog"
	"net/http"
	"errors"

	"github.com/Anand-Chaudhary/quizz-app/interal/platform/httpx"
)

type Handler struct {
	svc    *Service
	tokens *TokenManager
	logger *slog.Logger
}

func NewHandler(svc *Service, tokens *TokenManager, logger *slog.Logger) *Handler {
	return &Handler{
		svc:    svc,
		tokens: tokens,
		logger: logger,
	}
}

func (h *Handler) Routes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/auth/register", http.HandlerFunc(h.register))
	mux.Handle("POST /api/v1/auth/login", http.HandlerFunc(h.login))
	mux.Handle("POST /api/v1/auth/refresh", http.HandlerFunc(h.refresh))
	mux.Handle("POST /api/v1/auth/logout", http.HandlerFunc(h.logout))
	mux.Handle("GET /api/v1/auth/me", RequireAuth(h.tokens)(http.HandlerFunc(h.me)))
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	res, err := h.svc.Register(r.Context(), req)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	res, err := h.svc.Login(r.Context(), req)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	res, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	if err := h.svc.LogOut(r.Context(), req.RefreshToken); err != nil {
		h.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	user, err := h.svc.Me(r.Context(), claims.Subject)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, user)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "validation_error", verr.Error())
	case errors.Is(err, ErrEmailTaken):
		httpx.WriteError(w, http.StatusConflict, "email_taken", "that email is already registered")
	case errors.Is(err, ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized,
			"invalid_credentials", "email or password is incorrect")
	case errors.Is(err, ErrTokenReused):
		h.logger.Warn("refresh token reuse detected", "remote", r.RemoteAddr)
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_token", "token is invalid or expired")
	case errors.Is(err, ErrInvalidToken):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_token", "token is invalid or expired")
	default:
		h.logger.Error("unhandled error", "err", err, "method", r.Method, "path", r.URL.Path)
		httpx.WriteError(w, http.StatusInternalServerError,
			"internal_error", "something went wrong")
	}
}
