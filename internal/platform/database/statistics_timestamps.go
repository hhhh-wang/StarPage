package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/jackc/pgx/v5"
)

type statisticsProjection struct {
	Jobs      map[string]*ai.Job                         `json:"jobsById"`
	Ledger    []*billing.LedgerEntry                     `json:"ledger"`
	Events    []*admin.UserEvent                         `json:"userEvents"`
	Audits    []*admin.AuditLog                          `json:"audits"`
	Orders    map[string]*billing.Order                  `json:"orders"`
	Completed map[string]map[string]map[string]time.Time `json:"courseLessonProgress"`
}

func writeStatisticsTimestamps(ctx context.Context, tx pgx.Tx, ownerID, table string, keys, fields map[string]any, initial bool) error {
	if ownerID != "" {
		if err := setOwnerContext(ctx, tx, ownerID, ""); err != nil {
			return err
		}
	}
	args, clauses := []any{}, []string{}
	for _, key := range sortedIDs(keys) {
		args = append(args, keys[key])
		clauses = append(clauses, pgx.Identifier{key}.Sanitize()+fmt.Sprintf("=$%d", len(args)))
	}
	where := strings.Join(clauses, " AND ")
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM `+pgx.Identifier{table}.Sanitize()+` r WHERE `+where, args...).Scan(&body); err != nil {
		return err
	}
	var row map[string]any
	if err := json.Unmarshal(body, &row); err != nil {
		return err
	}
	if err := compareProjectionFields(table, row, fields); err != nil {
		return err
	}
	if initial {
		if err := validateSourceTimestampFields(table, row, fields); err != nil {
			return err
		}
	}
	metadata := timestampsFromFields(fields)
	var saved []byte
	var err error
	if saved, err = json.Marshal(row["source_timestamps"]); err != nil {
		return err
	}
	oldMetadata, err := readSourceTimestamps(saved)
	if err != nil {
		return err
	}
	for name, value := range oldMetadata.Values {
		if _, exists := metadata.Values[name]; !exists {
			metadata.Values[name] = value
		}
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	if jsonEqual(saved, encoded) {
		return nil
	}
	if table == "point_ledger" || table == "audit_logs" || table == "user_activity_events" {
		if string(saved) != "{}" {
			return errors.New("immutable statistical source time cannot change")
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.statistics_backfill','1',true)`); err != nil {
			return err
		}
	}
	args = append(args, string(encoded))
	command, err := tx.Exec(ctx, `UPDATE `+pgx.Identifier{table}.Sanitize()+` SET source_timestamps=$`+fmt.Sprint(len(args))+`::jsonb WHERE `+where, args...)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("statistics timestamp update missed its source row")
	}
	return nil
}

func syncStatisticsTimestamps(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous statisticsProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	for id, job := range current.Jobs {
		if job == nil || !initial && projectionEqual(job, previous.Jobs[id]) {
			continue
		}
		if err := writeStatisticsTimestamps(ctx, tx, job.OwnerID, "generation_jobs", map[string]any{"id": id}, map[string]any{"created_at": job.CreatedAt, "started_at": job.StartedAt, "completed_at": job.CompletedAt}, initial); err != nil {
			return err
		}
	}
	for id, order := range current.Orders {
		if order == nil || !initial && projectionEqual(order, previous.Orders[id]) {
			continue
		}
		if err := writeStatisticsTimestamps(ctx, tx, order.UserID, "orders", map[string]any{"id": id}, map[string]any{"created_at": order.CreatedAt, "paid_at": order.PaidAt}, initial); err != nil {
			return err
		}
	}
	oldLedger, oldEvents, oldAudits := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, value := range previous.Ledger {
		if value != nil {
			oldLedger[value.ID] = true
		}
	}
	for _, value := range previous.Events {
		if value != nil {
			oldEvents[value.ID] = true
		}
	}
	for _, value := range previous.Audits {
		if value != nil {
			oldAudits[value.ID] = true
		}
	}
	for _, value := range current.Ledger {
		if value != nil && (initial || !oldLedger[value.ID]) {
			if err := writeStatisticsTimestamps(ctx, tx, value.UserID, "point_ledger", map[string]any{"id": value.ID}, map[string]any{"created_at": value.CreatedAt, "expires_at": value.ExpiresAt}, initial); err != nil {
				return err
			}
		}
	}
	for _, value := range current.Events {
		if value != nil && (initial || !oldEvents[value.ID]) {
			if err := writeStatisticsTimestamps(ctx, tx, value.UserID, "user_activity_events", map[string]any{"id": value.ID}, map[string]any{"occurred_at": value.OccurredAt}, initial); err != nil {
				return err
			}
		}
	}
	for _, value := range current.Audits {
		if value != nil && (initial || !oldAudits[value.ID]) {
			if err := writeStatisticsTimestamps(ctx, tx, "", "audit_logs", map[string]any{"id": value.ID}, map[string]any{"created_at": value.CreatedAt}, initial); err != nil {
				return err
			}
		}
	}
	for userID, courses := range current.Completed {
		for courseID, lessons := range courses {
			for lessonID, at := range lessons {
				if old, exists := previous.Completed[userID][courseID][lessonID]; !initial && exists && old.Equal(at) {
					continue
				}
				if err := writeStatisticsTimestamps(ctx, tx, userID, "course_lesson_progress", map[string]any{"user_id": userID, "course_id": courseID, "lesson_id": lessonID}, map[string]any{"completed_at": at}, initial); err != nil {
					return err
				}
			}
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.statistics_backfill','0',true)`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET statistics_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
