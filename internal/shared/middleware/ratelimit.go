package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
)

type RateLimitRule struct {
	PathPrefix  string
	MaxRequests int
	Window      time.Duration
}

// PerUserRateLimit ограничивает число запросов на аутентифицированного пользователя
// (по умолчанию 100 запросов/мин). Должен применяться ПОСЛЕ WithAccess
// Если пользователь в контексте отсутствует, лимит применяется по IP
func PerUserRateLimit(redisClient *redis.Client, maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}

			subject := "ip:" + extractIP(r)
			if acc, ok := GetAuthFromContext(r); ok {
				subject = fmt.Sprintf("user:%d", acc.ID)
			}

			bucket := time.Now().Unix() / int64(window.Seconds())
			key := fmt.Sprintf("rl:user:%s:%d", subject, bucket)

			ctx := r.Context()
			count, err := redisClient.Incr(ctx, key).Result()
			if err != nil {
				next.ServeHTTP(w, r) // fail-open
				return
			}
			if count == 1 {
				redisClient.Expire(ctx, key, window+time.Second)
			}
			if count > int64(maxRequests) {
				w.Header().Set("Retry-After", fmt.Sprintf("%d", int(window.Seconds())))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprintf(w, `{"error":"rate_limit_exceeded","message":"Too many requests. Try again later.","code":429}`)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// extractIP возвращает X-Forwarded-For, X-Real-IP или RemoteAddr. Можно еще попробовать вытащить другими способами IPшники,
// но это задача уже черезчур
func extractIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.SplitN(xff, ",", 2)
		ip := strings.TrimSpace(parts[0])
		if ip != "" {
			return ip
		}
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
