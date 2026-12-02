package database

import (
	"context"
	"errors"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func loadOrgCommandClass(ctx context.Context, tx pgx.Tx, organizationID, id string, lock bool) (*education.ClassGroup, error) {
	if lock {
		var saved string
		if err := tx.QueryRow(ctx, `SELECT id FROM classes WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, organizationID).Scan(&saved); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("班级不存在")
		} else if err != nil {
			return nil, err
		}
	}
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(c)||jsonb_build_object('courseIds',COALESCE((SELECT jsonb_agg(cc.course_id ORDER BY COALESCE((to_jsonb(cc)->>'business_sort')::integer,-1),cc.course_id) FROM class_courses cc WHERE cc.class_id=c.id),'[]'::jsonb)) FROM classes c WHERE id=$1 AND organization_id=$2`, id, organizationID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("班级不存在")
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.ClassGroup](body, nil)
	return &value, err
}

func (s *StateStore) CreateInstitutionClass(ctx context.Context, actor identity.Actor, input education.InstitutionClassInput) (*education.ClassGroup, error) {
	input, err := education.NormalizeInstitutionClass(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgCommandDigest(input)
	if err != nil {
		return nil, err
	}
	var result *education.ClassGroup
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "classes.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "class.create", digest); err != nil {
			return nil, err
		} else if original != nil {
			result, err = loadOrgCommandClass(ctx, tx, actor.OrganizationID, original.ResourceID, false)
			return nil, err
		}
		teacherName := ""
		if input.TeacherID != "" {
			var userID string
			if err := tx.QueryRow(ctx, `SELECT u.id FROM users u JOIN org_members m ON m.user_id=u.id AND m.organization_id=$1 WHERE u.id=$2 AND u.organization_id=$1 AND u.role='teacher' AND u.status='active' AND u.deleted_at IS NULL AND m.role='teacher' AND m.status='active' FOR SHARE OF u,m`, actor.OrganizationID, input.TeacherID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.BadRequest("班级教师必须是当前机构的有效教师")
			} else if err != nil {
				return nil, err
			}
			user, _, _, err := readIdentityUser(ctx, tx, userID)
			if err != nil {
				return nil, err
			}
			teacherName = user.Nickname
		}
		for _, courseID := range input.CourseIDs {
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM courses WHERE id=$1 AND status='published' AND (organization_id IS NULL OR organization_id=$2) FOR SHARE`, courseID, actor.OrganizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.BadRequest("分配课程必须是已发布的公共课程或当前机构课程")
			} else if err != nil {
				return nil, err
			}
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		value, err := education.PrepareInstitutionClass(actor.OrganizationID, idgen.New("cls"), input, teacherName, now)
		if err != nil {
			return nil, err
		}
		fields := map[string]any{"id": value.ID, "organization_id": value.OrganizationID, "name": value.Name, "grade": value.Grade, "teacher_id": nullableValue(value.TeacherID), "teacher_name": value.TeacherName, "student_count": 0, "created_at": value.CreatedAt}
		if err := upsertDomainFields(ctx, tx, "classes", "id", fields); err != nil {
			return nil, err
		}
		for index, courseID := range value.CourseIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO class_courses(class_id,course_id,business_sort) VALUES($1,$2,$3)`, value.ID, courseID, index); err != nil {
				return nil, err
			}
		}
		if value.TeacherID != "" {
			if err := syncOrgCourseMediaUsersForMember(ctx, tx, actor.OrganizationID, value.TeacherID); err != nil {
				return nil, err
			}
		}
		audit, err := orgCommandAudit(ctx, tx, actor, "org.class.create", "class", value.ID, "创建班级 "+value.Name, nil, nil, now)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{{Path: []string{"classes", value.ID}, Value: &value, CreateParent: true}, audit}
		if input.RequestKey != "" {
			receipt, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "class.create", digest, value.ID, "", 0, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, receipt)
		}
		result = &value
		return patches, nil
	})
	return result, err
}
