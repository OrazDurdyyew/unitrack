package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
)

// OptionalAuth проверяет Bearer-токен, если заголовок Authorization передан,
// и помещает Claims в контекст. Публичные эндпоинты проходят дальше без токена.
func OptionalAuth(tm *TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := r.Header.Get("Authorization")
			if raw == "" {
				next.ServeHTTP(w, r)
				return
			}
			const prefix = "Bearer "
			if !strings.HasPrefix(raw, prefix) {
				httpserver.WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Некорректный заголовок авторизации", "")
				return
			}
			claims, err := tm.VerifyAccess(strings.TrimPrefix(raw, prefix))
			if err != nil {
				code := "unauthorized"
				title := "Токен недействителен"
				if errors.Is(err, ErrExpiredToken) {
					code = "token_expired"
					title = "Срок действия токена истёк"
				}
				httpserver.WriteProblem(w, r, http.StatusUnauthorized, code, title, "")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), claims)))
		})
	}
}

// RequirePermission проверяет аутентификацию и наличие права в контексте запроса.
func RequirePermission(w http.ResponseWriter, r *http.Request, perm string) (Claims, bool) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Требуется авторизация", "")
		return Claims{}, false
	}
	if perm != "" && !HasPermission(claims.Role, perm) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав", "")
		return Claims{}, false
	}
	return claims, true
}
