package auth

import (
	"net/http"
	"strings"
	"context"

	"github.com/Anand-Chaudhary/quizz-app/interal/platform/httpx"
)

type ctxKey struct{}

func RequireAuth(tokens *TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || raw == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "missing_token", "send an Authorization: Bearer <token> header")
				return
			}

			claims, err := tokens.ParseAccessToken(raw)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "invalid_token", "token is invalid or expired")
				return
			}

			ctx := context.WithValue(r.Context(), ctxKey{}, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	claims, ok := ctx.Value(ctxKey{}).(*Claims)
	return claims, ok
}