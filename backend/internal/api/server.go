// Package api объединяет HTTP-обработчики всех модулей UniTrack поверх контракта OpenAPI.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/OrazDurdyyew/unitrack/backend/internal/analytics"
	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/apk"
	"github.com/OrazDurdyyew/unitrack/backend/internal/audit"
	"github.com/OrazDurdyyew/unitrack/backend/internal/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/calendar"
	"github.com/OrazDurdyyew/unitrack/backend/internal/changerequests"
	"github.com/OrazDurdyyew/unitrack/backend/internal/health"
	"github.com/OrazDurdyyew/unitrack/backend/internal/notifications"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/ratelimit"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reasons"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
	syncpkg "github.com/OrazDurdyyew/unitrack/backend/internal/sync"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

const refreshCookieName = "unitrack_refresh"

// Server реализует gen.ServerInterface, делегируя бизнес-логику доменным сервисам.
type Server struct {
	gen.Unimplemented
	cookieSecure   bool
	loginLimiter   *ratelimit.Limiter
	health         *health.Handler
	auth           *auth.Service
	users          *users.Service
	structure      *structure.Service
	students       *students.Service
	reasons        *reasons.Service
	calendar       *calendar.Service
	reports        *reports.Service
	changeRequests *changerequests.Service
	notifications  *notifications.Service
	analytics      *analytics.Service
	audit          *audit.Service
	settings       *settings.Service
	syncSvc        *syncpkg.Service
	apkSvc         *apk.Service
}

var _ gen.ServerInterface = (*Server)(nil)

// Dependencies — зависимости для сборки HTTP-сервера.
type Dependencies struct {
	CookieSecure   bool
	Health         *health.Handler
	Auth           *auth.Service
	Users          *users.Service
	Structure      *structure.Service
	Students       *students.Service
	Reasons        *reasons.Service
	Calendar       *calendar.Service
	Reports        *reports.Service
	ChangeRequests *changerequests.Service
	Notifications  *notifications.Service
	Analytics      *analytics.Service
	Audit          *audit.Service
	Settings       *settings.Service
	Sync           *syncpkg.Service
	APK            *apk.Service
}

// NewServer создаёт композитный HTTP-обработчик.
func NewServer(d Dependencies) *Server {
	return &Server{
		cookieSecure:   d.CookieSecure,
		loginLimiter:   ratelimit.New(10, time.Minute),
		health:         d.Health,
		auth:           d.Auth,
		users:          d.Users,
		structure:      d.Structure,
		students:       d.Students,
		reasons:        d.Reasons,
		calendar:       d.Calendar,
		reports:        d.Reports,
		changeRequests: d.ChangeRequests,
		notifications:  d.Notifications,
		analytics:      d.Analytics,
		audit:          d.Audit,
		settings:       d.Settings,
		syncSvc:        d.Sync,
		apkSvc:         d.APK,
	}
}

func (s *Server) GetHealth(w http.ResponseWriter, r *http.Request) {
	s.health.GetHealth(w, r)
}

func (s *Server) GetReady(w http.ResponseWriter, r *http.Request) {
	s.health.GetReady(w, r)
}

// --- Auth ---

func (s *Server) Login(w http.ResponseWriter, r *http.Request) {
	if s.loginLimiter != nil {
		if ok, retry := s.loginLimiter.Allow("ip:" + ratelimit.ClientIP(r)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Seconds())+1)))
			httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток входа", "Повторите попытку позже")
			return
		}
	}
	var body gen.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	if s.loginLimiter != nil {
		if uname := strings.ToLower(strings.TrimSpace(body.Username)); uname != "" {
			if ok, retry := s.loginLimiter.Allow("user:" + uname); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Seconds())+1)))
				httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток входа", "Повторите попытку позже")
				return
			}
		}
	}
	pair, err := s.auth.Login(r.Context(), body.Username, body.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "invalid_credentials", "Неверный логин или пароль", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка входа", "")
		return
	}
	s.setRefreshCookie(w, pair.RefreshToken)
	resp := gen.LoginResponse{
		AccessToken: pair.AccessToken,
		TokenType:   gen.Bearer,
		ExpiresIn:   pair.ExpiresIn,
	}
	if body.IncludeRefreshToken != nil && *body.IncludeRefreshToken {
		rt := pair.RefreshToken
		resp.RefreshToken = &rt
	}
	httpserver.WriteJSON(w, http.StatusOK, resp)
}

func extractRefreshToken(r *http.Request) (token string, fromBody bool) {
	if c, err := r.Cookie(refreshCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value), false
	}
	if r.Body == nil {
		return "", false
	}
	var body gen.RefreshTokenRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err == nil && body.RefreshToken != nil {
		if t := strings.TrimSpace(*body.RefreshToken); t != "" {
			return t, true
		}
	}
	return "", false
}

func (s *Server) RefreshToken(w http.ResponseWriter, r *http.Request) {
	rawToken, fromBody := extractRefreshToken(r)
	if rawToken == "" {
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Отсутствует refresh-токен", "")
		return
	}
	pair, err := s.auth.Refresh(r.Context(), rawToken)
	if errors.Is(err, auth.ErrInvalidRefresh) {
		s.clearRefreshCookie(w)
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "invalid_refresh", "Refresh-токен недействителен", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления токена", "")
		return
	}
	s.setRefreshCookie(w, pair.RefreshToken)
	resp := gen.LoginResponse{
		AccessToken: pair.AccessToken,
		TokenType:   gen.Bearer,
		ExpiresIn:   pair.ExpiresIn,
	}
	if fromBody {
		rt := pair.RefreshToken
		resp.RefreshToken = &rt
	}
	httpserver.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) Logout(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	if rawToken, _ := extractRefreshToken(r); rawToken != "" {
		_ = s.auth.Logout(r.Context(), rawToken) // ошибка отзыва не мешает очистке cookie
	}
	s.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) GetMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	uid, err := uuid.Parse(claims.Subject)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Некорректный субъект токена", "")
		return
	}
	me, err := s.auth.Me(r.Context(), uid)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Пользователь не найден", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.MeResponse{
		Id:                 me.ID,
		Username:           me.Username,
		FullName:           me.FullName,
		Role:               gen.UserRole(me.Role),
		FacultyId:          me.FacultyID,
		MustChangePassword: &me.MustChangePassword,
		Permissions:        me.Permissions,
	})
}

func (s *Server) setRefreshCookie(w http.ResponseWriter, raw string) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    raw,
		Path:     httpserver.BasePath + "/auth",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(platformauth.RefreshTokenTTL.Seconds()),
	})
}

func (s *Server) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     httpserver.BasePath + "/auth",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func toOpenAPIDate(t time.Time) openapi_types.Date {
	return openapi_types.Date{Time: t}
}
