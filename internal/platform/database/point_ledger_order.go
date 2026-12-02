package database

import (
	"context"
	"encoding/json"
	"errors"
	"math"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

type pointLedgerPosition struct {
	Position int64
	Count    int64
}

func pointLedgerOrderSchema(ctx context.Context, tx pgx.Tx) (bool, error) {
	var present bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=current_schema() AND table_name='point_ledger_order_state')`).Scan(&present)
	return present, err
}

// 原序号只读取两个整数；机构身份先在调用方事务完成验证，不借用平台账本明细读取。
func readPointLedgerPosition(ctx context.Context, tx pgx.Tx) (pointLedgerPosition, error) {
	present, err := pointLedgerOrderSchema(ctx, tx)
	if err != nil {
		return pointLedgerPosition{}, err
	}
	if !present {
		return pointLedgerPosition{}, errors.New("point ledger order metadata schema is unavailable")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.point_ledger_order_read','1',true)`); err != nil {
		return pointLedgerPosition{}, err
	}
	var position pointLedgerPosition
	if err := tx.QueryRow(ctx, `SELECT position,count FROM point_ledger_order_state WHERE singleton`).Scan(&position.Position, &position.Count); err != nil {
		return pointLedgerPosition{}, err
	}
	var version int
	var count int64
	if err := tx.QueryRow(ctx, `SELECT generation_projection_version,CASE WHEN payload->'ledger' IS NULL OR payload->'ledger'='null'::jsonb THEN 0 WHEN jsonb_typeof(payload->'ledger')='array' THEN jsonb_array_length(payload->'ledger') ELSE -1 END FROM application_state WHERE id=$1`, applicationStateID).Scan(&version, &count); err != nil {
		return pointLedgerPosition{}, err
	}
	if version != 1 || position.Position < 0 || position.Position != position.Count || count != position.Count {
		return pointLedgerPosition{}, errors.New("point ledger order metadata differs from initialized compatibility history")
	}
	return position, nil
}

func appendPointLedgerRows(ctx context.Context, tx pgx.Tx, organizationID string, entries []billing.LedgerEntry) (compatibilityPatch, error) {
	if organizationID == "" || len(entries) == 0 || len(entries) > 3 {
		return compatibilityPatch{}, errors.New("institution ledger append is invalid")
	}
	position, err := readPointLedgerPosition(ctx, tx)
	if err != nil {
		return compatibilityPatch{}, err
	}
	if position.Position > math.MaxInt64-int64(len(entries)) {
		return compatibilityPatch{}, apperr.Conflict("积分账本序号已达到上限")
	}
	seen := map[string]bool{}
	for index, entry := range entries {
		if entry.ID == "" || seen[entry.ID] || entry.UserID == "" || entry.CreatedAt.IsZero() || entry.BalanceAfter < 0 || entry.HeldAfter < 0 {
			return compatibilityPatch{}, errors.New("institution ledger entry is invalid")
		}
		seen[entry.ID] = true
		var active bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id WHERE u.id=$1 AND u.organization_id=$2 AND u.status='active' AND u.deleted_at IS NULL AND m.status='active' AND u.role=m.role AND m.role IN ('teacher','student'))`, entry.UserID, organizationID).Scan(&active); err != nil {
			return compatibilityPatch{}, err
		}
		if !active {
			return compatibilityPatch{}, apperr.Forbidden("积分账户不属于当前有效机构成员")
		}
		if err := setOwnerContext(ctx, tx, entry.UserID, organizationID); err != nil {
			return compatibilityPatch{}, err
		}
		times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": entry.CreatedAt, "expires_at": entry.ExpiresAt}))
		if err != nil {
			return compatibilityPatch{}, err
		}
		command, err := tx.Exec(ctx, `INSERT INTO point_ledger(id,user_id,type,amount,balance_after,held_after,scene,ref_id,note,expires_at,created_at,ledger_order,source_timestamps)
		 VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10,$11,$12,$13::jsonb)`, entry.ID, entry.UserID, entry.Type, entry.Amount, entry.BalanceAfter, entry.HeldAfter, entry.Scene, entry.RefID, entry.Note, entry.ExpiresAt, entry.CreatedAt, position.Position+int64(index)+1, string(times))
		if err != nil {
			return compatibilityPatch{}, err
		}
		if command.RowsAffected() != 1 {
			return compatibilityPatch{}, errors.New("institution ledger append did not create its exact row")
		}
	}
	return compatibilityPatch{Path: []string{"ledger"}, Value: entries, Append: true}, nil
}
