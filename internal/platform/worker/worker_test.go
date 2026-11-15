package worker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type taskFixture struct {
	task                *database.WorkerTask
	err                 error
	id                  string
	key                 string
	completed, requeued int
	status              string
	queueContextErr     error
}

func (f *taskFixture) ClaimWorkerTask(context.Context, string, time.Duration) (*database.WorkerTask, error) {
	return f.task, nil
}
func (f *taskFixture) CompleteWorkerTask(ctx context.Context, id, key, status, _ string) error {
	f.queueContextErr = ctx.Err()
	f.id, f.key = id, key
	f.completed++
	f.status = status
	return f.err
}
func (f *taskFixture) RequeueWorkerTask(ctx context.Context, id, key string, _ time.Duration, _ string) error {
	f.queueContextErr = ctx.Err()
	f.id, f.key = id, key
	f.requeued++
	return f.err
}

type processorFixture struct {
	process func(context.Context, string, string) (*JobResult, error)
}

func (p processorFixture) ProcessJob(ctx context.Context, id, token string) (*JobResult, error) {
	return p.process(ctx, id, token)
}

func (p processorFixture) FailJob(ctx context.Context, id, token string) (*JobResult, error) {
	return p.process(ctx, id, token)
}

func TestCanceledWorkerRequeuesItsLeaseWithABoundedLiveContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &taskFixture{task: &database.WorkerTask{ID: "job-test", Kind: "ai_job", Payload: []byte(`{"jobId":"job-test"}`), WorkerID: "worker/lease", Attempts: 1}}
	runner := &Runner{Store: store, WorkerID: "worker", Processor: processorFixture{process: func(context.Context, string, string) (*JobResult, error) {
		cancel()
		return nil, context.Canceled
	}}}
	if _, err := runner.RunOnce(ctx); err != nil || store.requeued != 1 || store.queueContextErr != nil {
		t.Fatal("shutdown did not release its queue claim for recovery", err, store)
	}
}

func TestWorkerExhaustionWaitsForBusinessFailureAndPointsRelease(t *testing.T) {
	for _, available := range []bool{false, true} {
		t.Run(map[bool]string{false: "API-unavailable", true: "failure-confirmed"}[available], func(t *testing.T) {
			store := &taskFixture{task: &database.WorkerTask{ID: "job-test", Kind: "ai_job", Payload: []byte(`{"jobId":"job-test"}`), WorkerID: "worker/lease", Attempts: maxTaskAttempts}}
			runner := &Runner{Store: store, APIURL: "http://api.example.invalid", WorkerID: "worker", Client: &http.Client{Transport: responseTransport(func(request *http.Request) (*http.Response, error) {
				if !strings.HasSuffix(request.URL.Path, "/job-test/fail") || request.Header.Get("X-Worker-Lease") != "worker/lease" {
					t.Error("an exhausted task executed again or omitted its lease")
				}
				if !available {
					return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(`{"code":1504,"message":"failure confirmation unavailable"}`)), Header: http.Header{}}, nil
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"status":"failed"}}`)), Header: http.Header{}}, nil
			})}}
			processed, err := runner.RunOnce(context.Background())
			if !processed || available && (err != nil || store.completed != 1 || store.requeued != 0 || store.status != "failed") || !available && (err == nil || store.completed != 0 || store.requeued != 1) {
				t.Fatal("the queue became terminal before the business failure was committed", processed, err, store)
			}
		})
	}
}

func TestWorkerConflictDoesNotRequeueAnActiveExecution(t *testing.T) {
	store := &taskFixture{task: &database.WorkerTask{ID: "job-test", Kind: "ai_job", Payload: []byte(`{"jobId":"job-test"}`), WorkerID: "worker/lease", Attempts: 1}}
	runner := &Runner{Store: store, APIURL: "http://api.example.invalid", WorkerID: "worker", Client: &http.Client{Transport: responseTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 409, Body: io.NopCloser(strings.NewReader(`{"code":1005,"message":"execution already running"}`)), Header: http.Header{}}, nil
	})}}
	if _, err := runner.RunOnce(context.Background()); err == nil || store.completed != 0 || store.requeued != 0 {
		t.Fatal("a duplicate execution changed the current lease", err, store)
	}
}

type responseTransport func(*http.Request) (*http.Response, error)

func (f responseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWorkerCompletionCarriesClaimTokenAndReportsStorageFailure(t *testing.T) {
	for _, result := range []string{"succeeded", "queued"} {
		t.Run(result, func(t *testing.T) {
			store := &taskFixture{task: &database.WorkerTask{ID: "job-test", Kind: "ai_job", Payload: []byte(`{"jobId":"job-test"}`), WorkerID: "worker-test/lease-one", Attempts: 1}, err: errors.New("test completion store unavailable")}
			runner := &Runner{Store: store, APIURL: "http://api.example.invalid", WorkerID: "worker-test", Client: &http.Client{Transport: responseTransport(func(request *http.Request) (*http.Response, error) {
				if request.Header.Get("X-Worker-Lease") != "worker-test/lease-one" {
					t.Error("API 请求没有携带当前认领令牌")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"status":"` + result + `"}}`)), Header: http.Header{}}, nil
			})}}
			processed, err := runner.RunOnce(context.Background())
			if !processed || err == nil || store.id != "job-test" || store.key != "worker-test/lease-one" {
				t.Fatal("完成或重排缺少租约，或存储故障被忽略", processed, err, store.id, store.key)
			}
		})
	}
}
