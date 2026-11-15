package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

func TestPostgresHTTPWorkerLeaseFailureConfirmationAndRequestTraceReplay(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	cfg.WorkerToken = postgresHTTPSecret(t)
	fixture.handler = NewRouterWithService(cfg, commitTestLogger(), fixture.service)
	session := cmsHTTPData[app.AuthSession](t, fixture.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: postgresHTTPSecret(t), Nickname: "任务请求测试作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	before, err := fixture.service.BillingOverview(session.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	call := func(path, token, lease, trace string, worker bool, expected int) *httptest.ResponseRecorder {
		t.Helper()
		body := `{}`
		if strings.Contains(path, "/runs") {
			body = `{"prompt":"同一 HTTP 请求只创建一任务"}`
		}
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if worker {
			request.Header.Set("X-Worker-Token", cfg.WorkerToken)
		}
		request.Header.Set("X-Worker-Lease", lease)
		request.Header.Set("X-Request-ID", trace)
		recorder := httptest.NewRecorder()
		fixture.handler.ServeHTTP(recorder, request)
		if recorder.Code != expected {
			t.Fatalf("worker/trace HTTP status %d; expected %d", recorder.Code, expected)
		}
		return recorder
	}
	original := cmsHTTPData[ai.Job](t, call("/api/v1/tools/chat/runs", session.AccessToken, "", "original-http-trace", false, http.StatusAccepted))
	replayed := cmsHTTPData[ai.Job](t, call("/api/v1/tools/chat/runs", session.AccessToken, "", "original-http-trace", false, http.StatusAccepted))
	if original.ID != replayed.ID || original.RequestID != "original-http-trace" || original.RequestKey == "" {
		t.Fatal("a repeated HTTP trace created another task or lost the original request context")
	}
	requested := cmsHTTPData[app.JobList](t, fixture.request(t, http.MethodGet, "/api/v1/jobs?requestId=original-http-trace", session.AccessToken, nil, http.StatusOK))
	if requested.Total != 1 || requested.Items[0].ID != original.ID {
		t.Fatal("the original trace did not locate its committed task")
	}
	queue, err := database.OpenStateStore(context.Background(), cfg.DatabaseURL, cfg.DatabaseSchema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(queue.Close)
	lease, err := queue.ClaimWorkerTask(context.Background(), "http-worker", time.Minute)
	if err != nil || lease == nil || lease.ID != original.ID {
		t.Fatal("the HTTP task did not have a committed queue record", err)
	}
	var payload struct {
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(lease.Payload, &payload); err != nil || payload.RequestID != original.RequestID {
		t.Fatal("the worker queue lost the originating request trace", err)
	}
	path := "/internal/jobs/" + original.ID
	call(path+"/process", session.AccessToken, lease.WorkerID, "bearer-cannot-run-worker", false, http.StatusUnauthorized)
	call(path+"/process", "", "", "missing-lease", true, http.StatusConflict)
	call(path+"/fail", "", "wrong-lease", "wrong-lease", true, http.StatusConflict)
	for range 2 {
		response := call(path+"/fail", "", lease.WorkerID, original.RequestID, true, http.StatusOK)
		if strings.Contains(response.Body.String(), lease.WorkerID) {
			t.Fatal("the internal lease was copied into a user-readable response")
		}
	}
	view, err := queue.LoadAccountLedger(context.Background(), original.OwnerID)
	if err != nil || view.Account.Balance != before.Account.Balance || view.Account.Held != 0 {
		t.Fatal("worker failure confirmation did not release the original reservation", err)
	}
	releases := 0
	for _, entry := range view.Ledger {
		if entry.RefID == original.ID && entry.Type == billing.LedgerRelease {
			releases++
		}
	}
	if releases != 1 {
		t.Fatal("failure replay released the reservation more than once")
	}
	if _, err := connection.Exec(context.Background(), "UPDATE async_worker_tasks SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", original.ID); err != nil {
		t.Fatal(err)
	}
	call(path+"/fail", "", lease.WorkerID, "expired-lease", true, http.StatusConflict)
}
