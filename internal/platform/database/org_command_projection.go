package database

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/jackc/pgx/v5"
)

func orgCommandSchema(ctx context.Context, tx pgx.Tx) (bool, error) {
	var present bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='application_state' AND column_name='org_command_projection_version')`).Scan(&present)
	return present, err
}

func requireOrgCommandProjection(ctx context.Context, tx pgx.Tx) error {
	var version int
	if err := tx.QueryRow(ctx, `SELECT org_command_projection_version FROM application_state WHERE id=$1`, applicationStateID).Scan(&version); err != nil {
		return err
	}
	if version != 1 {
		return errors.New("institution command projection is not initialized")
	}
	return nil
}

func backfillOrgCommandProjection(ctx context.Context, tx pgx.Tx, payload []byte, initial bool) error {
	var current struct {
		Organizations map[string]*identity.Organization    `json:"organizations"`
		Classes       map[string]*education.ClassGroup     `json:"classes"`
		Members       map[string]*identity.OrgMember       `json:"orgMembers"`
		Operations    map[string]*orgadmin.StoredOperation `json:"orgOperations"`
	}
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.org_command_backfill','1',true)`); err != nil {
		return err
	}
	if initial {
		for _, id := range sortedIDs(current.Classes) {
			class := current.Classes[id]
			if class == nil || class.ID != id {
				return errors.New("original institution class identity is invalid")
			}
			if err := setOwnerContext(ctx, tx, "", class.OrganizationID); err != nil {
				return err
			}
			if err := backfillSourceTimestamps(ctx, tx, "classes", "id", id, map[string]any{"created_at": class.CreatedAt}); err != nil {
				return err
			}
			if err := setClassCourseOrder(ctx, tx, id, class.CourseIDs, true); err != nil {
				return err
			}
		}
		for _, id := range sortedIDs(current.Members) {
			member := current.Members[id]
			if member == nil || member.ID != id {
				return errors.New("original institution member identity is invalid")
			}
			if err := setOwnerContext(ctx, tx, member.UserID, member.OrganizationID); err != nil {
				return err
			}
			if err := backfillSourceTimestamps(ctx, tx, "org_members", "id", id, map[string]any{"created_at": member.CreatedAt}); err != nil {
				return err
			}
		}
	}
	if err := syncOrgCommandReceiptProjection(ctx, tx, current.Organizations, current.Operations, initial); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET org_command_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func setClassCourseOrder(ctx context.Context, tx pgx.Tx, classID string, ids []string, initial bool) error {
	rows, err := tx.Query(ctx, `SELECT course_id,business_sort FROM class_courses WHERE class_id=$1 ORDER BY course_id`, classID)
	if err != nil {
		return err
	}
	saved := map[string]int{}
	for rows.Next() {
		var id string
		var order int
		if err := rows.Scan(&id, &order); err != nil {
			rows.Close()
			return err
		}
		saved[id] = order
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	wanted := map[string]int{}
	for index, id := range ids {
		if id == "" {
			return errors.New("institution class course identifier is empty")
		}
		if _, exists := wanted[id]; exists {
			return errors.New("institution class course identifiers are duplicated")
		}
		wanted[id] = index
	}
	if len(saved) != len(wanted) {
		return errors.New("institution class course list differs from original source")
	}
	for id, index := range wanted {
		order, exists := saved[id]
		if !exists || initial && order >= 0 && order != index {
			return errors.New("institution class course order conflicts with original source")
		}
		if order != index {
			if _, err := tx.Exec(ctx, `UPDATE class_courses SET business_sort=$3 WHERE class_id=$1 AND course_id=$2`, classID, id, index); err != nil {
				return err
			}
		}
	}
	return nil
}

func syncOrgCommandReceiptProjection(ctx context.Context, tx pgx.Tx, organizations map[string]*identity.Organization, operations map[string]*orgadmin.StoredOperation, initial bool) error {
	byOrganization := make(map[string][]*orgadmin.StoredOperation)
	for _, key := range sortedIDs(operations) {
		value := operations[key]
		if value == nil || value.OrganizationID == "" || organizations[value.OrganizationID] == nil || key != value.OrganizationID+":"+value.ActorID+":"+value.RequestKey {
			return errors.New("institution original operation key is invalid")
		}
		byOrganization[value.OrganizationID] = append(byOrganization[value.OrganizationID], value)
	}
	// 回执表始终启用机构隔离。按机构核对原始记录和总数，不能沿用上一个投影留下的机构。
	for _, organizationID := range sortedIDs(organizations) {
		if err := setOwnerContext(ctx, tx, "", organizationID); err != nil {
			return err
		}
		receipts := byOrganization[organizationID]
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM org_operation_requests WHERE organization_id=$1`, organizationID).Scan(&count); err != nil {
			return err
		}
		if count != len(receipts) {
			return errors.New("institution command projection would discard original SQL evidence")
		}
		for _, value := range receipts {
			if err := checkOrgCommandReceipt(ctx, tx, value, initial); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkOrgCommandReceipt(ctx context.Context, tx pgx.Tx, value *orgadmin.StoredOperation, initial bool) error {
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM org_operation_requests source WHERE organization_id=$1 AND actor_id=$2 AND request_key=$3`, value.OrganizationID, value.ActorID, value.RequestKey).Scan(&body); err != nil {
		return err
	}
	current, err := decodeDomainRow[orgadmin.StoredOperation](body, nil)
	if err != nil {
		return err
	}
	if string(current.Result) == "null" {
		current.Result = nil
	}
	candidate := *value
	if string(candidate.Result) == "null" {
		candidate.Result = nil
	}
	if !current.CreatedAt.Equal(candidate.CreatedAt.Truncate(time.Microsecond)) {
		if !current.CreatedAt.Equal(candidate.CreatedAt) {
			return errors.New("institution receipt original timestamp conflicts")
		}
	}
	current.CreatedAt = candidate.CreatedAt
	var currentResult, candidateResult any
	if len(current.Result) > 0 {
		if err := json.Unmarshal(current.Result, &currentResult); err != nil {
			return err
		}
	}
	if len(candidate.Result) > 0 {
		if err := json.Unmarshal(candidate.Result, &candidateResult); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(currentResult, candidateResult) {
		return errors.New("institution receipt frozen result conflicts")
	}
	current.Result, candidate.Result = nil, nil
	if !reflect.DeepEqual(current, candidate) {
		return errors.New("institution receipt source or frozen result conflicts")
	}
	if initial {
		metadata, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": value.CreatedAt}))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE org_operation_requests SET source_timestamps=$4::jsonb WHERE organization_id=$1 AND actor_id=$2 AND request_key=$3 AND source_timestamps='{}'::jsonb`, value.OrganizationID, value.ActorID, value.RequestKey, string(metadata)); err != nil {
			return err
		}
	}
	return nil
}
