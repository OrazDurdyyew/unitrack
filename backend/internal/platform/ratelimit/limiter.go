// Package ratelimit ограничивает частоту запросов: вход 10/мин на IP и API 60/с на пользователя
// (проектный документ §8).
package ratelimit

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
)

// Limiter реализует простое скользящее окно на ключ без внешних зависимостей.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	now     func() time.Time
	buckets map[string][]time.Time
}

// New создаёт ограничитель: не более limit запросов за window на один ключ.
func New(limit int, window time.Duration) *Limiter {
	return &Limiter{
		limit:   limit,
		window:  window,
		now:     time.Now,
		buckets: make(map[string][]time.Time),
	}
}

// Allow проверяет и учитывает один запрос для key.
func (l *Limiter) Allow(key string) (allowed bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	cutoff := now.Add(-l.window)

	if len(l.buckets) > 10000 {
		for k, b := range l.buckets {
			if len(b) == 0 || !b[len(b)-1].After(cutoff) {
				delete(l.buckets, k)
			}
		}
	}

	ts := l.buckets[key]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}

	if len(kept) >= l.limit {
		l.buckets[key] = kept
		wait := kept[0].Add(l.window).Sub(now)
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}

	l.buckets[key] = append(kept, now)
	return true, 0
}

// Middleware ограничивает частоту запросов с извлечением ключа через keyFn.
func Middleware(limiter *Limiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, retryAfter := limiter.Allow(keyFn(r))
			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
				httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP извлекает IP-адрес клиента; за доверенным локальным/приватным прокси учитывает X-Real-IP и X-Forwarded-For.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, pErr := netip.ParseAddr(host)
	if pErr != nil || (!peer.IsLoopback() && !peer.IsPrivate()) {
		return host
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, err := netip.ParseAddr(xri); err == nil {
			return addr.Unmap().String()
		}
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if addr, err := netip.ParseAddr(strings.TrimSpace(first)); err == nil {
			return addr.Unmap().String()
		}
	}
	return host
}
