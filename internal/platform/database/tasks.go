package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

type WorkerTask struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Payload     []byte     `json:"payload"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	AvailableAt time.Time  `json:"availableAt"`
	LeaseUntil  *time.Time `json:"leaseUntil,omitempty"`
	WorkerID    string     `json:"workerId"`
	LastError   string     `json:"lastError,omitempty"`
}

var ErrWorkerLeaseLost = errors.New("worker task lease is no longer owned")

func (s *StateStore) MissingWorkerTasks(ctx context.Context, payload []byte) (bool, error) {
	var state struct {
		Jobs map[string]*ai.Job `json:"jobsById"`
	}
	if err := json.Unmarshal(payload, &state); err != nil {
		return false, err
	}
	ids := make([]string, 0)
	for id, job := range state.Jobs {
		if job != nil && (job.Status == ai.JobQueued || job.Status == ai.JobRunning) {
			ids = append(ids, id)
		}
	}
	var missing bool
	err := s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM unnest($1::text[]) AS queued(id) WHERE NOT EXISTS(SELECT 1 FROM async_worker_tasks t WHERE t.id=queued.id AND t.status IN ('queued','running')))", ids).Scan(&missing)
	return missing, err
}

func syncWorkerQueue(ctx context.Context, tx pgx.Tx, payload []byte) error {
	var state struct {
		Jobs map[string]*ai.Job `json:"jobsById"`
	}
	if err := json.Unmarshal(payload, &state); err != nil {
		return errors.New("worker business snapshot is invalid")
	}
	for _, id := range sortedIDs(state.Jobs) {
		job := state.Jobs[id]
		if job == nil || job.ID != id {
			return errors.New("worker business job id is invalid")
		}
		if job.Status == ai.JobQueued || job.Status == ai.JobRunning {
			body, _ := json.Marshal(struct {
				JobID     string `json:"jobId"`
				RequestID string `json:"requestId,omitempty"`
			}{id, job.RequestID})
			if _, err := tx.Exec(ctx, `INSERT INTO async_worker_tasks(id,kind,payload,status,available_at)
				VALUES($1,'ai_job',$2::jsonb,'queued',now()) ON CONFLICT(id) DO UPDATE SET
				kind=EXCLUDED.kind,payload=EXCLUDED.payload,status='queued',available_at=clock_timestamp(),worker_id='',lease_until=NULL,updated_at=now()
				WHERE async_worker_tasks.status IN ('succeeded','failed','canceled')`, id, string(body)); err != nil {
				return fmt.Errorf("commit worker queue task: %w", err)
			}
		} else if job.Status == ai.JobCanceled {
			if _, err := tx.Exec(ctx, "UPDATE async_worker_tasks SET status='canceled',updated_at=now() WHERE id=$1 AND status='queued'", id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *StateStore) EnqueueWorkerTask(ctx context.Context, id, kind string, payload []byte, availableAt time.Time) error {
	if s == nil || s.pool == nil {
		return errors.New("worker task store is not configured")
	}
	if id == "" || kind == "" {
		return errors.New("worker task id and kind are required")
	}
	if availableAt.IsZero() {
		availableAt = time.Now().UTC()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO async_worker_tasks (id, kind, payload, status, available_at)
		VALUES ($1, $2, $3::jsonb, 'queued', $4)
		ON CONFLICT (id) DO NOTHING`,
		id, kind, string(payload), availableAt)
	if err != nil {
		return fmt.Errorf("enqueue worker task: %w", err)
	}
	return nil
}

func (s *StateStore) ClaimWorkerTask(ctx context.Context, workerID string, lease time.Duration) (*WorkerTask, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("worker task store is not configured")
	}
	if lease <= 0 {
		lease = 5 * time.Minute
	}
	if workerID == "" {
		return nil, errors.New("worker identity is required")
	}
	row := s.pool.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id
			FROM async_worker_tasks
			WHERE (status = 'queued' AND available_at <= clock_timestamp())
			   OR (status = 'running' AND lease_until IS NOT NULL AND lease_until < clock_timestamp())
			ORDER BY available_at, created_at
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE async_worker_tasks task
		SET status = 'running',
			attempts = task.attempts + 1,
			lease_until = clock_timestamp() + ($2::double precision * interval '1 second'),
			worker_id = $1,
			updated_at = now()
		FROM candidate
		WHERE task.id = candidate.id
		RETURNING task.id, task.kind, task.payload, task.status, task.attempts,
			task.available_at, task.lease_until, task.worker_id, task.last_error`,
		workerID+"/"+idgen.New("lease"), lease.Seconds())
	var task WorkerTask
	if err := row.Scan(&task.ID, &task.Kind, &task.Payload, &task.Status, &task.Attempts,
		&task.AvailableAt, &task.LeaseUntil, &task.WorkerID, &task.LastError); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("claim worker task: %w", err)
	}
	return &task, nil
}

func (s *StateStore) CompleteWorkerTask(ctx context.Context, id, leaseToken, status, lastError string) error {
	if s == nil || s.pool == nil {
		return errors.New("worker task store is not configured")
	}
	if status != "succeeded" && status != "failed" && status != "canceled" {
		return errors.New("worker task completion status is invalid")
	}
	command, err := s.pool.Exec(ctx, `
		UPDATE async_worker_tasks
		SET status = $2, lease_until = NULL, last_error = $3, updated_at = now()
		WHERE id = $1 AND worker_id=$4 AND status='running' AND lease_until>clock_timestamp()`,
		id, status, lastError, leaseToken)
	if err != nil {
		return fmt.Errorf("complete worker task: %w", err)
	}
	if command.RowsAffected() != 1 {
		return ErrWorkerLeaseLost
	}
	return nil
}

func (s *StateStore) RequeueWorkerTask(ctx context.Context, id, leaseToken string, delay time.Duration, lastError string) error {
	if s == nil || s.pool == nil {
		return errors.New("worker task store is not configured")
	}
	if delay < 0 {
		delay = 0
	}
	command, err := s.pool.Exec(ctx, `
		UPDATE async_worker_tasks
		SET status = 'queued', available_at = clock_timestamp() + ($2::double precision * interval '1 second'), lease_until = NULL,
			worker_id = '', last_error = $3, updated_at = now()
		WHERE id = $1 AND worker_id=$4 AND status='running' AND lease_until>clock_timestamp()`,
		id, delay.Seconds(), lastError, leaseToken)
	if err != nil {
		return fmt.Errorf("requeue worker task: %w", err)
	}
	if command.RowsAffected() != 1 {
		return ErrWorkerLeaseLost
	}
	return nil
}
