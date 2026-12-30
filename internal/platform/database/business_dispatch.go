package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ admin.DispatchQueue = (*StateStore)(nil)

func enqueueDispatch(ctx context.Context, tx pgx.Tx, topic, kind, target string) error {
	_, err := tx.Exec(ctx, `INSERT INTO outbox_events(id,topic,aggregate_type,aggregate_id,payload,status)
        VALUES ($1,$2,$3,$4,'{}','pending') ON CONFLICT (id) DO NOTHING`, topic+":"+target, topic, kind, target)
	return err
}

func (s *StateStore) ClaimDispatch(ctx context.Context) (*admin.DispatchLease, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err = tx.Exec(ctx, `SELECT set_config('app.outbox_worker','1',true)`); err != nil {
		return nil, err
	}
	lease := admin.DispatchLease{Key: idgen.New("lease")}
	// 过期接管时保留已确认的外部结果，恢复本地提交无需再次调用供应商。
	err = tx.QueryRow(ctx, `WITH candidate AS (
        SELECT id FROM outbox_events WHERE topic IN ('invoice.delivery','admin.export')
          AND ((status='pending' AND available_at<=now()) OR (status='processing' AND lease_expires_at<=now()))
        ORDER BY available_at,created_at,id FOR UPDATE SKIP LOCKED LIMIT 1
    )
    UPDATE outbox_events AS e SET status='processing',lease_key_hash=$1,
        lease_expires_at=clock_timestamp()+interval '2 minutes',
        attempts=CASE WHEN result_recorded_at IS NULL THEN LEAST(attempts+1,$2) ELSE attempts END
    FROM candidate WHERE e.id=candidate.id
    RETURNING e.id,topic,aggregate_id,attempts,payload @> '{"legacy":true}'::jsonb,result_recorded_at IS NOT NULL,result_url`,
		deliveryLeaseHash(lease.Key), admin.MaxDispatchAttempts+1).Scan(&lease.ID, &lease.Topic, &lease.TargetID, &lease.Attempts, &lease.Legacy, &lease.Recorded, &lease.URL)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &lease, nil
}

func (s *StateStore) RecordDispatch(ctx context.Context, lease admin.DispatchLease, url string) error {
	return s.updateDispatch(ctx, lease, `result_recorded_at=COALESCE(result_recorded_at,clock_timestamp()),result_url=$3`, url)
}

func (s *StateStore) RetryDispatch(ctx context.Context, lease admin.DispatchLease, delay time.Duration) error {
	return s.updateDispatch(ctx, lease, `status='pending',available_at=clock_timestamp()+$3::interval,
        lease_key_hash='',lease_expires_at=NULL,last_error='等待恢复业务投递'`, delay.String())
}

func (s *StateStore) updateDispatch(ctx context.Context, lease admin.DispatchLease, assignment string, arg any) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err = tx.Exec(ctx, `SELECT set_config('app.outbox_worker','1',true)`); err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `UPDATE outbox_events SET `+assignment+`
        WHERE id=$1 AND lease_key_hash=$2 AND topic IN ('invoice.delivery','admin.export')
          AND status='processing' AND lease_expires_at>clock_timestamp()`, lease.ID, deliveryLeaseHash(lease.Key), arg)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrOutboxLeaseLost
	}
	return tx.Commit(ctx)
}

type dispatchContextKey struct{}
type dispatchStep struct {
	lease   admin.DispatchLease
	outcome string
}

// WithDispatchStep 把本次租约绑定到业务落库，终态和队列确认必须一起提交。
func WithDispatchStep(ctx context.Context, lease admin.DispatchLease, outcome string) context.Context {
	return context.WithValue(ctx, dispatchContextKey{}, dispatchStep{lease: lease, outcome: outcome})
}

func commitDispatchStep(ctx context.Context, tx pgx.Tx) error {
	step, ok := ctx.Value(dispatchContextKey{}).(dispatchStep)
	if !ok {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.outbox_worker','1',true)`); err != nil {
		return err
	}
	lease := step.lease
	hash := deliveryLeaseHash(lease.Key)
	var recorded bool
	err := tx.QueryRow(ctx, `SELECT result_recorded_at IS NOT NULL FROM outbox_events
        WHERE id=$1 AND topic=$2 AND aggregate_id=$3 AND lease_key_hash=$4
          AND status='processing' AND lease_expires_at>clock_timestamp() FOR UPDATE`,
		lease.ID, lease.Topic, lease.TargetID, hash).Scan(&recorded)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrOutboxLeaseLost
	}
	if err != nil || step.outcome == "" {
		return err
	}
	if step.outcome == "delivered" && !recorded {
		return errors.New("missing dispatch acknowledgement")
	}
	status := "published"
	if step.outcome == "failed" {
		status = "failed"
	}
	_, err = tx.Exec(ctx, `UPDATE outbox_events SET status=$2,delivery_outcome=$3,
        settled_lease_key_hash=lease_key_hash,lease_key_hash='',lease_expires_at=NULL,
        published_at=CASE WHEN $2='published' THEN clock_timestamp() END,last_error=''
        WHERE id=$1`, lease.ID, status, step.outcome)
	return err
}
