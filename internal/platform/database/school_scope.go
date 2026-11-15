package database

import (
	"context"
	"encoding/json"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func loadTeacherClassIDs(ctx context.Context, tx pgx.Tx, organizationID string, member *identity.OrgMember) ([]string, error) {
	if member == nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT id FROM classes WHERE organization_id=$1 AND (teacher_id=$2 OR id=ANY($3::text[])) ORDER BY id`, organizationID, member.UserID, member.ClassIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

func loadSchoolSubjects(ctx context.Context, tx pgx.Tx, actor identity.Actor, member *identity.OrgMember) ([]string, error) {
	classes, err := loadTeacherClassIDs(ctx, tx, actor.OrganizationID, member)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT m.user_id FROM org_members m JOIN users u ON u.id=m.user_id WHERE m.organization_id=$1 AND m.status='active' AND u.status='active' AND u.deleted_at IS NULL AND u.organization_id=$1 AND u.role=m.role AND m.role IN ('teacher','student') AND (NOT $2 OR m.user_id=$3 OR m.role='student' AND EXISTS(SELECT 1 FROM org_member_classes mc JOIN classes c ON c.id=mc.class_id AND c.organization_id=$1 WHERE mc.member_id=m.id AND mc.organization_id=$1 AND c.id=ANY($4::text[]))) ORDER BY m.user_id`, actor.OrganizationID, member != nil, actor.UserID, classes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

func schoolLibraryScope(ctx context.Context, tx pgx.Tx, subjects []string, preview bool) error {
	encoded, err := json.Marshal(subjects)
	if err != nil {
		return err
	}
	previewValue := "0"
	if preview {
		previewValue = "1"
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.school_read','1',true),set_config('app.school_subjects',$1,true),set_config('app.school_preview',$2,true)`, string(encoded), previewValue)
	return err
}
