package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func commitTestLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestMutationSuccessWaitsForPersistence(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			persisted := false
			handler := persistBeforeResponse(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Result", "ready")
				writeSuccess(w, r, http.StatusCreated, map[string]string{"id": "created-item"})
			}), func(ctx context.Context) error {
				if recorder.Flushed || recorder.Body.Len() != 0 || recorder.Header().Get("X-Result") != "" {
					t.Fatal("持久化前泄露响应")
				}
				if _, ok := ctx.Deadline(); !ok {
					t.Fatal("提交缺少超时")
				}
				persisted = true
				return nil
			}, commitTestLogger())
			handler.ServeHTTP(recorder, httptest.NewRequest(method, "/api/v1/works", nil))
			if !persisted || recorder.Code != http.StatusCreated || recorder.Header().Get("X-Result") != "ready" || !strings.Contains(recorder.Body.String(), "created-item") {
				t.Fatal("提交后未发送原始响应")
			}
		})
	}
}

func TestMutationFailureReturnsUnconfirmedWithoutSuccessData(t *testing.T) {
	recorder := httptest.NewRecorder()
	handler := middleware.RequestID(persistBeforeResponse(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "https://example.invalid")
		w.Header().Set("Content-Length", "999")
		w.Header().Set("Content-Disposition", "attachment; filename=result.zip")
		w.Header().Set("Location", "/created-item")
		w.Header().Set("Set-Cookie", "test-session=placeholder")
		writeSuccess(w, r, http.StatusOK, "success-payload")
	}), func(context.Context) error { return errors.New("database offline") }, commitTestLogger()))
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil))
	var body struct {
		Code      int    `json:"code"`
		Data      any    `json:"data"`
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 503 || body.Code != 1504 || body.Data != nil || body.RequestID == "" || body.RequestID == "unavailable" {
		t.Fatalf("未返回结果未确认错误：%s", recorder.Body.String())
	}
	for _, name := range []string{"Content-Length", "Content-Disposition", "Location", "Set-Cookie"} {
		if recorder.Header().Get(name) != "" {
			t.Fatalf("泄露成功响应头 %s", name)
		}
	}
	if strings.Contains(recorder.Body.String(), "success-payload") || strings.Contains(recorder.Body.String(), "database offline") {
		t.Fatal("泄露成功数据或内部错误")
	}
	if recorder.Header().Get("Access-Control-Allow-Origin") == "" || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("跨域/缓存响应头不正确")
	}
}

func TestRejectedMutationStillPersistsSecurityState(t *testing.T) {
	for _, persistError := range []error{nil, errors.New("offline")} {
		called := false
		recorder := httptest.NewRecorder()
		handler := persistBeforeResponse(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeError(w, r, apperr.Unauthorized("凭证无效")) }), func(context.Context) error { called = true; return persistError }, commitTestLogger())
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/login", nil))
		if !called || recorder.Code != 401 || !strings.Contains(recorder.Body.String(), "1002") {
			t.Fatal("认证失败计数未提交，或原错误被覆盖")
		}
	}
}

func TestReadRequestsKeepStreamingResponseWriter(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		recorder := httptest.NewRecorder()
		handler := persistBeforeResponse(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if w != recorder {
				t.Fatal("只读响应被缓冲")
			}
			_, _ = w.Write([]byte("event: progress\n\n"))
			w.(http.Flusher).Flush()
		}), func(context.Context) error { t.Fatal("只读请求不应触发写入"); return nil }, commitTestLogger())
		handler.ServeHTTP(recorder, httptest.NewRequest(method, "/events", nil))
		if !recorder.Flushed {
			t.Fatal("SSE 无法 flush")
		}
	}
}

func TestMutationCommitOutlivesClientCancellation(t *testing.T) {
	type contextKey struct{}
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), contextKey{}, "trace-value"))
	cancel()
	handler := persistBeforeResponse(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }), func(commitCtx context.Context) error {
		if commitCtx.Err() != nil || commitCtx.Value(contextKey{}) != "trace-value" {
			t.Fatal("提交继承了取消状态或丢失链路上下文")
		}
		return nil
	}, commitTestLogger())
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/save", nil).WithContext(ctx))
}

func TestOversizeMutationDoesNotLeakPartialResponse(t *testing.T) {
	recorder := httptest.NewRecorder()
	commits := 0
	handler := persistBeforeResponse(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("x"), maxMutationResponseBytes))
		if _, err := w.Write([]byte("overflow")); !errors.Is(err, errMutationResponseTooLarge) {
			t.Fatal("没有限制响应缓冲区")
		}
	}), func(context.Context) error { commits++; return nil }, commitTestLogger())
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/export", nil))
	if commits != 1 || recorder.Code != 503 || recorder.Body.Len() > 1024 {
		t.Fatal("过大响应被部分发送或跳过提交")
	}
}

func TestPanicDoesNotSendBufferedSuccess(t *testing.T) {
	recorder := httptest.NewRecorder()
	handler := persistBeforeResponse(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not-committed"))
		panic("test panic")
	}), func(context.Context) error { t.Fatal("panic 不应正常提交"); return nil }, commitTestLogger())
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic 未传给恢复中间件")
			}
		}()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/panic", nil))
	}()
	if recorder.Body.Len() != 0 {
		t.Fatal("panic 前的成功响应被发送")
	}
}

func TestJSONEncodingFailureHasErrorStatus(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeJSONResponse(recorder, http.StatusOK, envelope{Code: 0, Data: make(chan int), RequestID: "test-request"})
	if recorder.Code != 500 || !strings.Contains(recorder.Body.String(), `"requestId":"test-request"`) || !strings.Contains(recorder.Body.String(), `"code":5000`) {
		t.Fatalf("编码失败仍显示成功：%s", recorder.Body.String())
	}
}
