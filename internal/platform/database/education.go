package database

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ education.Repository = (*StateStore)(nil)
var educationCourseRenames = map[string]string{"organization_id": "schoolId", "school_id": ""}
var educationLessonRenames = map[string]string{"sort_order": "", "business_sort": "sort"}
var educationSubmissionRenames = map[string]string{"comment": "feedback", "graded_at": "reviewedAt", "graded_by": "", "reviewed_by_label": "reviewedBy"}

func loadEducationCourses(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]education.Course, error) {
	values, err := queryDomainRows[education.Course](ctx, tx, `SELECT to_jsonb(source) FROM courses source WHERE `+where+` ORDER BY created_at DESC,id`, educationCourseRenames, args...)
	if err != nil {
		return nil, err
	}
	for i := range values {
		values[i].Lessons, err = queryDomainRows[education.Lesson](ctx, tx, `SELECT to_jsonb(source) FROM lessons source WHERE course_id=$1 ORDER BY sort_order,id`, educationLessonRenames, values[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return values, nil
}

func (s *StateStore) LoadPublicCourses(ctx context.Context, query education.CourseQuery) ([]education.Course, error) {
	var result []education.Course
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = loadEducationCourses(ctx, tx, `organization_id IS NULL AND status='published' AND ($1='' OR $1='all' OR grade=$1) AND ($2='' OR $2='all' OR category=$2) AND ($3='' OR strpos(lower(title||' '||summary||' '||teacher_name),$3)>0)`, query.Grade, query.Category, strings.ToLower(strings.TrimSpace(query.Query)))
		return err
	})
	if err != nil {
		return nil, err
	}
	for i := range result {
		result[i] = education.PublishedCourse(result[i], false)
	}
	switch query.Sort {
	case "popular":
		sort.SliceStable(result, func(i, j int) bool {
			if result[i].StudentCount != result[j].StudentCount {
				return result[i].StudentCount > result[j].StudentCount
			}
			return result[i].ID < result[j].ID
		})
	case "rating":
		sort.SliceStable(result, func(i, j int) bool {
			if result[i].Rating != result[j].Rating {
				return result[i].Rating > result[j].Rating
			}
			return result[i].ID < result[j].ID
		})
	}
	return result, nil
}

func (s *StateStore) LoadPublicCourse(ctx context.Context, id string) (*education.Course, error) {
	var result *education.Course
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		values, err := loadEducationCourses(ctx, tx, `id=$1 AND organization_id IS NULL AND status='published'`, id)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return apperr.NotFound("课程不存在")
		}
		value := education.PublishedCourse(values[0], true)
		result = &value
		return nil
	})
	return result, err
}

func (s *StateStore) LoadAdminCourses(ctx context.Context, actor identity.Actor) ([]education.Course, error) {
	var result []education.Course
	err := s.readPlatform(ctx, actor, "education", "courses.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = loadEducationCourses(ctx, tx, `true`)
		return err
	})
	return result, err
}

func (s *StateStore) readSchool(ctx context.Context, actor identity.Actor, permission string, fn func(pgx.Tx, identity.Organization, identity.OrgAdmin, *identity.OrgMember) error) error {
	if actor.OrganizationID == "" {
		return apperr.Forbidden("机构身份无效")
	}
	kind, subject := identity.PrincipalOrgAdmin, actor.AdminID
	if subject == "" {
		kind, subject = identity.PrincipalOrgUser, actor.UserID
	}
	if subject == "" {
		return apperr.Forbidden("机构身份无效")
	}
	return s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, kind, subject, actor.OrganizationID); err != nil {
			return err
		}
		organization, _, err := readIdentityOrganization(ctx, tx, actor.OrganizationID)
		if err != nil {
			return err
		}
		if organization.Status != identity.StatusActive {
			return apperr.Forbidden("机构不可用")
		}
		var principal identity.OrgAdmin
		var member *identity.OrgMember
		if kind == identity.PrincipalOrgAdmin {
			value, _, _, err := readIdentityOrgAdmin(ctx, tx, subject, actor.OrganizationID)
			if err != nil {
				return err
			}
			principal = *value
			if principal.Status != identity.StatusActive || !identity.OrgRoleCanManage(principal.Role) {
				return apperr.Forbidden("机构账号不可用")
			}
		} else {
			user, _, _, err := readIdentityUser(ctx, tx, subject)
			if err != nil {
				return err
			}
			member, _, err = readIdentityMember(ctx, tx, subject, actor.OrganizationID)
			if err != nil {
				return err
			}
			if user.Status != identity.StatusActive || user.DeletedAt != nil || user.Role != identity.RoleTeacher || user.OrganizationID != actor.OrganizationID || member.Role != identity.RoleTeacher || member.Status != identity.StatusActive {
				return apperr.Forbidden("教师身份不可用")
			}
			principal = identity.OrgAdmin{ID: user.ID, OrganizationID: actor.OrganizationID, Role: member.Role, DisplayName: user.Nickname, Username: user.Phone, Status: user.Status, CreatedAt: user.CreatedAt}
		}
		if permission != "" && !identity.HasOrgPermission(principal.Role, permission) {
			return apperr.Forbidden("当前机构角色无此数据权限")
		}
		if err := verifyMediaSession(ctx, tx, actor, kind); err != nil {
			return err
		}
		return fn(tx, *organization, principal, member)
	})
}

func (s *StateStore) LoadInstitution(ctx context.Context, actor identity.Actor, permission string) (*education.InstitutionState, error) {
	result := &education.InstitutionState{}
	err := s.readSchool(ctx, actor, permission, func(tx pgx.Tx, organization identity.Organization, principal identity.OrgAdmin, member *identity.OrgMember) error {
		result.Organization, result.Principal, result.Member = organization, principal, member
		teacher := member != nil
		classIDs, err := loadTeacherClassIDs(ctx, tx, actor.OrganizationID, member)
		if err != nil {
			return err
		}
		result.Classes, err = queryDomainRows[education.ClassGroup](ctx, tx, `SELECT to_jsonb(source)||jsonb_build_object('courseIds',COALESCE((SELECT jsonb_agg(cc.course_id ORDER BY cc.course_id) FROM class_courses cc WHERE cc.class_id=source.id),'[]'::jsonb)) FROM classes source WHERE organization_id=$1 AND (NOT $2 OR id=ANY($3::text[])) ORDER BY created_at,id`, nil, actor.OrganizationID, teacher, classIDs)
		if err != nil {
			return err
		}
		result.Courses, err = loadEducationCourses(ctx, tx, `(organization_id=$1 OR organization_id IS NULL AND status='published') AND (NOT $2 OR status='published' AND EXISTS(SELECT 1 FROM class_courses cc WHERE cc.course_id=source.id AND cc.class_id=ANY($3::text[])))`, actor.OrganizationID, teacher, classIDs)
		if err != nil {
			return err
		}
		result.Assignments, err = queryDomainRows[education.Assignment](ctx, tx, `SELECT to_jsonb(source) FROM assignments source WHERE organization_id=$1 AND (NOT $2 OR class_id=ANY($3::text[])) ORDER BY due_at,id`, nil, actor.OrganizationID, teacher, classIDs)
		if err != nil {
			return err
		}
		result.Submissions, err = queryDomainRows[education.AssignmentSubmission](ctx, tx, `SELECT to_jsonb(source) FROM submissions source WHERE organization_id=$1 AND (NOT $2 OR class_id=ANY($3::text[])) ORDER BY submitted_at DESC,id`, educationSubmissionRenames, actor.OrganizationID, teacher, classIDs)
		if err != nil {
			return err
		}
		result.Templates, err = queryDomainRows[education.OrgTemplate](ctx, tx, `SELECT to_jsonb(source) FROM org_templates source WHERE organization_id=$1 AND (NOT $2 OR status='published') ORDER BY updated_at DESC,id`, nil, actor.OrganizationID, teacher)
		if err != nil {
			return err
		}
		result.Exhibitions, err = queryDomainRows[education.OrgExhibition](ctx, tx, `SELECT to_jsonb(source) FROM org_exhibitions source WHERE organization_id=$1 ORDER BY sort,start_at DESC,id`, nil, actor.OrganizationID)
		if err != nil {
			return err
		}
		if teacher {
			rows, err := tx.Query(ctx, `SELECT w.id,w.cover_url FROM works w JOIN users u ON u.id=w.owner_id JOIN org_members m ON m.user_id=u.id AND m.organization_id=$1
 WHERE u.organization_id=$1 AND u.status='active' AND m.status='active' AND u.role=m.role AND w.deleted_at IS NULL AND
 (u.id=$2 OR m.role='student' AND EXISTS(SELECT 1 FROM org_member_classes mc WHERE mc.member_id=m.id AND mc.organization_id=$1 AND mc.class_id=ANY($3::text[])))`, actor.OrganizationID, principal.ID, classIDs)
			if err != nil {
				return err
			}
			visible := map[string]string{}
			for rows.Next() {
				var id, cover string
				if err := rows.Scan(&id, &cover); err != nil {
					rows.Close()
					return err
				}
				visible[id] = cover
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			filtered := make([]education.OrgExhibition, 0, len(result.Exhibitions))
			for _, item := range result.Exhibitions {
				ids := []string{}
				for _, id := range item.WorkIDs {
					if _, ok := visible[id]; ok {
						ids = append(ids, id)
					}
				}
				if len(ids) == 0 {
					continue
				}
				item.WorkIDs = ids
				item.CoverURL = visible[ids[0]]
				filtered = append(filtered, item)
			}
			result.Exhibitions = filtered
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Forbidden("机构身份不可用")
	}
	return result, err
}

func (s *StateStore) readLearning(ctx context.Context, userID string, requireStudent bool, fn func(pgx.Tx, identity.User, *identity.OrgMember) error) error {
	return s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, userID, ""); err != nil {
			return err
		}
		user, _, _, err := readIdentityUser(ctx, tx, userID)
		if err != nil {
			return err
		}
		if user.Status != identity.StatusActive || user.DeletedAt != nil {
			return apperr.Unauthorized("用户不可用")
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, userID, user.OrganizationID); err != nil {
			return err
		}
		var member *identity.OrgMember
		if user.OrganizationID != "" && user.Role == identity.RoleStudent {
			organization, _, err := readIdentityOrganization(ctx, tx, user.OrganizationID)
			if err != nil {
				return err
			}
			if organization.Status == identity.StatusActive {
				value, _, err := readIdentityMember(ctx, tx, userID, user.OrganizationID)
				if err == nil && value.Role == identity.RoleStudent && value.Status == identity.StatusActive {
					member = value
				} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
			}
		}
		if requireStudent && member == nil {
			return apperr.Forbidden("当前账号没有有效的机构学生身份")
		}
		return fn(tx, *user, member)
	})
}

func loadLearningCourses(ctx context.Context, tx pgx.Tx, user identity.User, member *identity.OrgMember, courseID string) ([]education.StudentCourse, error) {
	classIDs := []string{}
	if member != nil {
		classIDs = member.ClassIDs
	}
	values, err := loadEducationCourses(ctx, tx, `status='published' AND ($1='' OR id=$1) AND (organization_id IS NULL OR organization_id=$2 AND EXISTS(SELECT 1 FROM class_courses cc WHERE cc.course_id=source.id AND cc.class_id=ANY($3::text[])))`, courseID, user.OrganizationID, classIDs)
	if err != nil {
		return nil, err
	}
	result := make([]education.StudentCourse, 0, len(values))
	for _, course := range values {
		rows, err := tx.Query(ctx, `SELECT lesson_id,completed_at FROM course_lesson_progress WHERE user_id=$1 AND course_id=$2`, user.ID, course.ID)
		if err != nil {
			return nil, err
		}
		completed := map[string]time.Time{}
		for rows.Next() {
			var id string
			var at time.Time
			if err := rows.Scan(&id, &at); err != nil {
				rows.Close()
				return nil, err
			}
			completed[id] = at.UTC()
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		rows, err = tx.Query(ctx, `SELECT name FROM classes WHERE organization_id=$1 AND id=ANY($2::text[]) AND EXISTS(SELECT 1 FROM class_courses cc WHERE cc.class_id=classes.id AND cc.course_id=$3) ORDER BY name,id`, user.OrganizationID, classIDs, course.ID)
		if err != nil {
			return nil, err
		}
		names := []string{}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				return nil, err
			}
			names = append(names, name)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		result = append(result, education.StudentCourse{Course: course, Progress: education.CourseProgress(course, completed), Assigned: len(names) > 0, ClassNames: names})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Assigned != result[j].Assigned {
			return result[i].Assigned
		}
		if !result[i].Course.CreatedAt.Equal(result[j].Course.CreatedAt) {
			return result[i].Course.CreatedAt.After(result[j].Course.CreatedAt)
		}
		return result[i].Course.ID < result[j].Course.ID
	})
	return result, nil
}

func (s *StateStore) LoadStudentCourses(ctx context.Context, userID string) ([]education.StudentCourse, error) {
	var result []education.StudentCourse
	err := s.readLearning(ctx, userID, true, func(tx pgx.Tx, user identity.User, member *identity.OrgMember) error {
		var err error
		result, err = loadLearningCourses(ctx, tx, user, member, "")
		if err != nil {
			return err
		}
		for i := range result {
			result[i].Course = education.PublishedCourse(result[i].Course, false)
		}
		return nil
	})
	return result, err
}

func (s *StateStore) LoadStudentAssignments(ctx context.Context, userID string) ([]education.StudentAssignment, error) {
	result := make([]education.StudentAssignment, 0)
	err := s.readLearning(ctx, userID, false, func(tx pgx.Tx, user identity.User, member *identity.OrgMember) error {
		if member == nil {
			return nil
		}
		assignments, err := queryDomainRows[education.Assignment](ctx, tx, `SELECT to_jsonb(source) FROM assignments source WHERE organization_id=$1 AND class_id=ANY($2::text[]) AND status<>'draft' ORDER BY created_at DESC,id`, nil, user.OrganizationID, member.ClassIDs)
		if err != nil {
			return err
		}
		for _, assignment := range assignments {
			value := education.StudentAssignment{Assignment: assignment}
			if err := tx.QueryRow(ctx, `SELECT name FROM classes WHERE id=$1 AND organization_id=$2`, assignment.ClassID, user.OrganizationID).Scan(&value.ClassName); err != nil {
				return err
			}
			if assignment.CourseID != "" {
				err := tx.QueryRow(ctx, `SELECT title FROM courses WHERE id=$1 AND (organization_id=$2 OR organization_id IS NULL)`, assignment.CourseID, user.OrganizationID).Scan(&value.CourseTitle)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
			}
			rows, err := queryDomainRows[education.AssignmentSubmission](ctx, tx, `SELECT to_jsonb(source) FROM submissions source WHERE assignment_id=$1 AND student_id=$2 AND organization_id=$3 AND class_id=$4`, educationSubmissionRenames, assignment.ID, userID, user.OrganizationID, assignment.ClassID)
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				item := rows[0]
				value.Submission = &item
			}
			result = append(result, value)
		}
		return nil
	})
	return result, err
}

func (s *StateStore) LoadLearningCourse(ctx context.Context, userID, courseID string) (*education.StudentCourse, error) {
	var result *education.StudentCourse
	err := s.readLearning(ctx, userID, false, func(tx pgx.Tx, user identity.User, member *identity.OrgMember) error {
		values, err := loadLearningCourses(ctx, tx, user, member, courseID)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return apperr.NotFound("课程不存在或当前账号无学习权限")
		}
		value := values[0]
		value.Course = education.PublishedCourse(value.Course, true)
		result = &value
		return nil
	})
	return result, err
}

func (s *StateStore) LoadProgress(ctx context.Context, userID, courseID string) (*education.LearningProgress, error) {
	value, err := s.LoadLearningCourse(ctx, userID, courseID)
	if err != nil {
		return nil, err
	}
	return &value.Progress, nil
}

func (s *StateStore) LoadConsultations(ctx context.Context, actor identity.Actor) ([]education.Consultation, error) {
	var result []education.Consultation
	err := s.readPlatform(ctx, actor, "education", "users.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[education.Consultation](ctx, tx, `SELECT to_jsonb(source) FROM consultations source ORDER BY created_at DESC,id`, nil)
		return err
	})
	return result, err
}
