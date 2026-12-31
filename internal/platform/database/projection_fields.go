package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func upsertDomainFields(ctx context.Context, tx pgx.Tx, table, key string, fields map[string]any) error {
	switch table {
	case "plans", "orders", "invoices", "subscriptions", "tool_pricing", "channels", "coupons", "coupon_redemptions", "invites",
		"articles", "banners", "activities", "activity_signups", "activity_submissions", "activity_judge_scores", "notices", "faqs", "feedback", "topics",
		"courses", "lessons", "classes", "assignments", "submissions", "consultations", "org_templates", "org_exhibitions",
		"site_settings", "feature_flags", "notification_templates", "notification_broadcasts", "user_notifications", "admin_export_jobs",
		"publications", "comments", "reports", "publication_reviews", "video_projects", "video_shots", "card_themes", "card_theme_versions", "card_sets", "cards",
		"notary_records", "print_products", "print_addresses", "print_orders", "voice_catalog", "music_catalog", "style_catalog", "tool_presets", "admin_tags", "asset_moderation_items", "account_deletion_requests", "guardian_consents", "daily_point_grants":
	default:
		return errors.New("unsupported domain projection table")
	}
	addSourceTimestamps(table, fields)
	if table == "classes" {
		available, err := orgCommandSchema(ctx, tx)
		if err != nil {
			return err
		}
		if !available {
			delete(fields, "source_timestamps")
		}
	}
	columns := sortedIDs(fields)
	names, values, updates := []string{}, []string{}, []string{}
	args := []any{}
	for i, column := range columns {
		quoted := pgx.Identifier{column}.Sanitize()
		names = append(names, quoted)
		values = append(values, fmt.Sprintf("$%d", i+1))
		value := fields[column]
		if projectionJSONColumn(table, column) {
			encoded, err := json.Marshal(value)
			if err != nil {
				return err
			}
			value = json.RawMessage(encoded)
		}
		args = append(args, value)
		if column != key && column != "created_at" {
			if column == "source_timestamps" {
				updates = append(updates, `source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(`+pgx.Identifier{table}.Sanitize()+`.source_timestamps->'values','{}'::jsonb)||(EXCLUDED.source_timestamps->'values'))`)
			} else {
				updates = append(updates, quoted+"=EXCLUDED."+quoted)
			}
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO `+pgx.Identifier{table}.Sanitize()+`(`+strings.Join(names, ",")+`) VALUES(`+strings.Join(values, ",")+`) ON CONFLICT(`+pgx.Identifier{key}.Sanitize()+`) DO UPDATE SET `+strings.Join(updates, ","), args...)
	return err
}

func projectionJSONColumn(table, column string) bool {
	if column == "source_timestamps" {
		return true
	}
	switch table {
	case "plans":
		return column == "benefits"
	case "orders":
		return column == "membership"
	case "notary_records":
		return column == "source_snapshot"
	case "tool_pricing":
		return column == "model_prices" || column == "resolution_prices"
	case "articles":
		return column == "tags"
	case "feedback":
		return column == "images"
	case "topics":
		return column == "work_ids"
	case "site_settings":
		return column == "payload"
	case "publications":
		return column == "tags" || column == "snapshot" || column == "public_organization"
	case "reports":
		return column == "evidence"
	case "card_themes":
		return column == "tags"
	case "card_theme_versions":
		return column == "snapshot"
	case "music_catalog", "style_catalog":
		return column == "tags"
	case "guardian_consents":
		return column == "scopes"
	}
	return false
}
