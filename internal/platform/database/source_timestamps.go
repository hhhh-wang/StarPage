package database

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type sourceTimestamps struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Values        map[string]*time.Time `json:"values"`
}

func hasSourceTimestamps(table string) bool {
	switch table {
	case "users", "admin_users", "organizations", "articles", "activities", "activity_signups", "activity_submissions", "feedback", "topics",
		"courses", "submissions", "org_templates", "org_exhibitions", "feature_flags", "notification_templates", "notification_broadcasts",
		"publications", "comments", "reports", "publication_reviews", "publication_reading_progress",
		"works", "series", "library_characters", "library_character_versions", "video_projects", "card_themes", "card_theme_versions", "card_sets", "cards", "notary_records", "print_addresses", "print_orders",
		"generation_jobs", "point_ledger", "user_activity_events", "audit_logs", "orders", "course_lesson_progress", "ai_providers", "tool_presets", "admin_tags", "asset_moderation_items", "account_deletion_requests", "guardian_consents", "daily_point_grants", "classes", "org_members", "org_operation_requests":
		return true
	}
	return false
}

func dateColumn(column string) bool {
	return strings.HasSuffix(column, "_at") || strings.HasSuffix(column, "_until")
}

func timestampsFromFields(fields map[string]any) sourceTimestamps {
	result := sourceTimestamps{SchemaVersion: 1, Values: map[string]*time.Time{}}
	for column, value := range fields {
		if !dateColumn(column) {
			continue
		}
		switch value := value.(type) {
		case time.Time:
			value = value.UTC()
			result.Values[column] = &value
		case *time.Time:
			if value == nil {
				result.Values[column] = nil
			} else {
				copy := value.UTC()
				result.Values[column] = &copy
			}
		}
	}
	return result
}

func addSourceTimestamps(table string, fields map[string]any) {
	if hasSourceTimestamps(table) {
		values := timestampsFromFields(fields)
		if len(values.Values) > 0 {
			fields["source_timestamps"] = values
		}
	}
}

func readSourceTimestamps(body []byte) (sourceTimestamps, error) {
	if len(body) == 0 || bytes.Equal(bytes.TrimSpace(body), []byte("{}")) {
		return sourceTimestamps{}, nil
	}
	var result sourceTimestamps
	if err := json.Unmarshal(body, &result); err != nil || result.SchemaVersion != 1 || result.Values == nil {
		return result, errors.New("source timestamp metadata is invalid")
	}
	return result, nil
}

func restoreScannedTimestamps(body []byte, fields map[string]*time.Time) error {
	metadata, err := readSourceTimestamps(body)
	if err != nil {
		return err
	}
	for column, original := range metadata.Values {
		if !dateColumn(column) {
			return errors.New("source timestamp column is invalid")
		}
		if current := fields[column]; current != nil && original != nil && current.Equal(original.Truncate(time.Microsecond)) {
			*current = original.UTC()
		}
	}
	return nil
}

func camelColumn(column string) string {
	parts := strings.Split(column, "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

// 仅当原值与当前 SQL 时间相符时恢复纳秒；独立 SQL 更新不能被旧精度信息遮盖。
func restoreSourceTimestamps(row map[string]json.RawMessage) error {
	metadata, err := readSourceTimestamps(row["source_timestamps"])
	if err != nil {
		return err
	}
	for column, original := range metadata.Values {
		if !dateColumn(column) {
			return errors.New("source timestamp column is invalid")
		}
		key := column
		current, exists := row[key]
		if !exists {
			key = camelColumn(column)
			current, exists = row[key]
		}
		if !exists {
			continue
		}
		var stored *time.Time
		if err := json.Unmarshal(current, &stored); err != nil {
			return errors.New("stored timestamp is invalid")
		}
		if original == nil && stored == nil || original != nil && stored != nil && stored.Equal(original.Truncate(time.Microsecond)) {
			value, err := json.Marshal(original)
			if err != nil {
				return err
			}
			row[key] = value
		}
	}
	return nil
}

func decodeIdentityJSON(body []byte, target any) error {
	var row map[string]json.RawMessage
	if err := json.Unmarshal(body, &row); err != nil {
		return err
	}
	if err := restoreSourceTimestamps(row); err != nil {
		return err
	}
	value, err := json.Marshal(row)
	if err != nil {
		return err
	}
	return json.Unmarshal(value, target)
}

func validateSourceTimestampFields(table string, row map[string]any, fields map[string]any) error {
	if !hasSourceTimestamps(table) {
		return nil
	}
	value, exists := row["source_timestamps"]
	if !exists {
		return nil
	}
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	metadata, err := readSourceTimestamps(body)
	if err != nil {
		return err
	}
	for column, expected := range timestampsFromFields(fields).Values {
		if original, exists := metadata.Values[column]; exists {
			if original == nil && expected != nil || original != nil && (expected == nil || !original.Equal(*expected)) {
				return errors.New("original timestamp conflicts with compatibility snapshot")
			}
		}
	}
	return nil
}

func syncSourceTimestampProjection(ctx context.Context, tx pgx.Tx, payload []byte) error {
	var state map[string]json.RawMessage
	if err := json.Unmarshal(payload, &state); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	common := map[string]string{"createdAt": "created_at", "updatedAt": "updated_at"}
	collections := []struct {
		root, table, id string
		array           bool
		extra           map[string]string
	}{
		{"users", "users", "id", false, map[string]string{"agreementAcceptedAt": "agreement_accepted_at", "lastDailyCheckinAt": "last_daily_checkin_at", "lastLoginAt": "last_login_at", "rateLimitedUntil": "rate_limited_until"}},
		{"admins", "admin_users", "id", false, map[string]string{"lastLoginAt": "last_login_at"}},
		{"organizations", "organizations", "id", false, map[string]string{"planExpiresAt": "plan_expires_at"}},
		{"articles", "articles", "id", false, map[string]string{"scheduledAt": "scheduled_at", "submittedAt": "submitted_at", "reviewedAt": "reviewed_at", "publishedAt": "published_at"}},
		{"activities", "activities", "id", false, map[string]string{"startAt": "start_at", "endAt": "end_at"}},
		{"signups", "activity_signups", "id", false, nil},
		{"activitySubmissions", "activity_submissions", "id", false, nil},
		{"feedbacks", "feedback", "id", false, nil},
		{"topics", "topics", "id", false, nil},
		{"courses", "courses", "id", false, nil},
		{"assignmentSubmissions", "submissions", "id", false, map[string]string{"submittedAt": "submitted_at", "reviewedAt": "graded_at"}},
		{"orgTemplates", "org_templates", "id", false, nil},
		{"orgExhibitions", "org_exhibitions", "id", false, map[string]string{"startAt": "start_at", "endAt": "end_at"}},
		{"featureFlags", "feature_flags", "key", false, nil},
		{"notificationTemplates", "notification_templates", "id", false, nil},
		{"broadcasts", "notification_broadcasts", "id", true, map[string]string{"scheduledAt": "scheduled_at", "sentAt": "sent_at"}},
	}
	for _, collection := range collections {
		body := state[collection.root]
		if len(body) == 0 || bytes.Equal(body, []byte("null")) {
			continue
		}
		var entries []json.RawMessage
		if collection.array {
			if err := json.Unmarshal(body, &entries); err != nil {
				return err
			}
		} else {
			var values map[string]json.RawMessage
			if err := json.Unmarshal(body, &values); err != nil {
				return err
			}
			for _, key := range sortedIDs(values) {
				entries = append(entries, values[key])
			}
		}
		for _, body := range entries {
			var entry map[string]json.RawMessage
			if err := json.Unmarshal(body, &entry); err != nil {
				return err
			}
			var id string
			if err := json.Unmarshal(entry[collection.id], &id); err != nil || id == "" {
				return errors.New("timestamp projection identity is invalid")
			}
			fields := map[string]any{}
			for _, definitions := range []map[string]string{common, collection.extra} {
				for field, column := range definitions {
					if value, exists := entry[field]; exists {
						var at *time.Time
						if err := json.Unmarshal(value, &at); err != nil {
							return errors.New("snapshot timestamp is invalid")
						}
						fields[column] = at
					}
				}
			}
			if err := setTimestampOwner(ctx, tx, collection.table, id, entry); err != nil {
				return err
			}
			if err := backfillSourceTimestamps(ctx, tx, collection.table, collection.id, id, fields); err != nil {
				return err
			}
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET timestamp_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

// Backfills span several users and institutions in one transaction. These tables
// enforce the same owner/tenant policies for metadata updates as for ordinary writes.
func setTimestampOwner(ctx context.Context, tx pgx.Tx, table, id string, entry map[string]json.RawMessage) error {
	switch table {
	case "users":
		return setOwnerContext(ctx, tx, id, "")
	case "organizations":
		return setOwnerContext(ctx, tx, "", id)
	case "submissions", "org_templates", "org_exhibitions":
		var organizationID string
		if err := json.Unmarshal(entry["organizationId"], &organizationID); err != nil || organizationID == "" {
			return errors.New("timestamp projection organization is missing")
		}
		return setOwnerContext(ctx, tx, "", organizationID)
	default:
		return nil
	}
}

func backfillSourceTimestamps(ctx context.Context, tx pgx.Tx, table, key, id string, fields map[string]any) error {
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM `+pgx.Identifier{table}.Sanitize()+` source WHERE `+pgx.Identifier{key}.Sanitize()+`=$1`, id).Scan(&body); err != nil {
		return err
	}
	var row map[string]any
	if err := json.Unmarshal(body, &row); err != nil {
		return err
	}
	if err := compareProjectionFields(table, row, fields); err != nil {
		return err
	}
	if err := validateSourceTimestampFields(table, row, fields); err != nil {
		return err
	}
	metadata := timestampsFromFields(fields)
	if len(metadata.Values) == 0 {
		return nil
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	command, err := tx.Exec(ctx, `UPDATE `+pgx.Identifier{table}.Sanitize()+` SET source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($2::jsonb->'values')) WHERE `+pgx.Identifier{key}.Sanitize()+`=$1`, id, string(encoded))
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("timestamp backfill did not update its source row")
	}
	return nil
}
