package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type TaskStore interface {
	ClaimWorkerTask(context.Context, string, time.Duration) (*database.WorkerTask, error)
	CompleteWorkerTask(context.Context, string, string, string, string) error
	RequeueWorkerTask(context.Context, string, string, time.Duration, string) error
}

type GenerationStore interface {
	TaskStore
	BeginWorkerGeneration(ctx context.Context, ownerID, provider string) (deadline time.Time, running bool, err error)
	WorkerGenerationWindow(context.Context, string) (deadline time.Time, running bool, err error)
	FinishWorkerGeneration(context.Context) error
}

type Runner struct {
	Store     TaskStore
	APIURL    string
	Token     string
	WorkerID  string
	Lease     time.Duration
	Client    *http.Client
	Logger    *slog.Logger
	Processor Processor
}

type JobResult struct {
	Status     string `json:"status"`
	Attempts   int    `json:"attempts"`
	DeadLetter bool   `json:"deadLetter"`
	Error      string `json:"error"`
}

type Processor interface {
	ProcessJob(context.Context, string, string) (*JobResult, error)
	FailJob(context.Context, string, string) (*JobResult, error)
}

// 给异步渲染之外的租约核验、文件持久化和结算留出时间。
const ProcessTimeout = ai.ExportTimeout + 30*time.Second

const maxTaskAttempts = 20

// 业务取消已提交，仅本次供应商回执未确认。独立 Worker 与进程内执行共用此信号。
const CanceledUsageUnconfirmedCode = 1508

func (r *Runner) Run(ctx context.Context, poll time.Duration) error {
	if r == nil || r.Store == nil {
		return errors.New("worker task store is required")
	}
	if poll <= 0 {
		poll = time.Second
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		if _, err := r.RunOnce(ctx); err != nil && ctx.Err() == nil {
			r.logger().Error("worker task cycle failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (r *Runner) RunOnce(ctx context.Context) (bool, error) {
	if r == nil || r.Store == nil {
		return false, errors.New("worker task store is required")
	}
	lease := r.Lease
	if lease <= 0 {
		lease = 10 * time.Minute
	}
	task, err := r.Store.ClaimWorkerTask(ctx, r.WorkerID, lease)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, nil
	}
	if task.Kind != "ai_job" {
		return true, r.complete(ctx, task, "failed", "unsupported worker task kind: "+task.Kind)
	}
	var payload struct {
		JobID     string `json:"jobId"`
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(task.Payload, &payload); err != nil || payload.JobID != task.ID {
		return true, r.failTask(ctx, task, "worker task payload is invalid")
	}
	if task.Attempts >= maxTaskAttempts {
		return true, r.failTask(ctx, task, "worker task retry limit reached")
	}
	result, statusCode, err := r.processJob(ctx, payload.JobID, task.WorkerID, payload.RequestID)
	if err != nil {
		if statusCode == http.StatusConflict {
			return true, err
		}
		if errors.Is(err, database.ErrCanceledUsageUnconfirmed) {
			return true, errors.Join(err, r.complete(ctx, task, ai.JobCanceled, database.ErrCanceledUsageUnconfirmed.Error()))
		}
		delay := retryDelay(task.Attempts)
		return true, r.requeue(ctx, task, delay, err.Error())
	}
	switch result.Status {
	case "succeeded":
		return true, r.complete(ctx, task, "succeeded", "")
	case "canceled":
		return true, r.complete(ctx, task, "canceled", result.Error)
	case "failed":
		return true, r.complete(ctx, task, "failed", result.Error)
	case "queued":
		return true, r.requeue(ctx, task, retryDelay(task.Attempts), result.Error)
	default:
		return true, r.requeue(ctx, task, retryDelay(task.Attempts),
			fmt.Sprintf("unexpected job status %s (http=%d)", result.Status, statusCode))
	}
}

func (r *Runner) failTask(ctx context.Context, task *database.WorkerTask, reason string) error {
	var payload struct {
		RequestID string `json:"requestId"`
	}
	_ = json.Unmarshal(task.Payload, &payload)
	result, statusCode, err := r.postJobAction(ctx, task.ID, task.WorkerID, "fail", payload.RequestID)
	if err != nil {
		if statusCode == http.StatusNotFound {
			return r.complete(ctx, task, "failed", "business job no longer exists")
		}
		if statusCode == http.StatusConflict {
			return err
		}
		return errors.Join(err, r.requeue(ctx, task, retryDelay(task.Attempts), reason+"; business failure confirmation pending"))
	}
	if result.Status != "failed" && result.Status != "succeeded" && result.Status != "canceled" {
		return r.requeue(ctx, task, retryDelay(task.Attempts), "business failure confirmation is not terminal")
	}
	return r.complete(ctx, task, result.Status, result.Error)
}

func (r *Runner) complete(ctx context.Context, task *database.WorkerTask, status, reason string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return r.Store.CompleteWorkerTask(ctx, task.ID, task.WorkerID, status, reason)
}

func (r *Runner) requeue(ctx context.Context, task *database.WorkerTask, delay time.Duration, reason string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return r.Store.RequeueWorkerTask(ctx, task.ID, task.WorkerID, delay, reason)
}

func (r *Runner) processJob(ctx context.Context, jobID, leaseToken string, requestIDs ...string) (*JobResult, int, error) {
	return r.postJobAction(ctx, jobID, leaseToken, "process", requestIDs...)
}

func (r *Runner) postJobAction(ctx context.Context, jobID, leaseToken, action string, requestIDs ...string) (*JobResult, int, error) {
	if r.Processor != nil {
		var result *JobResult
		var err error
		if action == "fail" {
			result, err = r.Processor.FailJob(ctx, jobID, leaseToken)
		} else {
			result, err = r.Processor.ProcessJob(ctx, jobID, leaseToken)
		}
		status := http.StatusOK
		if err != nil {
			status = http.StatusServiceUnavailable
			var business *apperr.Error
			if errors.As(err, &business) {
				status = business.Status
			}
		}
		return result, status, err
	}
	apiURL := strings.TrimRight(strings.TrimSpace(r.APIURL), "/")
	if apiURL == "" {
		return nil, 0, errors.New("worker API URL is required")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL+"/internal/jobs/"+url.PathEscape(jobID)+"/"+action, bytes.NewReader([]byte(`{}`)))
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Worker-Token", r.Token)
	request.Header.Set("X-Worker-Lease", leaseToken)
	if len(requestIDs) > 0 && requestIDs[0] != "" {
		request.Header.Set("X-Request-ID", requestIDs[0])
	}
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: ProcessTimeout + 10*time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, response.StatusCode, err
	}
	var envelope struct {
		Code    int       `json:"code"`
		Data    JobResult `json:"data"`
		Message string    `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, response.StatusCode, fmt.Errorf(" decode worker API response: %w", err)
	}
	if action == "process" && response.StatusCode == http.StatusServiceUnavailable && envelope.Code == CanceledUsageUnconfirmedCode {
		return nil, response.StatusCode, database.ErrCanceledUsageUnconfirmed
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 || envelope.Code != 0 {
		return nil, response.StatusCode, fmt.Errorf("worker API returned %d: %s", response.StatusCode, envelope.Message)
	}
	return &envelope.Data, response.StatusCode, nil
}

func retryDelay(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	seconds := 1 << minInt(attempts-1, 5)
	return time.Duration(seconds) * time.Second
}

func minInt(first, second int) int {
	if first < second {
		return first
	}
	return second
}

func (r *Runner) logger() *slog.Logger {
	if r.Logger != nil {
		return r.Logger
	}
	return slog.Default()
}

func NewWorkerID(hostname string, pid int) string {
	return strings.TrimSpace(hostname) + "-" + strconv.Itoa(pid)
}
