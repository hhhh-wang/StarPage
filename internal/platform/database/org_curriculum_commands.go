package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ education.InstitutionCurriculumCommands = (*StateStore)(nil)
var _ education.InstitutionCurriculumCommandResults = (*StateStore)(nil)

func (s *StateStore) UpsertInstitutionCourse(ctx context.Context, actor identity.Actor, courseID string, input education.InstitutionCourseInput) (*education.Course, error) {
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if courseID != "" && strings.TrimSpace(courseID) == "" {
		return nil, apperr.BadRequest("课程标识无效")
	}
	kind := education.InstitutionCourseUpdate
	digestInput := any(education.InstitutionCommandDigest{
		Kind:  kind,
		Input: education.InstitutionCourseDigestInput{CourseID: courseID, Input: input},
	})
	if courseID == "" {
		kind = education.InstitutionCourseCreate
		// 旧创建回执只使用校验后的原始输入摘要，保持既有 requestKey 可恢复。
		digestInput = input
	}
	digest, err := orgCommandDigest(digestInput)
	if err != nil {
		return nil, err
	}

	var result *education.Course
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCurriculumCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "courses.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor

		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, kind, digest); err != nil {
			return nil, err
		} else if original != nil {
			if courseID != "" && original.ResourceID != courseID {
				return nil, apperr.Conflict("相同请求标识已用于其他课程，请核对原结果")
			}
			value, err := orgCurriculumReceiptResult(ctx, tx, actor, original)
			if err != nil {
				return nil, err
			}
			result = value.Course
			return nil, nil
		}

		current := education.Course{}
		if courseID != "" {
			value, err := loadOrgCommandCourse(ctx, tx, actor.OrganizationID, courseID, true)
			if err != nil {
				return nil, err
			}
			current = *value
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		action := "org.course.update"
		before := orgCourseSummary(current)
		if courseID == "" {
			current.ID, current.SchoolID = idgen.New("crs"), actor.OrganizationID
			current.TeacherName, current.CreatedAt = actor.DisplayName, now
			action, before = "org.course.create", map[string]any{}
		}
		next, err := education.PrepareInstitutionCourse(current, input, actor.OrganizationID, func() string { return idgen.New("lsn") }, now)
		if err != nil {
			return nil, err
		}
		if err := validateOrgCommandLessonIDs(ctx, tx, next.ID, next.Lessons); err != nil {
			return nil, err
		}
		if err := setOrgCurriculumCommandTarget(ctx, tx, "course", next.ID, "courses.write", "upsert"); err != nil {
			return nil, err
		}
		if err := writeOrgCommandCourse(ctx, tx, next); err != nil {
			return nil, orgCurriculumWriteError(err)
		}
		if err := writeOrgCommandLessons(ctx, tx, current.Lessons, next); err != nil {
			return nil, orgCurriculumWriteError(err)
		}
		userIDs, err := orgCourseMemberIDs(ctx, tx, actor.OrganizationID, next.ID)
		if err != nil {
			return nil, err
		}
		if err := syncOrgCommandMedia(ctx, tx, principal, "courses", next.ID, &next, "courses.read", userIDs); err != nil {
			return nil, err
		}
		audit, err := orgCommandAudit(ctx, tx, actor, action, "course", next.ID, "保存校本课程《"+next.Title+"》", before, orgCourseSummary(next), now)
		if err != nil {
			return nil, err
		}
		value := &education.CurriculumCommandResult{RequestKey: input.RequestKey, Kind: kind, Course: &next}
		patches := []compatibilityPatch{{Path: []string{"courses", next.ID}, Value: &next, CreateParent: true}, audit}
		patches, err = completeOrgCurriculumCommand(ctx, tx, principal, value, digest, now, patches)
		if err != nil {
			return nil, err
		}
		result = value.Course
		return patches, nil
	})
	return result, err
}

func (s *StateStore) UpsertInstitutionTemplate(ctx context.Context, actor identity.Actor, templateID string, input education.InstitutionTemplateInput) (*education.OrgTemplate, error) {
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if templateID != "" && strings.TrimSpace(templateID) == "" {
		return nil, apperr.BadRequest("模板标识无效")
	}
	kind := education.InstitutionTemplateUpdate
	digestInput := any(education.InstitutionCommandDigest{
		Kind:  kind,
		Input: education.InstitutionTemplateDigestInput{TemplateID: templateID, Input: input},
	})
	if templateID == "" {
		kind = education.InstitutionTemplateCreate
		// 与旧模板创建回执保持一致，创建摘要直接覆盖校验后的输入。
		digestInput = input
	}
	digest, err := orgCommandDigest(digestInput)
	if err != nil {
		return nil, err
	}

	var result *education.OrgTemplate
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCurriculumCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "courses.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor

		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, kind, digest); err != nil {
			return nil, err
		} else if original != nil {
			if templateID != "" && original.ResourceID != templateID {
				return nil, apperr.Conflict("相同请求标识已用于其他模板，请核对原结果")
			}
			value, err := orgCurriculumReceiptResult(ctx, tx, actor, original)
			if err != nil {
				return nil, err
			}
			result = value.Template
			return nil, nil
		}

		current := education.OrgTemplate{}
		if templateID != "" {
			value, err := loadOrgCommandTemplate(ctx, tx, actor.OrganizationID, templateID, true)
			if err != nil {
				return nil, err
			}
			current = *value
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		action := "org.template.update"
		before := orgTemplateSummary(current)
		if templateID == "" {
			current.ID, current.OrganizationID = idgen.New("tpl"), actor.OrganizationID
			current.CreatedBy, current.CreatedAt = actor.DisplayName, now
			action, before = "org.template.create", map[string]any{}
		}
		next, err := education.PrepareInstitutionTemplateCommand(current, input, actor.OrganizationID, now)
		if err != nil {
			return nil, err
		}
		if err := setOrgCurriculumCommandTarget(ctx, tx, "template", next.ID, "courses.write", "upsert"); err != nil {
			return nil, err
		}
		if err := writeOrgCommandTemplate(ctx, tx, next); err != nil {
			return nil, err
		}
		if err := syncOrgCommandMedia(ctx, tx, principal, "orgTemplates", next.ID, &next, "courses.read", nil); err != nil {
			return nil, err
		}
		audit, err := orgCommandAudit(ctx, tx, actor, action, "org_template", next.ID, "保存教学内容模板《"+next.Title+"》", before, orgTemplateSummary(next), now)
		if err != nil {
			return nil, err
		}
		value := &education.CurriculumCommandResult{RequestKey: input.RequestKey, Kind: kind, Template: &next}
		patches := []compatibilityPatch{{Path: []string{"orgTemplates", next.ID}, Value: &next, CreateParent: true}, audit}
		patches, err = completeOrgCurriculumCommand(ctx, tx, principal, value, digest, now, patches)
		if err != nil {
			return nil, err
		}
		result = value.Template
		return patches, nil
	})
	return result, err
}

func (s *StateStore) UseInstitutionTemplate(ctx context.Context, actor identity.Actor, templateID, requestKey string) (*education.OrgTemplate, error) {
	key, err := orgadmin.ValidateRequestKey(requestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if strings.TrimSpace(templateID) == "" {
		return nil, apperr.BadRequest("模板标识无效")
	}
	digest, err := orgCommandDigest(templateID)
	if err != nil {
		return nil, err
	}

	var result *education.OrgTemplate
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCurriculumCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "courses.read", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor

		current, err := loadOrgCommandTemplate(ctx, tx, actor.OrganizationID, templateID, true)
		if err != nil {
			return nil, err
		}
		if current.Status != "published" {
			return nil, apperr.NotFound("教学内容模板不存在或未发布")
		}
		if original, err := readOrgCommandReceipt(ctx, tx, actor, key, education.InstitutionTemplateUse, digest); err != nil {
			return nil, err
		} else if original != nil {
			if original.ResourceID != templateID {
				return nil, apperr.Conflict("相同请求标识已用于其他模板，请核对原结果")
			}
			value, err := orgCurriculumReceiptResult(ctx, tx, actor, original)
			if err != nil {
				return nil, err
			}
			result = value.Template
			return nil, nil
		}

		next, err := education.PrepareInstitutionTemplateUse(*current, actor.OrganizationID)
		if err != nil {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		if err := setOrgCurriculumCommandTarget(ctx, tx, "template", next.ID, "courses.read", "use"); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE org_templates SET usage_count=$3 WHERE organization_id=$1 AND id=$2`, actor.OrganizationID, next.ID, next.UsageCount); err != nil {
			return nil, err
		}
		audit, err := orgCommandAudit(ctx, tx, actor, "org.template.use", "org_template", next.ID, "使用教学内容模板《"+next.Title+"》", orgTemplateSummary(*current), orgTemplateSummary(next), now)
		if err != nil {
			return nil, err
		}
		value := &education.CurriculumCommandResult{RequestKey: key, Kind: education.InstitutionTemplateUse, Template: &next}
		patches := []compatibilityPatch{{Path: []string{"orgTemplates", next.ID}, Value: &next}, audit}
		patches, err = completeOrgCurriculumCommand(ctx, tx, principal, value, digest, now, patches)
		if err != nil {
			return nil, err
		}
		result = value.Template
		return patches, nil
	})
	return result, err
}

func (s *StateStore) LoadInstitutionCurriculumCommandResult(ctx context.Context, actor identity.Actor, key string) (*education.CurriculumCommandResult, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	var result *education.CurriculumCommandResult
	err = s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := requireOrgCurriculumCommandProjection(ctx, tx); err != nil {
			return err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "", false)
		if err != nil {
			return err
		}
		original, err := readOrgCommandReceipt(ctx, tx, principal.Actor, key, "", "")
		if err != nil || original == nil {
			return err
		}
		permission := education.CurriculumCommandPermission(original.Kind)
		if permission == "" {
			return apperr.NotFound("该原请求不是课程或模板操作")
		}
		principal, err = authorizeOrgCommand(ctx, tx, actor, permission, false)
		if err != nil {
			return err
		}
		result, err = orgCurriculumReceiptResult(ctx, tx, principal.Actor, original)
		return err
	})
	return result, err
}

func requireOrgCurriculumCommandProjection(ctx context.Context, tx pgx.Tx) error {
	available, err := orgCurriculumCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	if !available {
		return errors.New("institution curriculum command schema is not initialized")
	}
	return requireOrgCommandProjection(ctx, tx)
}

func orgCurriculumCommandSchema(ctx context.Context, tx pgx.Tx) (bool, error) {
	var available bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname=current_schema() AND p.proname='starpage_org_curriculum_command_guard')`).Scan(&available)
	return available, err
}

func loadOrgCommandCourse(ctx context.Context, tx pgx.Tx, organizationID, id string, lock bool) (*education.Course, error) {
	query := `SELECT to_jsonb(c) FROM courses c WHERE organization_id=$1 AND id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	var body []byte
	if err := tx.QueryRow(ctx, query, organizationID, id).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("课程不存在")
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.Course](body, educationCourseRenames)
	if err != nil {
		return nil, err
	}
	lessonQuery := `SELECT to_jsonb(source) FROM lessons source WHERE course_id=$1 ORDER BY sort_order,id`
	if lock {
		lessonQuery += ` FOR UPDATE`
	}
	value.Lessons, err = queryDomainRows[education.Lesson](ctx, tx, lessonQuery, educationLessonRenames, id)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func loadOrgCommandTemplate(ctx context.Context, tx pgx.Tx, organizationID, id string, lock bool) (*education.OrgTemplate, error) {
	query := `SELECT to_jsonb(t) FROM org_templates t WHERE organization_id=$1 AND id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	var body []byte
	if err := tx.QueryRow(ctx, query, organizationID, id).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("教学内容模板不存在")
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.OrgTemplate](body, nil)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func validateOrgCommandLessonIDs(ctx context.Context, tx pgx.Tx, courseID string, lessons []education.Lesson) error {
	for _, lesson := range lessons {
		var existingCourseID string
		err := tx.QueryRow(ctx, `SELECT course_id FROM lessons WHERE id=$1 FOR SHARE`, lesson.ID).Scan(&existingCourseID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if existingCourseID != courseID {
			return apperr.Conflict("课时 ID 已属于其他课程")
		}
	}
	return nil
}

func writeOrgCommandCourse(ctx context.Context, tx pgx.Tx, value education.Course) error {
	return upsertDomainFields(ctx, tx, "courses", "id", map[string]any{
		"id": value.ID, "organization_id": nullableValue(value.SchoolID), "title": value.Title,
		"summary": value.Summary, "cover_url": value.CoverURL, "grade": value.Grade,
		"category": value.Category, "level": value.Level, "teacher_name": value.TeacherName,
		"teacher_title": value.TeacherTitle, "status": value.Status, "featured": value.Featured,
		"lesson_count": value.LessonCount, "duration_minutes": value.Duration,
		"student_count": value.StudentCount, "rating": value.Rating, "created_at": value.CreatedAt,
		"updated_at": value.UpdatedAt,
	})
}

func writeOrgCommandLessons(ctx context.Context, tx pgx.Tx, previous []education.Lesson, course education.Course) error {
	retained := make([]string, 0, len(course.Lessons))
	for index, lesson := range course.Lessons {
		retained = append(retained, lesson.ID)
		if err := upsertDomainFields(ctx, tx, "lessons", "id", map[string]any{
			"id": lesson.ID, "course_id": course.ID, "title": lesson.Title,
			"summary": lesson.Summary, "duration_minutes": lesson.Duration,
			"video_url": lesson.VideoURL, "content": lesson.Content,
			"sort_order": index, "business_sort": index + 1,
		}); err != nil {
			return err
		}
	}
	oldIDs := make([]string, 0, len(previous))
	for _, lesson := range previous {
		oldIDs = append(oldIDs, lesson.ID)
	}
	if len(oldIDs) == len(retained) {
		same := true
		for index := range oldIDs {
			if oldIDs[index] != retained[index] {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	_, err := tx.Exec(ctx, `DELETE FROM lessons WHERE course_id=$1 AND NOT(id=ANY($2::text[]))`, course.ID, retained)
	return err
}

func orgCurriculumWriteError(err error) error {
	var databaseError *pgconn.PgError
	if !errors.As(err, &databaseError) {
		return err
	}
	switch databaseError.Code {
	case "23505":
		if databaseError.ConstraintName == "lessons_pkey" || strings.HasPrefix(databaseError.ConstraintName, "lessons_course") {
			return apperr.Conflict("课时标识或顺序与其他课程冲突，请刷新后重试")
		}
	case "23503":
		if databaseError.ConstraintName == "course_lesson_progress_lesson_id_course_id_fkey" {
			return apperr.Conflict("课时已有学习记录，不能直接删除；可归档课程")
		}
	}
	return err
}

func orgCourseMemberIDs(ctx context.Context, tx pgx.Tx, organizationID, courseID string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT u.id
 FROM users u JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id
 JOIN classes c ON c.organization_id=m.organization_id
 JOIN class_courses cc ON cc.class_id=c.id AND cc.course_id=$2
 WHERE u.organization_id=$1 AND u.status='active' AND u.deleted_at IS NULL
   AND m.status='active' AND m.role=u.role AND m.role IN ('teacher','student')
   AND (c.teacher_id=u.id OR EXISTS(
     SELECT 1 FROM org_member_classes mc
     WHERE mc.member_id=m.id AND mc.organization_id=m.organization_id AND mc.class_id=c.id
   ))
 ORDER BY u.id`, organizationID, courseID)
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

func setOrgCurriculumCommandTarget(ctx context.Context, tx pgx.Tx, kind, id, permission, operation string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('app.org_curriculum_command',$1,true),set_config('app.org_curriculum_target',$2,true),set_config('app.org_curriculum_permission',$3,true),set_config('app.org_curriculum_operation',$4,true)`, kind, id, permission, operation)
	return err
}

func writeOrgCommandTemplate(ctx context.Context, tx pgx.Tx, value education.OrgTemplate) error {
	tags := value.Tags
	if tags == nil {
		tags = []string{}
	}
	return upsertDomainFields(ctx, tx, "org_templates", "id", map[string]any{
		"id": value.ID, "organization_id": value.OrganizationID, "title": value.Title,
		"type": value.Type, "grade": value.Grade, "subject": value.Subject,
		"summary": value.Summary, "content": value.Content, "tags": tags,
		"status": value.Status, "usage_count": value.UsageCount, "created_by": value.CreatedBy,
		"created_at": value.CreatedAt, "updated_at": value.UpdatedAt,
	})
}

func orgCurriculumReceiptResult(ctx context.Context, tx pgx.Tx, actor identity.Actor, receipt *orgadmin.StoredOperation) (*education.CurriculumCommandResult, error) {
	if len(receipt.Result) > 0 && strings.TrimSpace(string(receipt.Result)) != "null" {
		var value education.CurriculumCommandResult
		if err := json.Unmarshal(receipt.Result, &value); err != nil {
			return nil, errors.New("institution original curriculum result is invalid")
		}
		if err := education.ValidateInstitutionCurriculumResult(value, actor.OrganizationID, receipt.RequestKey, receipt.Kind, receipt.ResourceID); err != nil {
			return nil, err
		}
		return &value, nil
	}
	value := &education.CurriculumCommandResult{
		RequestKey: receipt.RequestKey,
		Kind:       receipt.Kind,
		Legacy:     true,
	}
	switch receipt.Kind {
	case education.InstitutionCourseCreate:
		course, err := loadOrgCommandCourse(ctx, tx, actor.OrganizationID, receipt.ResourceID, false)
		if err != nil {
			var business *apperr.Error
			if errors.As(err, &business) && business.Status == 404 {
				return nil, apperr.Conflict("原课程创建已完成，但当前记录不可读")
			}
			return nil, err
		}
		value.Course = course
	case education.InstitutionTemplateCreate, education.InstitutionTemplateUse:
		template, err := loadOrgCommandTemplate(ctx, tx, actor.OrganizationID, receipt.ResourceID, false)
		if err != nil {
			var business *apperr.Error
			if errors.As(err, &business) && business.Status == 404 {
				return nil, apperr.Conflict("原模板操作已完成，但当前记录不可读")
			}
			return nil, err
		}
		if receipt.Kind == education.InstitutionTemplateUse && template.Status != "published" {
			return nil, apperr.Conflict("原模板使用已完成，但当前模板未发布")
		}
		value.Template = template
	default:
		return nil, apperr.Conflict("原课程或模板操作已完成，但原结果暂不可读")
	}
	if err := education.ValidateInstitutionCurriculumResult(*value, actor.OrganizationID, receipt.RequestKey, receipt.Kind, receipt.ResourceID); err != nil {
		return nil, err
	}
	return value, nil
}

func completeOrgCurriculumCommand(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, result *education.CurriculumCommandResult, digest string, now time.Time, patches []compatibilityPatch) ([]compatibilityPatch, error) {
	if result.RequestKey == "" {
		return patches, nil
	}
	var resourceID string
	switch result.Kind {
	case education.InstitutionCourseCreate, education.InstitutionCourseUpdate:
		resourceID = result.Course.ID
	case education.InstitutionTemplateCreate, education.InstitutionTemplateUpdate, education.InstitutionTemplateUse:
		resourceID = result.Template.ID
	default:
		return nil, errors.New("institution curriculum command result kind is invalid")
	}
	permission := education.CurriculumCommandPermission(result.Kind)
	var resource any
	if result.Course != nil {
		resource = result.Course
	} else {
		resource = result.Template
	}
	if err := syncOrgCommandMedia(ctx, tx, principal, "org_operation_results", principal.Actor.OrganizationID+":"+orgCommandSubject(principal.Actor)+":"+result.RequestKey, resource, permission, nil); err != nil {
		return nil, err
	}
	receipt, err := writeOrgCommandReceipt(ctx, tx, principal.Actor, result.RequestKey, result.Kind, digest, resourceID, "", 0, now, result)
	if err != nil {
		return nil, err
	}
	return append(patches, receipt), nil
}

func orgCourseSummary(value education.Course) map[string]any {
	return map[string]any{"title": value.Title, "status": value.Status, "lessonCount": value.LessonCount}
}

func orgTemplateSummary(value education.OrgTemplate) map[string]any {
	return map[string]any{"title": value.Title, "type": value.Type, "status": value.Status, "usageCount": value.UsageCount}
}
