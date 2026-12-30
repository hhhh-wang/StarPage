package httpserver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

const maxMutationResponseBytes = 16 << 20

var errMutationResponseTooLarge = errors.New("mutation response exceeds buffer limit")

// 写接口响应有限缓冲到持久化确认后；GET 下载与 SSE 始终使用原 ResponseWriter。
// 503 表示提交结果未知，不能声称内存变更、外部副作用或后续重试已经回滚。
func persistBeforeResponse(next http.Handler, persist func(context.Context) error, logger *slog.Logger, failedPersist ...func(context.Context) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			next.ServeHTTP(w, r)
			return
		}
		pending := &mutationResponse{header: w.Header().Clone()}
		next.ServeHTTP(pending, r)
		if pending.status == 0 {
			pending.WriteHeader(http.StatusOK)
		}
		// 即使客户端断开，也完成有界的提交尝试；保留请求链路上下文。
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
		defer cancel()
		commit := persist
		if pending.status >= http.StatusBadRequest && len(failedPersist) > 0 && failedPersist[0] != nil {
			commit = failedPersist[0]
		}
		err := commit(ctx)
		if err != nil {
			logger.Error("application state commit unconfirmed", "error", err, "requestId", requestID(r))
		}
		if pending.err != nil {
			logger.Error("mutation response unavailable", "error", pending.err, "requestId", requestID(r))
		}
		copyResponseHeaders(w.Header(), pending.committedHeader)
		if pending.err != nil || (err != nil && pending.status < http.StatusBadRequest) {
			// 不泄露成功分支的 Token、Cookie、重定向地址或附件元信息。
			for _, name := range []string{"Content-Length", "Content-Encoding", "Content-Disposition", "Location", "Set-Cookie", "ETag", "Last-Modified", "Trailer"} {
				w.Header().Del(name)
			}
			if r.URL.Path == "/api/admin/v1/admins" || strings.HasPrefix(r.URL.Path, "/api/admin/v1/admins/") {
				adminAuthenticationHeaders(w)
			} else {
				w.Header().Set("Cache-Control", "no-store")
			}
			if errors.Is(err, database.ErrStateConflict) {
				writeError(w, r, apperr.Conflict("状态已在其他窗口更新，本次操作未保存，请查询最新状态后重试"))
			} else {
				writeError(w, r, apperr.CommitUnconfirmed())
			}
			return
		}
		w.WriteHeader(pending.status)
		_, _ = w.Write(pending.body.Bytes())
	})
}

func copyResponseHeaders(destination, source http.Header) {
	for key := range destination {
		delete(destination, key)
	}
	for key, values := range source {
		destination[key] = append([]string(nil), values...)
	}
}

type mutationResponse struct {
	header          http.Header
	committedHeader http.Header
	status          int
	body            bytes.Buffer
	err             error
}

func (w *mutationResponse) Header() http.Header { return w.header }

func (w *mutationResponse) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	if status < 100 || status > 999 {
		panic("invalid HTTP response status")
	}
	if status < 200 {
		return
	}
	w.status = status
	w.committedHeader = w.header.Clone()
}

func (w *mutationResponse) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.err != nil {
		return 0, w.err
	}
	if len(body) > maxMutationResponseBytes-w.body.Len() {
		w.err = errMutationResponseTooLarge
		w.body.Reset()
		return 0, w.err
	}
	return w.body.Write(body)
}
