package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/version"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

type serviceInfo struct {
	Name        string `json:"name"`
	Status      string `json:"status"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
	Time        string `json:"time"`
}

func NewRouter(cfg config.Config, logger *slog.Logger) http.Handler {
	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(middleware.Timeout(30 * time.Second))
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.AllowedOrigins,
		AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	router.Get("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"service": "starpage-api",
			"docs":    "/api/v1/healthz",
		})
	})
	router.Get("/healthz", healthHandler(cfg, "api"))

	router.Route("/api/v1", func(r chi.Router) {
		r.Get("/healthz", healthHandler(cfg, "user-api"))
	})

	router.Route("/api/admin/v1", func(r chi.Router) {
		r.Get("/healthz", healthHandler(cfg, "admin-api"))
	})

	router.Route("/api/org/v1", func(r chi.Router) {
		r.Get("/healthz", healthHandler(cfg, "org-api"))
	})

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"code":    "not_found",
			"message": "route not found",
		})
	})

	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"code":    "method_not_allowed",
			"message": "method not allowed",
		})
	})

	logger.Debug("http router configured")
	return router
}

func healthHandler(cfg config.Config, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, serviceInfo{
			Name:        name,
			Status:      "ok",
			Environment: cfg.Environment,
			Version:     version.Version,
			Time:        time.Now().UTC().Format(time.RFC3339),
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
