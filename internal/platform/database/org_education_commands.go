package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
	"github.com/jackc/pgx/v5"
)

func orgClassCanTeach(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, class *education.ClassGroup) error {
	if principal.Member == nil {
		return nil
	}
	classes, err := orgTeacherClassIDs(ctx, tx, principal.Actor.OrganizationID, principal.Member)
	if err != nil {
		return err
	}
	for _, id := range classes {
		if id == class.ID {
			return nil
		}
	}
	return apperr.Forbidden("只能处理自己负责班级的教学任务")
}

func loadOrgCommandAssignment(ctx context.Context, tx pgx.Tx, organizationID, id string, lock bool) (*education.Assignment, error) {
	query := `SELECT to_jsonb(a) FROM assignments a WHERE id=$1 AND organization_id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	var body []byte
	if err := tx.QueryRow(ctx, query, id, organizationID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("作业不存在")
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.Assignment](body, nil)
	return &value, err
}

func (s *StateStore) CreateInstitutionAssignment(ctx context.Context, actor identity.Actor, input education.InstitutionAssignmentInput) (*education.Assignment, error) {
	rawDue := input.DueAt
	input, err := education.NormalizeInstitutionAssignment(input, time.Time{})
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.DueAt = rawDue
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgCommandDigest(input)
	if err != nil {
		return nil, err
	}
	var result *education.Assignment
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "assignments.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "assignment.create", digest); err != nil {
			return nil, err
		} else if original != nil {
			if err := verifyOrgReceiptTarget(ctx, tx, principal, "assignment.create", original.ResourceID); err != nil {
				return nil, err
			}
			result, err = loadOrgCommandAssignment(ctx, tx, actor.OrganizationID, original.ResourceID, false)
			return nil, err
		}
		class, err := loadOrgCommandClass(ctx, tx, actor.OrganizationID, input.ClassID, true)
		if err != nil {
			return nil, err
		}
		if err := orgClassCanTeach(ctx, tx, principal, class); err != nil {
			return nil, err
		}
		if input.CourseID != "" {
			var id string
			if err := tx.QueryRow(ctx, `SELECT c.id FROM courses c JOIN class_courses cc ON cc.course_id=c.id AND cc.class_id=$1 WHERE c.id=$2 AND c.status='published' AND (c.organization_id IS NULL OR c.organization_id=$3) FOR SHARE OF c,cc`, class.ID, input.CourseID, actor.OrganizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.BadRequest("关联课程必须是该班级已分配的已发布课程")
			} else if err != nil {
				return nil, err
			}
		}
		students, err := orgClassStudentCount(ctx, tx, actor.OrganizationID, class.ID)
		if err != nil {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		value, err := education.PrepareInstitutionAssignment(actor.OrganizationID, idgen.New("asg"), input, students, now)
		if err != nil {
			return nil, err
		}
		fields := map[string]any{"id": value.ID, "organization_id": value.OrganizationID, "class_id": value.ClassID, "course_id": nullableValue(value.CourseID), "title": value.Title, "description": value.Description, "due_at": value.DueAt, "status": value.Status, "submitted_count": 0, "total_count": students, "created_at": value.CreatedAt}
		if err := upsertDomainFields(ctx, tx, "assignments", "id", fields); err != nil {
			return nil, err
		}
		audit, err := orgCommandAudit(ctx, tx, actor, "org.assignment.create", "assignment", value.ID, "发布作业 "+value.Title, nil, nil, now)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{{Path: []string{"assignments", value.ID}, Value: &value, CreateParent: true}, audit}
		if input.RequestKey != "" {
			receipt, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "assignment.create", digest, value.ID, "", 0, now)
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

func loadOrgCommandSubmission(ctx context.Context, tx pgx.Tx, organizationID, id string, lock bool) (*education.AssignmentSubmission, error) {
	query := `SELECT to_jsonb(s) FROM submissions s WHERE id=$1 AND organization_id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	var body []byte
	if err := tx.QueryRow(ctx, query, id, organizationID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("提交记录不存在")
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.AssignmentSubmission](body, educationSubmissionRenames)
	return &value, err
}

func (s *StateStore) ReviewInstitutionSubmission(ctx context.Context, actor identity.Actor, submissionID string, input education.InstitutionReviewInput) (*education.AssignmentSubmission, error) {
	input.Feedback = strings.TrimSpace(input.Feedback)
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgCommandDigest(education.InstitutionCommandDigest{Kind: "assignment.review", Input: education.InstitutionReviewDigestInput{SubmissionID: submissionID, Input: input}})
	if err != nil {
		return nil, err
	}
	var result *education.AssignmentSubmission
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "submissions.review", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "assignment.review", digest); err != nil {
			return nil, err
		} else if original != nil && len(original.Result) > 0 {
			if err := verifyOrgReceiptTarget(ctx, tx, principal, "assignment.review", original.ResourceID); err != nil {
				return nil, err
			}
			var value education.AssignmentSubmission
			if err := json.Unmarshal(original.Result, &value); err != nil || value.ID != submissionID || value.OrganizationID != actor.OrganizationID {
				return nil, errors.New("institution original review result is invalid")
			}
			result = &value
			return nil, nil
		}
		current, err := loadOrgCommandSubmission(ctx, tx, actor.OrganizationID, submissionID, true)
		if err != nil {
			return nil, err
		}
		assignment, err := loadOrgCommandAssignment(ctx, tx, actor.OrganizationID, current.AssignmentID, true)
		if err != nil || assignment.ClassID != current.ClassID {
			if err != nil {
				return nil, err
			}
			return nil, apperr.NotFound("关联作业不存在或归属不一致")
		}
		class, err := loadOrgCommandClass(ctx, tx, actor.OrganizationID, current.ClassID, true)
		if err != nil {
			return nil, err
		}
		if err := orgClassCanTeach(ctx, tx, principal, class); err != nil {
			return nil, err
		}
		var student string
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND organization_id=$2 AND role='student' AND deleted_at IS NULL FOR SHARE`, current.StudentID, actor.OrganizationID).Scan(&student); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("作业学生归属已失效")
		} else if err != nil {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		value, changed, err := education.PrepareInstitutionReview(*current, input, actor.DisplayName, now)
		if err != nil {
			return nil, err
		}
		result = &value
		patches := []compatibilityPatch{}
		if changed {
			if err := writeInstitutionSubmission(ctx, tx, value); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"assignmentSubmissions", value.ID}, Value: &value, CreateParent: true})
			notifications, err := moderationNotification(ctx, tx, value.StudentID, "system", "作业已点评", fmt.Sprintf("《%s》已点评，得分%d。%s", assignment.Title, value.Score, value.Feedback), "/assignments?assignment="+assignment.ID, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, notifications...)
			audit, err := orgCommandAudit(ctx, tx, actor, "org.assignment.review", "submission", value.ID, "点评作业提交", nil, nil, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, audit)
		}
		if input.RequestKey != "" {
			receipt, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "assignment.review", digest, value.ID, value.StudentID, 0, now, value)
			if err != nil {
				return nil, err
			}
			patches = append(patches, receipt)
		}
		return patches, nil
	})
	return result, err
}

func writeInstitutionSubmission(ctx context.Context, tx pgx.Tx, value education.AssignmentSubmission) error {
	fields := map[string]any{"id": value.ID, "assignment_id": value.AssignmentID, "organization_id": value.OrganizationID, "class_id": value.ClassID, "student_id": value.StudentID, "student_name": value.StudentName, "work_id": nullableValue(value.WorkID), "content": value.Content, "status": value.Status, "score": value.Score, "comment": value.Feedback, "submitted_at": value.SubmittedAt, "graded_at": value.ReviewedAt, "reviewed_by_label": value.ReviewedBy}
	return upsertDomainFields(ctx, tx, "submissions", "id", fields)
}

func (s *StateStore) UpdateInstitutionSettings(ctx context.Context, actor identity.Actor, input education.InstitutionSettingsInput) (*identity.Organization, error) {
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgCommandDigest(education.InstitutionCommandDigest{Kind: "settings.update", Input: input})
	if err != nil {
		return nil, err
	}
	var result *identity.Organization
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "settings.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "settings.update", digest); err != nil {
			return nil, err
		} else if original != nil && len(original.Result) > 0 {
			var value identity.Organization
			if err := json.Unmarshal(original.Result, &value); err != nil || value.ID != actor.OrganizationID {
				return nil, errors.New("institution original settings result is invalid")
			}
			result = &value
			return nil, nil
		}
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM organizations WHERE id=$1 FOR UPDATE`, actor.OrganizationID).Scan(&id); err != nil {
			return nil, err
		}
		current, _, err := readIdentityOrganization(ctx, tx, actor.OrganizationID)
		if err != nil {
			return nil, err
		}
		if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, current.UpdatedAt) {
			return nil, apperr.Conflict("机构设置已被修改，请重新读取后核对")
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		value, err := identity.PrepareOrgSettings(*current, input, now)
		if err != nil {
			return nil, apperr.BadRequest(err.Error())
		}
		policy, err := json.Marshal(value.MinorPolicy)
		if err != nil {
			return nil, err
		}
		times, err := json.Marshal(timestampsFromFields(map[string]any{"updated_at": value.UpdatedAt}))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET name=$2,contact=$3,phone=$4,brand_color=$5,minor_policy=$6::jsonb,updated_at=$7,source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($8::jsonb->'values')) WHERE id=$1`, value.ID, value.Name, value.Contact, value.Phone, value.BrandColor, string(policy), value.UpdatedAt, string(times)); err != nil {
			return nil, err
		}
		before := map[string]any{"name": current.Name, "brandColor": current.BrandColor, "minorPolicy": current.MinorPolicy}
		after := map[string]any{"name": value.Name, "brandColor": value.BrandColor, "minorPolicy": value.MinorPolicy}
		audit, err := orgCommandAudit(ctx, tx, actor, "org.settings.update", "organization", value.ID, "更新机构设置", before, after, now)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{{Path: []string{"organizations", value.ID}, Value: &value, CreateParent: true}, audit}
		if input.RequestKey != "" {
			receipt, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "settings.update", digest, value.ID, "", 0, now, value)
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
