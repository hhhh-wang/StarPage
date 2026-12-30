package httpserver

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/platform/worker"
)

// 独立 Worker 通过 HTTP 等待完整渲染。普通接口沿用原请求时限。
func requestTimeout(next http.Handler) http.Handler {
	regular := middleware.Timeout(time.Minute)(next)
	process := middleware.Timeout(worker.ProcessTimeout)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/internal/jobs/") && strings.HasSuffix(r.URL.Path, "/process") {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(worker.ProcessTimeout + 5*time.Second))
			process.ServeHTTP(w, r)
			return
		}
		regular.ServeHTTP(w, r)
	})
}

type actorContextKey struct{}

type rateBucket struct {
	Count   int
	ResetAt time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]rateBucket
	lastSweep time.Time
	remote    *redisRateLimiter
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: map[string]rateBucket{}, lastSweep: time.Now()}
}

func (l *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	if l.remote != nil {
		allowed, err := l.remote.allow(key, limit, window)
		if err == nil {
			return allowed
		}
		l.remote.logger.Warn("distributed rate limiter unavailable; using process-local fallback", "error", err)
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= 5*time.Minute {
		for bucketKey, bucket := range l.buckets {
			if bucket.ResetAt.Before(now) {
				delete(l.buckets, bucketKey)
			}
		}
		l.lastSweep = now
	}
	bucket := l.buckets[key]
	if bucket.ResetAt.Before(now) {
		bucket = rateBucket{ResetAt: now.Add(window)}
	}
	bucket.Count++
	l.buckets[key] = bucket
	return bucket.Count <= limit
}

func newConfiguredRateLimiter(redisURL string, logger *slog.Logger) *rateLimiter {
	limiter := newRateLimiter()
	if strings.TrimSpace(redisURL) == "" {
		return limiter
	}
	remote, err := newRedisRateLimiter(redisURL, logger)
	if err != nil {
		logger.Warn("distributed rate limiter disabled", "error", err)
		return limiter
	}
	limiter.remote = remote
	return limiter
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func actorFrom(r *http.Request) identity.Actor {
	actor, _ := r.Context().Value(actorContextKey{}).(identity.Actor)
	return actor
}

func withActor(r *http.Request, actor identity.Actor) *http.Request {
	return r.WithContext(contextWithActor(r, actor))
}

func contextWithActor(r *http.Request, actor identity.Actor) context.Context {
	return context.WithValue(r.Context(), actorContextKey{}, actor)
}

func bearerToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return ""
}

// globalAPIRateLimit caps aggregate API traffic per process so one noisy
// caller cannot exhaust worker/DB capacity even when per-IP buckets are
// distributed across many addresses. Multi-instance deployments should back
// this with a shared Redis bucket in front of every replica.
func (s *server) globalAPIRateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/healthz" || path == "/metrics" || !strings.HasPrefix(path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		limit := s.cfg.GlobalAPILimit
		if limit <= 0 {
			limit = 3000
		}
		window := s.cfg.GlobalAPIWindow
		if window <= 0 {
			window = time.Minute
		}
		if !s.limiter.allow("global:api", limit, window) {
			writeError(w, r, apperr.TooManyRequests("平台请求已达到全局容量上限，请稍后重试"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// maintenanceGate blocks user-facing traffic while an operator enables
// maintenance mode. Health checks, metrics, admin/org consoles and webhooks stay
// reachable so the platform can still be operated and recovered.
func (s *server) maintenanceGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		settings := s.service.Settings()
		if !settings.MaintenanceMode {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if path == "/healthz" || path == "/metrics" ||
			strings.HasPrefix(path, "/api/admin/") ||
			strings.HasPrefix(path, "/api/org/") ||
			strings.HasPrefix(path, "/internal/") ||
			strings.HasPrefix(path, "/webhooks/") {
			next.ServeHTTP(w, r)
			return
		}
		// 前端需要读取公开配置才能展示维护提示，因此保留该只读入口。
		if path == "/api/v1/public/config" && r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && (strings.HasPrefix(path, "/api/public/") || !strings.HasPrefix(path, "/api/")) {
			next.ServeHTTP(w, r)
			return
		}
		writeError(w, r, apperr.ServiceUnavailable(settings.MaintenanceNotice))
	})
}

func (s *server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, r, apperr.Unauthorized("请先登录"))
			return
		}
		actor, err := s.service.VerifyUserTokenContext(r.Context(), token)
		if err != nil {
			writeError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(contextWithActor(r, actor)))
	})
}

func (s *server) optionalUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		actor, err := s.service.VerifyUserTokenContext(r.Context(), token)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(contextWithActor(r, actor)))
	})
}

func (s *server) requireAdmin(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token == "" {
				writeError(w, r, apperr.Unauthorized("请先登录管理后台"))
				return
			}
			actor, err := s.service.VerifyAdminTokenContext(r.Context(), token)
			if err != nil {
				writeError(w, r, err)
				return
			}
			if permission != "" && !identity.HasAdminPermission(actor.Role, permission) {
				writeError(w, r, apperr.Forbidden("当前管理员角色无此操作权限"))
				return
			}
			actor.IP = clientIP(r)
			actor.RequestID = middleware.GetReqID(r.Context())
			next.ServeHTTP(w, r.WithContext(contextWithActor(r, actor)))
		})
	}
}

func (s *server) requireOrg(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, r, apperr.Unauthorized("请先登录机构后台"))
			return
		}
		actor, err := s.service.VerifyOrgTokenContext(r.Context(), token)
		if err != nil {
			writeError(w, r, err)
			return
		}
		actor.IP = clientIP(r)
		actor.RequestID = middleware.GetReqID(r.Context())
		next.ServeHTTP(w, r.WithContext(contextWithActor(r, actor)))
	})
}

func (s *server) requireOrgPermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := s.service.RequireOrgPermission(actorFrom(r), permission); err != nil {
				writeError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func privateNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(self), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// mutationOriginGuard blocks browser-origin writes before they reach a handler.
// API clients without Origin headers remain supported, while bearer-token
// requests from an unlisted web origin or an explicit cross-site fetch are
// rejected even if CORS would otherwise omit response headers.
func mutationOriginGuard(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origin = strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
		if origin != "" {
			allowed[origin] = true
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
				next.ServeHTTP(w, r)
				return
			}
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
				writeError(w, r, apperr.Forbidden("跨站写请求不受信任"))
				return
			}
			origin := strings.ToLower(strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/"))
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			if origin == "null" || !allowed[origin] {
				writeError(w, r, apperr.Forbidden("请求来源不受信任"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *server) persistMutations(next http.Handler) http.Handler {
	buffered := persistBeforeResponse(next, func(ctx context.Context) error {
		return s.service.PersistStateMutation(ctx)
	}, s.logger, func(ctx context.Context) error {
		database.DiscardSMSConsumption(ctx)
		return s.service.PersistFailedStateMutation(ctx)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/api/v1/auth/sms/send", "/api/v1/me/guardian-consent/request-code":
				// 刷新维护状态后释放全站写入口。发码按已提交的账号信息单独处理。
				if err := s.service.RefreshCommittedState(r.Context()); err != nil {
					writeError(w, r, err)
					return
				}
				next.ServeHTTP(w, r)
				return
			case "/api/v1/auth/login", "/api/v1/auth/password/reset", "/api/v1/me/guardian-consent":
				r = r.WithContext(database.WithSMSConsumption(r.Context()))
			}
		}
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if strings.HasPrefix(r.URL.Path, "/internal/jobs/") {
				next.ServeHTTP(w, r)
				return
			}
			mutationContext, release, err := s.service.BeginStateMutationContext(r.Context())
			if err != nil {
				writeError(w, r, err)
				return
			}
			defer release()
			r = r.WithContext(mutationContext)
		case http.MethodGet:
			if strings.HasPrefix(r.URL.Path, "/api/") {
				if err := s.service.RefreshCommittedState(r.Context()); err != nil {
					writeError(w, r, err)
					return
				}
			}
		}
		buffered.ServeHTTP(w, r)
	})
}
