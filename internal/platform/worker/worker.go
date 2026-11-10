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

	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type TaskStore interface {
	ClaimWorkerTask(context.Context, string, time.Duration) (*database.WorkerTask, error)
	CompleteWorkerTask(context.Context, string, string, string) error
	RequeueWorkerTask(context.Context, string, time.Duration, string) error
}

type Runner struct {
	Store    TaskStore
	APIURL   string
	Token    string
	WorkerID string
	Lease    time.Duration
	Client   *http.Client
	Logger   *slog.Logger
}

type jobResult struct {
	Status     string `json:"status"`
	Attempts   int    `json:"attempts"`
	DeadLetter bool   `json:"deadLetter"`
	Error      string `json:"error"`
}

const maxTaskAttempts = 20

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
		if _, err := r.RunOnce(ctx); err != nil {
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
		_ = r.Store.CompleteWorkerTask(ctx, task.ID, "failed", "unsupported worker task kind: "+task.Kind)
		return true, nil
	}
	var payload struct {
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal(task.Payload, &payload); err != nil || strings.TrimSpace(payload.JobID) == "" {
		_ = r.Store.CompleteWorkerTask(ctx, task.ID, "failed", "worker task payload is invalid")
		return true, nil
	}
	result, statusCode, err := r.processJob(ctx, payload.JobID)
	if err != nil {
		if task.Attempts >= maxTaskAttempts {
			_ = r.Store.CompleteWorkerTask(ctx, task.ID, "failed", err.Error())
			return true, nil
		}
		delay := retryDelay(task.Attempts)
		_ = r.Store.RequeueWorkerTask(ctx, task.ID, delay, err.Error())
		return true, nil
	}
	switch result.Status {
	case "succeeded":
		_ = r.Store.CompleteWorkerTask(ctx, task.ID, "succeeded", "")
	case "canceled":
		_ = r.Store.CompleteWorkerTask(ctx, task.ID, "canceled", result.Error)
	case "failed":
		_ = r.Store.CompleteWorkerTask(ctx, task.ID, "failed", result.Error)
	case "queued":
		if task.Attempts >= maxTaskAttempts {
			_ = r.Store.CompleteWorkerTask(ctx, task.ID, "failed", result.Error)
			return true, nil
		}
		_ = r.Store.RequeueWorkerTask(ctx, task.ID, retryDelay(task.Attempts), result.Error)
	default:
		if task.Attempts >= maxTaskAttempts {
			_ = r.Store.CompleteWorkerTask(ctx, task.ID, "failed", result.Status)
			return true, nil
		}
		_ = r.Store.RequeueWorkerTask(ctx, task.ID, retryDelay(task.Attempts),
			fmt.Sprintf("unexpected job status %s (http=%d)", result.Status, statusCode))
	}
	return true, nil
}

func (r *Runner) processJob(ctx context.Context, jobID string) (*jobResult, int, error) {
	apiURL := strings.TrimRight(strings.TrimSpace(r.APIURL), "/")
	if apiURL == "" {
		return nil, 0, errors.New("worker API URL is required")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL+"/internal/jobs/"+url.PathEscape(jobID)+"/process", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Worker-Token", r.Token)
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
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
		Data    jobResult `json:"data"`
		Message string    `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, response.StatusCode, fmt.Errorf(" decode worker API response: %w", err)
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
