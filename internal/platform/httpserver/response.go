package httpserver

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type envelope struct {
	Code      any    `json:"code"`
	Data      any    `json:"data"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

func requestID(r *http.Request) string {
	if id := middleware.GetReqID(r.Context()); id != "" {
		return id
	}
	return "unavailable"
}

func writeSuccess(w http.ResponseWriter, r *http.Request, status int, data any) {
	writeJSONResponse(w, status, envelope{
		Code:      0,
		Data:      data,
		Message:   "ok",
		RequestID: requestID(r),
	})
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var appError *apperr.Error
	if errors.As(err, &appError) {
		writeJSONResponse(w, appError.Status, envelope{
			Code:      appError.Code,
			Data:      nil,
			Message:   appError.Message,
			RequestID: requestID(r),
		})
		return
	}
	writeJSONResponse(w, http.StatusInternalServerError, envelope{
		Code:      5000,
		Data:      nil,
		Message:   "服务暂时不可用，请稍后重试",
		RequestID: requestID(r),
	})
}

func writeJSONResponse(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		slog.Error("encode response", "error", err)
		status = http.StatusInternalServerError
		id := "unavailable"
		if response, ok := value.(envelope); ok {
			id = response.RequestID
		}
		body, _ = json.Marshal(envelope{Code: 5000, Data: nil, Message: "响应无法生成", RequestID: id})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

func decodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var value T
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&value); err != nil {
		return value, apperr.BadRequest("请求内容格式不正确")
	}
	return value, nil
}
