package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ cms.OutboxRepository = (*StateStore)(nil)
var ErrOutboxLeaseLost = errors.New("notification delivery lease lost")

func deliveryLeaseHash(key string) string {
	value := sha256.Sum256([]byte(key))
	return hex.EncodeToString(value[:])
}

func (s *StateStore) ClaimNotification(ctx context.Context, leaseDuration time.Duration) (*cms.DeliveryLease, error) {
	if leaseDuration <= 0 || leaseDuration > 5*time.Minute {
		leaseDuration = 30 * time.Second
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT set_config('app.outbox_worker','1',true)`); err != nil {
		return nil, err
	}
	var id, broadcastID string
	var body []byte
	var attempts int
	err = tx.QueryRow(ctx, `SELECT id,aggregate_id,payload,attempts FROM outbox_events WHERE topic='notification.delivery' AND
		((status='pending' AND available_at<=now()) OR (status='processing' AND lease_expires_at<=now()))
		ORDER BY available_at,created_at,id FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &broadcastID, &body, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var notification cms.OutboundNotification
	if err := json.Unmarshal(body, &notification); err != nil || notification.Validate() != nil || notification.ID != id || notification.BroadcastID != broadcastID || attempts < 0 {
		if _, err := tx.Exec(ctx, `UPDATE outbox_events SET status='failed',delivery_outcome='failed',last_error='通知投递记录格式无效',
			lease_key_hash='',lease_expires_at=NULL WHERE id=$1`, id); err != nil {
			return nil, err
		}
		return nil, tx.Commit(ctx)
	}
	if attempts >= cms.MaximumNotificationAttempts {
		if _, err := tx.Exec(ctx, `UPDATE outbox_events SET status='failed',delivery_outcome='failed',last_error='重试次数已耗尽，最后一次投递结果未确认',lease_key_hash='',lease_expires_at=NULL WHERE id=$1`, id); err != nil {
			return nil, err
		}
		return nil, tx.Commit(ctx)
	}
	key := idgen.New("lease")
	if _, err := tx.Exec(ctx, `UPDATE outbox_events SET status='processing',attempts=attempts+1,lease_key_hash=$2,lease_expires_at=clock_timestamp()+$3::interval WHERE id=$1`,
		id, deliveryLeaseHash(key), leaseDuration.String()); err != nil {
		return nil, err
	}
	result := &cms.DeliveryLease{Notification: notification, LeaseKey: key, Attempts: attempts + 1}
	if err := setOwnerContext(ctx, tx, notification.UserID, ""); err != nil {
		return nil, err
	}
	var status string
	err = tx.QueryRow(ctx, `SELECT phone,COALESCE(email,''),status FROM users WHERE id=$1 AND deleted_at IS NULL`, notification.UserID).Scan(&result.Phone, &result.Email, &status)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	result.RecipientActive = err == nil && status == identity.StatusActive
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) finishNotification(ctx context.Context, id, key, action, message string, delay time.Duration) error {
	if key == "" {
		return ErrOutboxLeaseLost
	}
	if delay < 0 || delay > 5*time.Minute {
		delay = time.Minute
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT set_config('app.outbox_worker','1',true)`); err != nil {
		return err
	}
	var status, leaseHash, settledHash, outcome string
	var expires *time.Time
	var attempts int
	var now time.Time
	err = tx.QueryRow(ctx, `SELECT status,lease_key_hash,settled_lease_key_hash,delivery_outcome,lease_expires_at,attempts,clock_timestamp()
		FROM outbox_events WHERE id=$1 AND topic='notification.delivery' FOR UPDATE`, id).Scan(&status, &leaseHash, &settledHash, &outcome, &expires, &attempts, &now)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrOutboxLeaseLost
	}
	if err != nil {
		return err
	}
	hash := deliveryLeaseHash(key)
	if status != "processing" && settledHash == hash {
		if action == "retry" && (status == "pending" || status == "failed") || action == "complete" && outcome == "delivered" || action == "skip" && outcome == "skipped" {
			return nil
		}
	}
	if status != "processing" || hash != leaseHash || expires == nil || !expires.After(now) {
		return ErrOutboxLeaseLost
	}
	nextStatus, nextOutcome := "published", "delivered"
	if action == "skip" {
		nextOutcome = "skipped"
	} else if action == "retry" {
		nextStatus, nextOutcome = "pending", ""
		if attempts >= cms.MaximumNotificationAttempts {
			nextStatus, nextOutcome = "failed", "failed"
		}
	}
	result, err := tx.Exec(ctx, `UPDATE outbox_events SET status=$3,delivery_outcome=$4,last_error=$5,
		available_at=CASE WHEN $3='pending' THEN clock_timestamp()+$6::interval ELSE available_at END,
		published_at=CASE WHEN $3='published' THEN clock_timestamp() ELSE published_at END,
		settled_lease_key_hash=$2,lease_key_hash='',lease_expires_at=NULL WHERE id=$1 AND lease_expires_at>clock_timestamp()`, id, hash, nextStatus, nextOutcome, message, delay.String())
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrOutboxLeaseLost
	}
	return tx.Commit(ctx)
}

func (s *StateStore) CompleteNotification(ctx context.Context, id, key string) error {
	return s.finishNotification(ctx, id, key, "complete", "", 0)
}

func (s *StateStore) SkipNotification(ctx context.Context, id, key, message string) error {
	return s.finishNotification(ctx, id, key, "skip", message, 0)
}

func (s *StateStore) RetryNotification(ctx context.Context, id, key, message string, delay time.Duration) error {
	return s.finishNotification(ctx, id, key, "retry", message, delay)
}
