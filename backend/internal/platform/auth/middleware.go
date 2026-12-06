package auth

import (
	"context"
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

// EnforcePasswordChange запрещает вызов API, пока у пользователя установлен флаг must_change_password,
// разрешая только health, настройки вуза, просмотр своего профиля, выход/обновление токена и смену своего пароля (§8).
func EnforcePasswordChange(mustChange func(ctx context.Context, userID string) (bool, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok || mustChange == nil {
				next.ServeHTTP(w, r)
				return
			}
			if isAllowedDuringPasswordChange(r.Method, r.URL.Path, claims.Subject) {
				next.ServeHTTP(w, r)
				return
			}
			required, err := mustChange(r.Context(), claims.Subject)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки профиля", "")
				return
			}
			if required {
				httpserver.WriteProblem(w, r, http.StatusForbidden, "password_change_required", "Необходимо сменить временный пароль", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isAllowedDuringPasswordChange(method, path, subject string) bool {
	base := httpserver.BasePath
	switch {
	case method == http.MethodGet && (path == base+"/health" || path == base+"/ready" || path == base+"/me" || path == base+"/settings/institution"):
		return true
	case method == http.MethodPost && (path == base+"/auth/login" || path == base+"/auth/logout" || path == base+"/auth/refresh"):
		return true
	case method == http.MethodPost && subject != "" && path == base+"/users/"+subject+"/password":
		return true
	default:
		return false
	}
}
