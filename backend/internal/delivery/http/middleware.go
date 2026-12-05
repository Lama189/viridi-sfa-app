package http

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/redis"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/logger"
	"github.com/Lama189/viridi-sfa-app/backend/internal/metrics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type ctxKey string

const (
	ctxKeyRequestID ctxKey = "request_id"
	ctxKeyEmployee  ctxKey = "employee"
	ctxKeyClient    ctxKey = "client"
)

func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", reqID)
		ctx := logger.WithRequestID(r.Context(), reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func LoggingAndMetricsMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

			next.ServeHTTP(rec, r)

			dur := time.Since(start)
			routePattern := r.URL.Path
			if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePattern() != "" {
				routePattern = rctx.RoutePattern()
			}

			metrics.HTTPRequestsTotal.WithLabelValues(r.Method, routePattern, strconv.Itoa(rec.status)).Inc()
			metrics.HTTPRequestDurationSeconds.WithLabelValues(r.Method, routePattern).Observe(dur.Seconds())

			log.InfoContext(r.Context(), "http request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Duration("duration", dur),
			)
		})
	}
}

func CORSMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	allowAll := false
	originSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if o == "*" {
			allowAll = true
		}
		originSet[o] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if _, ok := originSet[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "*")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type RateRule struct {
	Prefix string
	Limit  int
	Window int
}

func RateLimitMiddleware(limiter *redis.RateLimiter, defaultLimit, defaultWindow int, rules []RateRule) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if limiter == nil {
				next.ServeHTTP(w, r)
				return
			}

			limit, window := defaultLimit, defaultWindow
			for _, rule := range rules {
				if strings.HasPrefix(r.URL.Path, rule.Prefix) {
					limit = rule.Limit
					window = rule.Window
					break
				}
			}

			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				ip = strings.TrimSpace(strings.Split(xff, ",")[0])
			}

			key := ip + ":" + r.URL.Path
			allowed, _ := limiter.Allow(r.Context(), key, limit, window)
			if !allowed {
				writeJSON(w, http.StatusTooManyRequests, map[string]any{"detail": "Too many requests"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractBearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func AuthEmployeeMiddleware(sec *security.Utils, authSvc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := extractBearer(r)
			if tok == "" {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			claims, err := sec.VerifyToken(tok, "access")
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			userType, _ := claims["user_type"].(string)
			if userType != "" && userType != "employee" {
				writeError(w, domain.ErrForbidden)
				return
			}
			sub, _ := claims["sub"].(string)
			empID, err := uuid.Parse(sub)
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			emp, err := authSvc.GetAuthenticatedEmployee(r.Context(), empID)
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			if !emp.IsActive {
				writeError(w, domain.ErrUserNotActive)
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyEmployee, emp)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireRoles(roles ...domain.EmployeeRole) func(http.Handler) http.Handler {
	allowed := make(map[domain.EmployeeRole]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			emp := getEmployee(r.Context())
			if emp == nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			if _, ok := allowed[emp.Role]; !ok {
				writeError(w, domain.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func AuthClientMiddleware(sec *security.Utils, authSvc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := extractBearer(r)
			if tok == "" {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			claims, err := sec.VerifyToken(tok, "access")
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			sub, _ := claims["sub"].(string)
			clientID, err := uuid.Parse(sub)
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			cl, err := authSvc.GetAuthenticatedClient(r.Context(), clientID)
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			if !cl.IsActive {
				writeError(w, domain.ErrUserNotActive)
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyClient, cl)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func AuthAnyUserMiddleware(sec *security.Utils, authSvc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := extractBearer(r)
			if tok == "" {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			claims, err := sec.VerifyToken(tok, "access")
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			sub, _ := claims["sub"].(string)
			userID, err := uuid.Parse(sub)
			if err != nil {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			if ut, _ := claims["user_type"].(string); ut == "client" {
				cl, err := authSvc.GetAuthenticatedClient(r.Context(), userID)
				if err != nil || !cl.IsActive {
					writeError(w, domain.ErrUnauthorized)
					return
				}
				ctx := context.WithValue(r.Context(), ctxKeyClient, cl)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			emp, err := authSvc.GetAuthenticatedEmployee(r.Context(), userID)
			if err != nil || !emp.IsActive {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyEmployee, emp)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func AuthB2CAPIKeyMiddleware(expectedKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if expectedKey == "" {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			got := r.Header.Get("X-API-Key")
			if got == "" {
				got = extractBearer(r)
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(expectedKey)) != 1 {
				writeError(w, domain.ErrUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func getEmployee(ctx context.Context) *domain.AuthenticatedEmployee {
	v, _ := ctx.Value(ctxKeyEmployee).(*domain.AuthenticatedEmployee)
	return v
}

func getClient(ctx context.Context) *domain.AuthenticatedClient {
	v, _ := ctx.Value(ctxKeyClient).(*domain.AuthenticatedClient)
	return v
}
