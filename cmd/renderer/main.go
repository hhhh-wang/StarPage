package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/renderer"
)

func main() {
	address := envOr("RENDERER_ADDR", "127.0.0.1:8081")
	token := os.Getenv("RENDERER_TOKEN")
	chromePath := envOr("CHROME_PATH", "")
	if chromePath == "" {
		log.Fatal("CHROME_PATH is required")
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	server := &http.Server{
		Addr: address,
		Handler: renderer.NewHandler(token, &renderer.Chrome{
			Path: chromePath, Timeout: 45 * time.Second,
		}, logger),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	logger.Info("renderer started", "address", address, "chrome", chromePath)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
