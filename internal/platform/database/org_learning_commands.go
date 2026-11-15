package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func authorizeLearningCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, requireStudent bool) (*identity.User, *identity.OrgMember, error) {
	if actor.UserID == "" || actor.AdminID != "" {
		return nil, nil, apperr.Unauthorized("需要当前用户登录")
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, actor.UserID, ""); err != nil {
		return nil, nil, err
	}
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR SHARE`, actor.UserID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperr.Unauthorized("用户不存在或已失效")
	} else if err != nil {
		return nil, nil, err
	}
	user, _, _, err := readIdentityUser(ctx, tx, actor.UserID)
	if err != nil {
		return nil, nil, err
	}
	if user.Status != identity.StatusActive || user.DeletedAt != nil {
		return nil, nil, apperr.Unauthorized("用户不可用")
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, user.ID, user.OrganizationID); err != nil {
		return nil, nil, err
	}
	if actor.OrganizationID != "" && actor.OrganizationID != user.OrganizationID {
		return nil, nil, apperr.Forbidden("当前用户机构不一致")
	}
	if actor.TokenID != "" {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_jti',$1,true)`, actor.TokenID); err != nil {
			return nil, nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM sessions WHERE principal_kind='user' AND user_id=$1 AND access_jti=$2 FOR SHARE`, user.ID, actor.TokenID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, apperr.Unauthorized("用户会话未登记或已失效")
		} else if err != nil {
			return nil, nil, err
		}
	}
	if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
		return nil, nil, err
	}
	var member *identity.OrgMember
	if user.OrganizationID != "" && user.Role == identity.RoleStudent {
		if err := tx.QueryRow(ctx, `SELECT id FROM organizations WHERE id=$1 FOR SHARE`, user.OrganizationID).Scan(&id); err != nil {
			return nil, nil, err
		}
		organization, _, err := readIdentityOrganization(ctx, tx, user.OrganizationID)
		if err != nil {
			return nil, nil, err
		}
		if organization.Status == identity.StatusActive {
			if err := tx.QueryRow(ctx, `SELECT id FROM org_members WHERE user_id=$1 AND organization_id=$2 FOR SHARE`, user.ID, user.OrganizationID).Scan(&id); err == nil {
				value, _, err := readIdentityMember(ctx, tx, user.ID, user.OrganizationID)
				if err != nil {
					return nil, nil, err
				}
				if value.Role == identity.RoleStudent && value.Status == identity.StatusActive {
					member = value
				}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, err
			}
		}
	}
	if requireStudent && member == nil {
		return nil, nil, apperr.Forbidden("当前账号没有有效的机构学生身份")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.org_command','1',true),set_config('app.org_command_subject',$1,true)`, user.ID); err != nil {
		return nil, nil, err
	}
	return user, member, nil
}

func loadLearningCommandCourse(ctx context.Context, tx pgx.Tx, user identity.User, member *identity.OrgMember, courseID string) (*education.Course, error) {
	classes := []string{}
	if member != nil {
		classes = member.ClassIDs
	}
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM courses WHERE id=$1 AND status='published' AND (organization_id IS NULL OR organization_id=$2 AND EXISTS(SELECT 1 FROM class_courses cc JOIN classes c ON c.id=cc.class_id AND c.organization_id=$2 WHERE cc.course_id=courses.id AND c.id=ANY($3::text[]))) FOR SHARE`, courseID, user.OrganizationID, classes).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("课程不存在")
	} else if err != nil {
		return nil, err
	}
	values, err := loadEducationCourses(ctx, tx, `id=$1`, id)
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, apperr.NotFound("课程不存在")
	}
	return &values[0], nil
}

func loadLearningCommandProgress(ctx context.Context, tx pgx.Tx, userID, courseID string) (map[string]time.Time, error) {
	values, err := queryDomainRows[struct {
		LessonID    string    `json:"lessonId"`
		CompletedAt time.Time `json:"completedAt"`
	}](ctx, tx, `SELECT to_jsonb(p) FROM course_lesson_progress p WHERE user_id=$1 AND course_id=$2`, nil, userID, courseID)
	if err != nil {
		return nil, err
	}
	result := map[string]time.Time{}
	for _, value := range values {
		result[value.LessonID] = value.CompletedAt
	}
	return result, nil
}

func (s *StateStore) SetLessonCompletion(ctx context.Context, actor identity.Actor, courseID, lessonID string, completed bool) (*education.LearningProgress, error) {
	if strings.TrimSpace(lessonID) == "" {
		return nil, apperr.BadRequest("请选择有效课时")
	}
	var result *education.LearningProgress
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		user, member, err := authorizeLearningCommand(ctx, tx, actor, false)
		if err != nil {
			return nil, err
		}
		course, err := loadLearningCommandCourse(ctx, tx, *user, member, courseID)
		if err != nil {
			return nil, err
		}
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM lessons WHERE id=$1 AND course_id=$2 FOR SHARE`, lessonID, courseID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("课时不存在")
		} else if err != nil {
			return nil, err
		}
		progress, err := loadLearningCommandProgress(ctx, tx, user.ID, courseID)
		if err != nil {
			return nil, err
		}
		_, existing := progress[lessonID]
		if completed == existing {
			value := education.CourseProgress(*course, progress)
			result = &value
			return nil, nil
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		if completed {
			times, err := json.Marshal(timestampsFromFields(map[string]any{"completed_at": now}))
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO course_lesson_progress(user_id,course_id,lesson_id,completed_at,source_timestamps) VALUES($1,$2,$3,$4,$5::jsonb)`, user.ID, courseID, lessonID, now, string(times)); err != nil {
				return nil, err
			}
			progress[lessonID] = now
			actor.DisplayName, actor.OrganizationID = user.Nickname, user.OrganizationID
			audit, err := orgCommandAudit(ctx, tx, actor, "education.lesson.complete", "lesson", lessonID, "完成课程《"+course.Title+"》课时", nil, nil, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, audit)
		} else {
			if _, err := tx.Exec(ctx, `DELETE FROM course_lesson_progress WHERE user_id=$1 AND course_id=$2 AND lesson_id=$3`, user.ID, courseID, lessonID); err != nil {
				return nil, err
			}
			delete(progress, lessonID)
		}
		all, err := loadLearningUserProgress(ctx, tx, user.ID)
		if err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"courseLessonProgress", user.ID}, Value: all, CreateParent: true})
		value := education.CourseProgress(*course, progress)
		result = &value
		return patches, nil
	})
	return result, err
}

func loadLearningUserProgress(ctx context.Context, tx pgx.Tx, userID string) (map[string]map[string]time.Time, error) {
	rows, err := queryDomainRows[struct {
		CourseID    string    `json:"courseId"`
		LessonID    string    `json:"lessonId"`
		CompletedAt time.Time `json:"completedAt"`
	}](ctx, tx, `SELECT to_jsonb(p) FROM course_lesson_progress p WHERE user_id=$1`, nil, userID)
	if err != nil {
		return nil, err
	}
	result := map[string]map[string]time.Time{}
	for _, row := range rows {
		if result[row.CourseID] == nil {
			result[row.CourseID] = map[string]time.Time{}
		}
		result[row.CourseID][row.LessonID] = row.CompletedAt
	}
	return result, nil
}

func (s *StateStore) SubmitInstitutionAssignment(ctx context.Context, actor identity.Actor, assignmentID string, input education.SubmissionInput) (*education.AssignmentSubmission, error) {
	var result *education.AssignmentSubmission
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		user, member, err := authorizeLearningCommand(ctx, tx, actor, true)
		if err != nil {
			return nil, err
		}
		assignment, err := loadOrgCommandAssignment(ctx, tx, user.OrganizationID, assignmentID, true)
		if err != nil {
			return nil, err
		}
		class, err := loadOrgCommandClass(ctx, tx, user.OrganizationID, assignment.ClassID, true)
		if err != nil {
			return nil, err
		}
		belongs := false
		for _, id := range member.ClassIDs {
			belongs = belongs || id == class.ID
		}
		if !belongs {
			return nil, apperr.Forbidden("你不属于该作业所在班级")
		}
		if assignment.Status != "active" {
			return nil, apperr.Conflict("该作业已关闭或尚未发布，不能提交")
		}
		workID := strings.TrimSpace(input.WorkID)
		if workID != "" {
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM works WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL FOR SHARE`, workID, user.ID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.BadRequest("只能提交自己的作品")
			} else if err != nil {
				return nil, err
			}
		}
		var current *education.AssignmentSubmission
		var submissionID string
		if err := tx.QueryRow(ctx, `SELECT id FROM submissions WHERE assignment_id=$1 AND student_id=$2 FOR UPDATE`, assignmentID, user.ID).Scan(&submissionID); err == nil {
			current, err = loadOrgCommandSubmission(ctx, tx, user.OrganizationID, submissionID, false)
			if err != nil {
				return nil, err
			}
			if current.ClassID != class.ID {
				return nil, apperr.Conflict("已有提交归属不一致，请联系老师核对")
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		value, changed, err := education.PrepareSubmission(current, input, now)
		if errors.Is(err, education.ErrSubmissionConflict) {
			return nil, apperr.Conflict(err.Error())
		} else if err != nil {
			return nil, apperr.BadRequest(err.Error())
		}
		if !changed {
			result = &value
			return nil, nil
		}
		if current == nil {
			value.ID = idgen.New("sub")
		}
		value.AssignmentID, value.ClassID, value.OrganizationID = assignment.ID, class.ID, user.OrganizationID
		value.StudentID, value.StudentName = user.ID, user.Nickname
		if err := writeInstitutionSubmission(ctx, tx, value); err != nil {
			return nil, err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM submissions WHERE assignment_id=$1 AND organization_id=$2 AND class_id=$3`, assignment.ID, user.OrganizationID, class.ID).Scan(&count); err != nil {
			return nil, err
		}
		assignment.SubmittedCount = count
		if _, err := tx.Exec(ctx, `UPDATE assignments SET submitted_count=$2 WHERE id=$1 AND organization_id=$3`, assignment.ID, count, user.OrganizationID); err != nil {
			return nil, err
		}
		actor.DisplayName, actor.OrganizationID = user.Nickname, user.OrganizationID
		audit, err := orgCommandAudit(ctx, tx, actor, "org.assignment.submit", "assignment", assignment.ID, "提交作业 "+assignment.Title, nil, nil, now)
		if err != nil {
			return nil, err
		}
		result = &value
		return []compatibilityPatch{{Path: []string{"assignmentSubmissions", value.ID}, Value: &value, CreateParent: true}, {Path: []string{"assignments", assignment.ID}, Value: assignment, CreateParent: true}, audit}, nil
	})
	return result, err
}
