package httpserver

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func pathParam(r *http.Request, key string) string {
	return strings.TrimSpace(chi.URLParam(r, key))
}

func queryString(r *http.Request, key, fallback string) string {
	if value := strings.TrimSpace(r.URL.Query().Get(key)); value != "" {
		return value
	}
	return fallback
}

func queryInt(r *http.Request, key string, fallback int) int {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func queryBool(r *http.Request, key string, fallback bool) bool {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func requirePathParam(r *http.Request, key string) (string, error) {
	value := pathParam(r, key)
	if value == "" {
		return "", apperr.BadRequest("缺少路径参数 " + key)
	}
	return value, nil
}

func workFilter(r *http.Request) app.WorkFilter {
	return app.WorkFilter{
		Type:     queryString(r, "type", ""),
		Status:   queryString(r, "status", ""),
		SeriesID: queryString(r, "seriesId", ""),
		Query:    queryString(r, "q", ""),
		Sort:     queryString(r, "sort", ""),
		Trashed:  queryString(r, "view", "") == "trash",
		Page:     queryInt(r, "page", 1),
		PageSize: queryInt(r, "pageSize", 24),
	}
}

func jobFilter(r *http.Request) app.JobFilter {
	return app.JobFilter{
		RequestID:  queryString(r, "requestId", ""),
		RequestKey: queryString(r, "requestKey", ""),
		Status:     queryString(r, "status", ""),
		Capability: queryString(r, "capability", ""),
		Tool:       queryString(r, "tool", ""),
		Page:       queryInt(r, "page", 1),
		PageSize:   queryInt(r, "pageSize", 20),
	}
}
