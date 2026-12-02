package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/jackc/pgx/v5"
)

func orgExhibitionCommandSchema(ctx context.Context, tx pgx.Tx) (bool, error) {
	var available bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname=current_schema() AND p.proname='starpage_org_exhibition_command_guard')`).Scan(&available)
	return available, err
}

func requireOrgExhibitionCommandProjection(ctx context.Context, tx pgx.Tx) error {
	available, err := orgExhibitionCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	if !available {
		return errors.New("institution exhibition command schema is not initialized")
	}
	return requireOrgCommandProjection(ctx, tx)
}

func syncOrgExhibitionCommandProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	available, err := orgExhibitionCommandSchema(ctx, tx)
	if err != nil || !available {
		return err
	}
	var current, previous struct {
		Exhibitions map[string]*education.OrgExhibition  `json:"orgExhibitions"`
		Operations  map[string]*orgadmin.StoredOperation `json:"orgOperations"`
	}
	if err := json.Unmarshal(payload, &current); err != nil {
		return errors.New("institution exhibition snapshot is invalid")
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if !initial {
		for _, id := range sortedIDs(current.Exhibitions) {
			if previous.Exhibitions[id] == nil || !projectionEqual(current.Exhibitions[id], previous.Exhibitions[id]) {
				return errors.New("institution exhibition changes require its direct command projection")
			}
		}
		for _, id := range sortedIDs(previous.Exhibitions) {
			if current.Exhibitions[id] == nil {
				return errors.New("institution exhibition changes require its direct command projection")
			}
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.org_exhibition_backfill','1',true)`); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Exhibitions) {
		value := current.Exhibitions[id]
		if value == nil || value.ID != id || value.OrganizationID == "" {
			return errors.New("institution exhibition original identity is invalid")
		}
		if !initial && projectionEqual(value, previous.Exhibitions[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
			return err
		}
		fields := map[string]any{
			"id": id, "organization_id": value.OrganizationID, "title": value.Title,
			"description": value.Description, "cover_url": value.CoverURL, "work_ids": value.WorkIDs,
			"start_at": value.StartAt, "end_at": value.EndAt, "status": value.Status, "sort": value.Sort,
			"created_by": value.CreatedBy, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt,
		}
		if err := validateIdentityInitial(ctx, tx, "org_exhibitions", id, fields, nil, false); err != nil {
			return err
		}
		if initial {
			if err := backfillSourceTimestamps(ctx, tx, "org_exhibitions", "id", id, map[string]any{"created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "start_at": value.StartAt, "end_at": value.EndAt}); err != nil {
				return err
			}
		}
	}
	for _, key := range sortedIDs(current.Operations) {
		operation := current.Operations[key]
		if operation == nil || key != operation.OrganizationID+":"+operation.ActorID+":"+operation.RequestKey {
			return errors.New("institution exhibition receipt key is invalid")
		}
		if operation.Kind != "exhibition.create" && operation.Kind != "exhibition.update" && operation.Kind != "exhibition.delete" || len(operation.Result) == 0 {
			continue
		}
		var result education.InstitutionExhibitionCommandResult
		if err := json.Unmarshal(operation.Result, &result); err != nil {
			return errors.New("institution exhibition original result is invalid")
		}
		if err := education.ValidateInstitutionExhibitionResult(result, operation.OrganizationID, operation.RequestKey, operation.Kind, operation.ResourceID); err != nil {
			return err
		}
	}
	// 独立 SQL 证据不能被旧快照漏掉；只读取跨机构索引，不回写任何展映或原回执。
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','education',true)`); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id,organization_id FROM org_exhibitions ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, organizationID string
		if err := rows.Scan(&id, &organizationID); err != nil {
			return err
		}
		value := current.Exhibitions[id]
		if value == nil || value.OrganizationID != organizationID {
			return errors.New("institution exhibition SQL evidence is absent from the compatibility snapshot")
		}
	}
	return rows.Err()
}
