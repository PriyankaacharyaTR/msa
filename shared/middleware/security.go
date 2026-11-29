// Package middleware provides reusable HTTP security middleware for all platform services.
package middleware

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ── Security Headers ──────────────────────────────────────────────────────────

// SecureHeaders adds conservative security response headers to every response.
func SecureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self' cdn.jsdelivr.net; style-src 'self' 'unsafe-inline'")
		next.ServeHTTP(w, r)
	})
}

// ── CORS ──────────────────────────────────────────────────────────────────────

// CORSConfig holds CORS policy settings.
type CORSConfig struct {
	AllowedOrigins []string // "*" means any origin; list specific origins in production
	AllowedMethods []string
	AllowedHeaders []string
	MaxAge         int // seconds
}

// DefaultCORSConfig returns a permissive config suitable for local development.
func DefaultCORSConfig() CORSConfig {
	allowed := os.Getenv("CORS_ALLOWED_ORIGINS")
	origins := []string{"*"}
	if allowed != "" {
		origins = strings.Split(allowed, ",")
	}
	return CORSConfig{
		AllowedOrigins: origins,
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type", "Authorization", "X-Trace-Id", "X-Span-Id", "X-Service-Name", "traceparent", "tracestate"},
		MaxAge:         3600,
	}
}

// CORS applies Cross-Origin Resource Sharing headers.
func CORS(cfg CORSConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				allowed := false
				for _, o := range cfg.AllowedOrigins {
					if o == "*" || o == origin {
						allowed = true
						break
					}
				}
				if allowed {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Methods", strings.Join(cfg.AllowedMethods, ", "))
					w.Header().Set("Access-Control-Allow-Headers", strings.Join(cfg.AllowedHeaders, ", "))
					w.Header().Set("Access-Control-Max-Age", strconv.Itoa(cfg.MaxAge))
					w.Header().Set("Vary", "Origin")
				}
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ── Rate Limiter ──────────────────────────────────────────────────────────────

// entry tracks request count and window start for one client.
type entry struct {
	count     int
	windowEnd time.Time
}

// RateLimiter is a simple per-IP token-bucket rate limiter using a sliding window.
type RateLimiter struct {
	mu          sync.Mutex
	clients     map[string]*entry
	maxRequests int
	window      time.Duration
}

// NewRateLimiter creates a limiter allowing maxReqs within window per unique IP.
func NewRateLimiter(maxReqs int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		clients:     make(map[string]*entry),
		maxRequests: maxReqs,
		window:      window,
	}
	go rl.cleanup()
	return rl
}

func (rl *RateLimiter) cleanup() {
	for range time.Tick(5 * time.Minute) {
		rl.mu.Lock()
		now := time.Now()
		for ip, e := range rl.clients {
			if now.After(e.windowEnd) {
				delete(rl.clients, ip)
			}
		}
		rl.mu.Unlock()
	}
}

// Allow returns true if the request is within the rate limit.
func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	e, ok := rl.clients[ip]
	if !ok || now.After(e.windowEnd) {
		rl.clients[ip] = &entry{count: 1, windowEnd: now.Add(rl.window)}
		return true
	}
	e.count++
	return e.count <= rl.maxRequests
}

// RateLimit returns middleware that rejects requests exceeding the rate limit.
func RateLimit(rl *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r)
			if !rl.Allow(ip) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprintf(w, `{"error":"Too Many Requests","message":"rate limit exceeded","code":429}`)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP extracts the best IP address from request headers.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if parts := strings.SplitN(xff, ",", 2); len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	// Strip port
	addr := r.RemoteAddr
	if idx := strings.LastIndex(addr, ":"); idx != -1 {
		return addr[:idx]
	}
	return addr
}

// ── Request Size Limiter ──────────────────────────────────────────────────────

// MaxBodySize limits incoming request body size to prevent large-payload attacks.
func MaxBodySize(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}

// ── Chain ─────────────────────────────────────────────────────────────────────

// Chain applies middleware in order: first listed = outermost.
func Chain(h http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}
