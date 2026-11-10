package database

import (
	"context"
	"errors"
	"fmt"
	"time"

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
		ON CONFLICT (id) DO UPDATE SET
			kind = EXCLUDED.kind,
			payload = EXCLUDED.payload,
			status = 'queued',
			available_at = EXCLUDED.available_at,
			lease_until = NULL,
			worker_id = '',
			last_error = '',
			updated_at = now()`,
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
	leaseUntil := time.Now().UTC().Add(lease)
	row := s.pool.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id
			FROM async_worker_tasks
			WHERE (status = 'queued' AND available_at <= now())
			   OR (status = 'running' AND lease_until IS NOT NULL AND lease_until < now())
			ORDER BY available_at, created_at
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE async_worker_tasks task
		SET status = 'running',
			attempts = task.attempts + 1,
			lease_until = $2,
			worker_id = $1,
			updated_at = now()
		FROM candidate
		WHERE task.id = candidate.id
		RETURNING task.id, task.kind, task.payload, task.status, task.attempts,
			task.available_at, task.lease_until, task.worker_id, task.last_error`,
		workerID, leaseUntil)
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

func (s *StateStore) CompleteWorkerTask(ctx context.Context, id, status, lastError string) error {
	if status != "succeeded" && status != "failed" && status != "canceled" {
		return errors.New("worker task completion status is invalid")
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE async_worker_tasks
		SET status = $2, lease_until = NULL, last_error = $3, updated_at = now()
		WHERE id = $1`,
		id, status, lastError)
	if err != nil {
		return fmt.Errorf("complete worker task: %w", err)
	}
	return nil
}

func (s *StateStore) RequeueWorkerTask(ctx context.Context, id string, delay time.Duration, lastError string) error {
	if delay < 0 {
		delay = 0
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE async_worker_tasks
		SET status = 'queued', available_at = $2, lease_until = NULL,
			worker_id = '', last_error = $3, updated_at = now()
		WHERE id = $1`,
		id, time.Now().UTC().Add(delay), lastError)
	if err != nil {
		return fmt.Errorf("requeue worker task: %w", err)
	}
	return nil
}
