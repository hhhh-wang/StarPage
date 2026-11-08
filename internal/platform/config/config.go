package config

import (
	"os"
	"strings"
)

// Config contains process-level settings required by the API and worker.
// Secrets are injected through environment variables and never committed.
type Config struct {
	Environment    string
	HTTPAddr       string
	DatabaseURL    string
	RedisURL       string
	AllowedOrigins []string
}

func Load() Config {
	return Config{
		Environment:    valueOrDefault("APP_ENV", "development"),
		HTTPAddr:       valueOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		RedisURL:       os.Getenv("REDIS_URL"),
		AllowedOrigins: splitCSV(valueOrDefault("ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5180,http://localhost:5181")),
	}
}

func valueOrDefault(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
