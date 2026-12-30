package database

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

type smsConsumptionKey struct{}
type smsConsumption struct {
	key         identity.SMSKey
	challengeID string
	request     string
}

// 只有进入兼容写事务的请求才延迟消费。直接调用仓储时仍在校验事务内完成消费。
func WithSMSConsumption(ctx context.Context) context.Context {
	return context.WithValue(ctx, smsConsumptionKey{}, &smsConsumption{})
}

// 失败请求仍可持久化登录失败次数等变更，但不能连带提交已预校验的验证码。
func DiscardSMSConsumption(ctx context.Context) {
	if pending, _ := ctx.Value(smsConsumptionKey{}).(*smsConsumption); pending != nil {
		*pending = smsConsumption{}
	}
}

// 只读预检允许其他实例继续发码。写入时范围锁也覆盖尚无记录的首次发送。
func readSMSState(ctx context.Context, tx pgx.Tx, key identity.SMSKey, lock bool) (identity.SMSState, time.Time, error) {
	var state identity.SMSState
	var now time.Time
	scopeSQL := `SELECT set_config('app.sms_scope', $1, true)`
	if lock {
		scopeSQL += `, pg_advisory_xact_lock(hashtextextended(current_schema() || '.sms.' || $1, 0))`
	}
	if _, err := tx.Exec(ctx, scopeSQL, key.Scope); err != nil {
		return state, now, err
	}
	err := tx.QueryRow(ctx, `SELECT clock_timestamp(), COALESCE(
		(SELECT state FROM identity_sms_challenges WHERE scope_key=$1 AND purpose=$2 AND schema_version=1), '{}'::jsonb)`,
		key.Scope, key.Purpose).Scan(&now, &state)
	return state, now.UTC(), err
}

func saveSMSState(ctx context.Context, tx pgx.Tx, key identity.SMSKey, state identity.SMSState) error {
	_, err := tx.Exec(ctx, `INSERT INTO identity_sms_challenges(scope_key,purpose,state,prune_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (scope_key) DO UPDATE SET state=EXCLUDED.state, prune_at=EXCLUDED.prune_at`,
		key.Scope, key.Purpose, state, state.PruneAt())
	return err
}

func pruneSMS(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.sms_cleanup','1',true)`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM identity_sms_challenges
		WHERE prune_at <= statement_timestamp() AND scope_key IN (
			SELECT scope_key FROM identity_sms_challenges WHERE prune_at <= statement_timestamp()
			ORDER BY prune_at,scope_key LIMIT 32
		)`)
	return err
}

func (s *StateStore) UpdateSMS(ctx context.Context, key identity.SMSKey, change identity.SMSChange) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	state, now, err := readSMSState(ctx, tx, key, true)
	if err != nil {
		return err
	}
	action, result := change(&state, now)
	switch action {
	case identity.SMSUnchanged:
		return result
	case identity.SMSReserved:
		if err := pruneSMS(ctx, tx); err != nil {
			return err
		}
	case identity.SMSConsumed:
		if pending, ok := ctx.Value(smsConsumptionKey{}).(*smsConsumption); ok {
			if pending.challengeID != "" {
				return apperr.Conflict("该请求已校验过验证码")
			}
			*pending = smsConsumption{key: key, challengeID: state.Active.ID, request: state.Active.ConsumedBy}
			return nil
		}
	}
	if err := saveSMSState(ctx, tx, key, state); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.CommitUnconfirmed()
	}
	return result
}

// 取得业务锁后先排除等待期间已失效的验证码，避免为必定回滚的请求写整套投影。
// 最终提交前再加短信范围锁，用新的数据库时间和状态与会话、密码或授权一起消费。
func revalidateSMSConsumption(ctx context.Context, tx pgx.Tx, commit bool) error {
	pending, _ := ctx.Value(smsConsumptionKey{}).(*smsConsumption)
	if pending == nil || pending.challengeID == "" {
		return nil
	}
	state, now, err := readSMSState(ctx, tx, pending.key, commit)
	if err != nil {
		return apperr.WithCause(identity.SMSUnavailable(), err)
	}
	if !commit {
		if !state.CanConsume(pending.challengeID, pending.request, now) {
			return ErrStateConflict
		}
		return nil
	}
	if !state.Consume(pending.challengeID, pending.request, now) {
		return ErrStateConflict
	}
	if err := saveSMSState(ctx, tx, pending.key, state); err != nil {
		return apperr.WithCause(identity.SMSUnavailable(), err)
	}
	return nil
}
