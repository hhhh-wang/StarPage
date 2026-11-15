package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/jackc/pgx/v5"
)

type workerLeaseKey struct{}
type workerLeaseContext struct{ jobID, token string }

func WithWorkerLease(ctx context.Context, jobID, token string) context.Context {
	return context.WithValue(ctx, workerLeaseKey{}, workerLeaseContext{jobID, token})
}

func WorkerExecutionKey(ctx context.Context) (string, bool) {
	lease, ok := ctx.Value(workerLeaseKey{}).(workerLeaseContext)
	if !ok {
		return "", false
	}
	sum := sha256.Sum256([]byte(lease.jobID + "\x00" + lease.token))
	return hex.EncodeToString(sum[:]), true
}

func (s *StateStore) ValidateMutationContext(ctx context.Context) error {
	lease, ok := ctx.Value(workerLeaseKey{}).(workerLeaseContext)
	if !ok {
		return nil
	}
	var valid bool
	if err := s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM async_worker_tasks WHERE id=$1 AND worker_id=$2 AND status='running' AND lease_until>clock_timestamp())", lease.jobID, lease.token).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrWorkerLeaseLost
	}
	return nil
}

func lockWorkerMutationLease(ctx context.Context, tx pgx.Tx) error {
	lease, ok := ctx.Value(workerLeaseKey{}).(workerLeaseContext)
	if !ok {
		return nil
	}
	var token string
	if err := tx.QueryRow(ctx, "SELECT worker_id FROM async_worker_tasks WHERE id=$1 AND worker_id=$2 AND status='running' AND lease_until>clock_timestamp() FOR UPDATE", lease.jobID, lease.token).Scan(&token); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrWorkerLeaseLost
		}
		return err
	}
	return nil
}
