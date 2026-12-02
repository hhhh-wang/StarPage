package database

import (
	"context"
	"errors"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/jackc/pgx/v5"
)

type pointLedgerProjectionPosition struct {
	Position int64
	Count    int64
	Pending  int64
}

// 旧投影已持有全局提交锁。这里只校验 ID/序号，原账目字段仍由 generation 投影逐行核对。
func beginPointLedgerOrderProjection(ctx context.Context, tx pgx.Tx, ledger []*billing.LedgerEntry) error {
	present, err := pointLedgerOrderSchema(ctx, tx)
	if err != nil || !present {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.point_ledger_order_projection','1',true)`); err != nil {
		return err
	}
	var state pointLedgerProjectionPosition
	if err := tx.QueryRow(ctx, `SELECT position,count,pending_count FROM point_ledger_order_state WHERE singleton`).Scan(&state.Position, &state.Count, &state.Pending); err != nil {
		return err
	}
	positions := map[string]int64{}
	for index, entry := range ledger {
		if entry == nil || entry.ID == "" || positions[entry.ID] != 0 {
			return errors.New("point ledger projection has an invalid or duplicate identity")
		}
		positions[entry.ID] = int64(index) + 1
	}
	var count, highest, pending int64
	err = readPointLedgerProjectionIdentities(ctx, tx, func(id string, order *int64) error {
		position, present := positions[id]
		if !present {
			return errors.New("point ledger projection omits current SQL history")
		}
		count++
		if order == nil {
			pending++
			return nil
		}
		if *order != position {
			return errors.New("immutable point ledger order differs from compatibility history")
		}
		if *order > highest {
			highest = *order
		}
		return nil
	})
	if err != nil {
		return err
	}
	if state.Count != count || state.Position != highest || state.Pending != pending {
		return errors.New("point ledger order metadata differs from current SQL history")
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.point_ledger_order_backfill','1',true)`)
	return err
}

func readPointLedgerProjectionIdentities(ctx context.Context, tx pgx.Tx, inspect func(string, *int64) error) (err error) {
	var prior *string
	if err := tx.QueryRow(ctx, `SELECT current_setting('app.statistics_scope',true)`).Scan(&prior); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.statistics_scope','platform',true)`); err != nil {
		return err
	}
	defer func() {
		value := ""
		if prior != nil {
			value = *prior
		}
		if _, restoreErr := tx.Exec(ctx, `SELECT set_config('app.statistics_scope',$1,true)`, value); restoreErr != nil && err == nil {
			err = restoreErr
		}
	}()
	rows, err := tx.Query(ctx, `SELECT id,ledger_order FROM point_ledger ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var order *int64
		if err := rows.Scan(&id, &order); err != nil {
			return err
		}
		if err := inspect(id, order); err != nil {
			return err
		}
	}
	return rows.Err()
}

func finishPointLedgerOrderProjection(ctx context.Context, tx pgx.Tx, ledger []*billing.LedgerEntry) error {
	present, err := pointLedgerOrderSchema(ctx, tx)
	if err != nil || !present {
		return err
	}
	var state pointLedgerProjectionPosition
	if err := tx.QueryRow(ctx, `SELECT position,count,pending_count FROM point_ledger_order_state WHERE singleton`).Scan(&state.Position, &state.Count, &state.Pending); err != nil {
		return err
	}
	if state.Pending != 0 || state.Position != state.Count || state.Count != int64(len(ledger)) {
		return errors.New("point ledger projection did not complete exact order initialization")
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.point_ledger_order_backfill','',true),set_config('app.point_ledger_order_projection','',true)`)
	return err
}
