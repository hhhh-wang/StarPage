package app

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type CourseFilter struct {
	Grade    string
	Category string
	Query    string
	Sort     string
}

type CourseLearningProgress = education.LearningProgress

type OrgMemberView struct {
	Member identity.OrgMember `json:"member"`
	User   identity.User      `json:"user"`
}

type CreateOrgMemberInput = identity.OrgMemberInput

type UpdateOrgGuardianInput = identity.OrgGuardianInput

type CreateClassInput = education.InstitutionClassInput

type CreateAssignmentInput = education.InstitutionAssignmentInput

type UpdateOrgSettingsInput = identity.OrgSettingsInput

type OrgDashboard = orgadmin.Overview

type OrgProfile struct {
	Admin        identity.OrgAdmin     `json:"admin"`
	Organization identity.Organization `json:"organization"`
	Permissions  []string              `json:"permissions"`
}

func (s *Service) teacherClassIDsLocked(actor identity.Actor) map[string]bool {
	if actor.Role != identity.RoleTeacher || actor.UserID == "" {
		return nil
	}
	classes := map[string]bool{}
	for _, member := range s.orgMembers {
		if member != nil && member.OrganizationID == actor.OrganizationID && member.UserID == actor.UserID && member.Role == identity.RoleTeacher && member.Status == identity.StatusActive {
			for _, classID := range member.ClassIDs {
				if class := s.classes[classID]; class != nil && class.OrganizationID == actor.OrganizationID {
					classes[classID] = true
				}
			}
		}
	}
	for _, class := range s.classes {
		if class != nil && class.OrganizationID == actor.OrganizationID && class.TeacherID == actor.UserID {
			classes[class.ID] = true
		}
	}
	return classes
}

func (s *Service) orgVisibleUserIDsLocked(actor identity.Actor) map[string]bool {
	classes := s.teacherClassIDsLocked(actor)
	if classes == nil {
		return nil
	}
	users := map[string]bool{actor.UserID: true}
	for _, member := range s.orgMembers {
		if member == nil || member.OrganizationID != actor.OrganizationID || member.Status != identity.StatusActive {
			continue
		}
		for _, classID := range member.ClassIDs {
			if classes[classID] {
				users[member.UserID] = true
				break
			}
		}
	}
	return users
}

func (s *Service) OrgProfile(actor identity.Actor) (*OrgProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构账号不存在")
	}
	subject := actor.AdminID
	if subject == "" {
		subject = actor.UserID
	}
	orgAdmin, _, principalErr := s.resolveOrgPrincipalLocked(subject, actor.OrganizationID)
	if principalErr != nil {
		return nil, principalErr
	}
	permissions := identity.OrgPermissions(orgAdmin.Role)
	return &OrgProfile{
		Admin:        orgAdmin,
		Organization: copyValue(*organization),
		Permissions:  permissions,
	}, nil
}

func (s *Service) Courses(filter CourseFilter) []education.Course {
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.Course, 0)
	for _, course := range s.courses {
		if course.Status != "published" || course.SchoolID != "" {
			continue
		}
		if filter.Grade != "" && filter.Grade != "all" && course.Grade != filter.Grade {
			continue
		}
		if filter.Category != "" && filter.Category != "all" && course.Category != filter.Category {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(course.Title+" "+course.Summary+" "+course.TeacherName), query) {
			continue
		}
		result = append(result, education.PublishedCourse(*course, false))
	}
	switch filter.Sort {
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
	default:
		sort.SliceStable(result, func(i, j int) bool {
			if !result[i].CreatedAt.Equal(result[j].CreatedAt) {
				return result[i].CreatedAt.After(result[j].CreatedAt)
			}
			return result[i].ID < result[j].ID
		})
	}
	return result
}

func (s *Service) Course(courseID string) (*education.Course, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	course := s.courses[courseID]
	if course == nil || course.Status != "published" || course.SchoolID != "" {
		return nil, apperr.NotFound("课程不存在")
	}
	result := education.PublishedCourse(*course, true)
	return &result, nil
}

func (s *Service) CourseProgress(userID, courseID string) (*CourseLearningProgress, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if user := s.users[userID]; user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("请先登录")
	}
	course := s.courses[courseID]
	if !s.canLearnCourseLocked(userID, course) {
		return nil, apperr.NotFound("课程不存在")
	}
	return s.courseProgressLocked(userID, course), nil
}

func (s *Service) CompleteCourseLesson(userID, courseID, lessonID string) (*CourseLearningProgress, error) {
	return s.setCourseLessonCompletion(userID, courseID, lessonID, true)
}

func (s *Service) UncompleteCourseLesson(userID, courseID, lessonID string) (*CourseLearningProgress, error) {
	return s.setCourseLessonCompletion(userID, courseID, lessonID, false)
}

func (s *Service) setCourseLessonCompletion(userID, courseID, lessonID string, completed bool) (*CourseLearningProgress, error) {
	if strings.TrimSpace(lessonID) == "" {
		return nil, apperr.BadRequest("请选择有效课时")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("请先登录")
	}
	course := s.courses[courseID]
	if !s.canLearnCourseLocked(userID, course) {
		return nil, apperr.NotFound("课程不存在")
	}
	found := false
	for _, lesson := range course.Lessons {
		if lesson.ID == lessonID {
			found = true
			break
		}
	}
	if !found {
		return nil, apperr.NotFound("课时不存在")
	}
	if s.courseLessonProgress == nil {
		s.courseLessonProgress = map[string]map[string]map[string]time.Time{}
	}
	if s.courseLessonProgress[userID] == nil {
		s.courseLessonProgress[userID] = map[string]map[string]time.Time{}
	}
	if s.courseLessonProgress[userID][courseID] == nil {
		s.courseLessonProgress[userID][courseID] = map[string]time.Time{}
	}
	if completed {
		if _, exists := s.courseLessonProgress[userID][courseID][lessonID]; !exists {
			s.courseLessonProgress[userID][courseID][lessonID] = time.Now().UTC()
			s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "education.lesson.complete", "lesson", lessonID, "完成课程《"+course.Title+"》课时")
		}
	} else {
		delete(s.courseLessonProgress[userID][courseID], lessonID)
	}
	s.markDirtyLocked()
	return s.courseProgressLocked(userID, course), nil
}

func (s *Service) courseProgressLocked(userID string, course *education.Course) *CourseLearningProgress {
	progress := education.CourseProgress(*course, s.courseLessonProgress[userID][course.ID])
	return &progress
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func (s *Service) OrgMembers(actor identity.Actor, role, query string) []OrgMemberView {
	query = strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]OrgMemberView, 0)
	actor, err := s.orgActorLocked(actor, "members.read")
	if err != nil {
		return result
	}
	visibleUsers := s.orgVisibleUserIDsLocked(actor)
	for _, member := range s.orgMembers {
		if member == nil || member.OrganizationID != actor.OrganizationID {
			continue
		}
		if visibleUsers != nil && !visibleUsers[member.UserID] {
			continue
		}
		if role != "" && role != "all" && member.Role != role {
			continue
		}
		user := s.users[member.UserID]
		if user == nil || user.OrganizationID != actor.OrganizationID || user.Role != member.Role {
			continue
		}
		if actor.Role == identity.RoleTeacher && (member.Status != identity.StatusActive || user.Status != identity.StatusActive) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(user.Nickname+" "+user.Phone), query) {
			continue
		}
		result = append(result, OrgMemberView{Member: copyValue(*member), User: copyValue(*user)})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Member.CreatedAt.After(result[j].Member.CreatedAt) })
	return result
}

func (s *Service) CreateOrgMember(actor identity.Actor, input CreateOrgMemberInput) (*OrgMemberView, error) {
	s.mu.RLock()
	_, permissionErr := s.orgActorLocked(actor, "members.write")
	s.mu.RUnlock()
	if permissionErr != nil {
		return nil, permissionErr
	}
	input, err := identity.NormalizeOrgMemberInput(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digestInput := input
	digestInput.Password = ""
	digest, err := orgInputDigest(digestInput)
	if err != nil {
		return nil, err
	}
	passwordHash, err := identity.HashPassword(input.Password)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "members.write")
	if err != nil {
		return nil, err
	}
	if operation, operationErr := s.orgOperationLocked(actor, input.RequestKey, "member.create", digest); operationErr != nil {
		return nil, operationErr
	} else if operation != nil {
		member := s.orgMembers[operation.ResourceID]
		if member == nil || member.OrganizationID != actor.OrganizationID || s.users[member.UserID] == nil || s.users[member.UserID].OrganizationID != actor.OrganizationID {
			return nil, apperr.Conflict("原操作已完成，但成员记录不可读，请联系机构管理员核对")
		}
		return &OrgMemberView{Member: copyValue(*member), User: copyValue(*s.users[member.UserID])}, nil
	}
	for _, classID := range input.ClassIDs {
		class := s.classes[classID]
		if class == nil || class.OrganizationID != actor.OrganizationID {
			return nil, apperr.BadRequest("班级不存在或不属于当前机构")
		}
	}
	for _, user := range s.users {
		if user != nil && user.Phone == input.Phone {
			return nil, apperr.Conflict("手机号已存在")
		}
	}
	now := time.Now().UTC()
	user := &identity.User{
		ID:                       idgen.New("usr"),
		Phone:                    input.Phone,
		Nickname:                 input.Name,
		Role:                     input.Role,
		Status:                   identity.StatusActive,
		OrganizationID:           actor.OrganizationID,
		AgreementVersion:         identity.AgreementVersion,
		AgreementAcceptedAt:      &now,
		CreatedAt:                now,
		UpdatedAt:                now,
		PasswordChangeRequired:   true,
		PreferredContentLanguage: "zh-CN",
	}
	s.users[user.ID] = user
	s.userCredentials[user.ID] = credential{Hash: passwordHash}
	s.accountLocked(user.ID)
	member := &identity.OrgMember{
		ID:               idgen.New("mem"),
		OrganizationID:   actor.OrganizationID,
		UserID:           user.ID,
		Role:             input.Role,
		Status:           identity.StatusActive,
		ClassIDs:         append([]string(nil), input.ClassIDs...),
		Title:            input.Title,
		GuardianName:     input.GuardianName,
		GuardianPhone:    input.GuardianPhone,
		GuardianRelation: input.GuardianRelation,
		CreatedAt:        now,
	}
	s.orgMembers[member.ID] = member
	s.refreshOrgClassCountsLocked(actor.OrganizationID)
	s.auditLocked(actor, "org.member.create", "member", user.ID, "新增机构成员 "+user.Nickname)
	s.markDirtyLocked()
	s.recordOrgOperationLocked(actor, input.RequestKey, "member.create", digest, member.ID, user.ID, 0)
	result := OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}
	return &result, nil
}

func (s *Service) ImportOrgMembers(actor identity.Actor, inputs []CreateOrgMemberInput) ([]OrgMemberView, []string) {
	success := make([]OrgMemberView, 0)
	failures := make([]string, 0)
	if len(inputs) == 0 || len(inputs) > 100 {
		return success, []string{"批量导入需为 1–100 行"}
	}
	for index, input := range inputs {
		member, err := s.CreateOrgMember(actor, input)
		if err != nil {
			failures = append(failures, fmt.Sprintf("第 %d 行：%s", index+1, err.Error()))
			continue
		}
		success = append(success, *member)
	}
	return success, failures
}

func (s *Service) UpdateOrgMemberStatus(actor identity.Actor, memberID, status string) (*OrgMemberView, error) {
	return s.SetOrgMemberStatus(actor, memberID, status, "")
}

func (s *Service) SetOrgMemberStatus(actor identity.Actor, memberID, status, expectedStatus string) (*OrgMemberView, error) {
	if status != identity.StatusActive && status != identity.StatusDisabled {
		return nil, apperr.BadRequest("成员状态无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "members.write")
	if err != nil {
		return nil, err
	}
	member := s.orgMembers[memberID]
	if member == nil || member.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("机构成员不存在")
	}
	user := s.users[member.UserID]
	if user == nil || user.OrganizationID != actor.OrganizationID || user.Role != member.Role {
		return nil, apperr.NotFound("成员账号不存在或归属不一致")
	}
	if user.Status == "deleted" {
		return nil, apperr.Conflict("已注销账号不能恢复或停用")
	}
	if expectedStatus != "" && member.Status != expectedStatus && !(member.Status == status && user.Status == status) {
		return nil, apperr.Conflict("成员状态已变化，请重新读取核对")
	}
	if member.Status == status && user.Status == status {
		return &OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}, nil
	}
	member.Status, user.Status = status, status
	user.UpdatedAt = time.Now().UTC()
	for _, record := range s.sessionsByID {
		if record.UserID == user.ID && record.RevokedAt == nil {
			record.RevokedAt = timePtr(user.UpdatedAt)
			s.revokedTokens[record.AccessJTI] = record.ExpiresAt
			s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
		}
	}
	s.refreshOrgClassCountsLocked(actor.OrganizationID)
	s.auditLocked(actor, "org.member.status", "member", memberID, "调整成员状态为 "+status)
	s.markDirtyLocked()
	return &OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}, nil
}

func (s *Service) UpdateOrgMemberGuardian(actor identity.Actor, memberID string, input UpdateOrgGuardianInput) (*OrgMemberView, error) {
	input, err := identity.NormalizeOrgGuardianInput(input, true)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "members.write")
	if err != nil {
		return nil, err
	}
	member := s.orgMembers[memberID]
	if member == nil || member.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("机构成员不存在")
	}
	if member.Role != identity.RoleStudent {
		return nil, apperr.BadRequest("仅学生成员可维护家长信息")
	}
	user := s.users[member.UserID]
	if user == nil || user.OrganizationID != actor.OrganizationID || user.Role != identity.RoleStudent {
		return nil, apperr.NotFound("成员账号不存在")
	}
	if original := input.ExpectedGuardian; original != nil && (member.GuardianName != original.GuardianName || member.GuardianPhone != original.GuardianPhone || member.GuardianRelation != original.GuardianRelation) {
		return nil, apperr.Conflict("监护资料已被修改，请重新读取后核对")
	}
	before := map[string]any{"guardianName": member.GuardianName, "guardianPhone": member.GuardianPhone, "guardianRelation": member.GuardianRelation}
	member.GuardianName = input.GuardianName
	member.GuardianPhone = input.GuardianPhone
	member.GuardianRelation = input.GuardianRelation
	s.auditChangeLocked(actor, "org.member.guardian", "member", memberID, "更新学生家长信息",
		before, map[string]any{"guardianName": member.GuardianName, "guardianPhone": member.GuardianPhone, "guardianRelation": member.GuardianRelation})
	s.markDirtyLocked()
	return &OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}, nil
}

func (s *Service) OrgClasses(actor identity.Actor) []education.ClassGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.ClassGroup, 0)
	actor, err := s.orgActorLocked(actor, "classes.read")
	if err != nil {
		return result
	}
	teacherClasses := s.teacherClassIDsLocked(actor)
	for _, class := range s.classes {
		if class != nil && class.OrganizationID == actor.OrganizationID {
			if teacherClasses != nil && !teacherClasses[class.ID] {
				continue
			}
			view := copyValue(*class)
			view.StudentCount = s.orgClassStudentCountLocked(actor.OrganizationID, class.ID)
			result = append(result, view)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) CreateOrgClass(actor identity.Actor, input CreateClassInput) (*education.ClassGroup, error) {
	input, err := education.NormalizeInstitutionClass(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgInputDigest(input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "classes.write")
	if err != nil {
		return nil, err
	}
	if operation, operationErr := s.orgOperationLocked(actor, input.RequestKey, "class.create", digest); operationErr != nil {
		return nil, operationErr
	} else if operation != nil {
		class := s.classes[operation.ResourceID]
		if class == nil || class.OrganizationID != actor.OrganizationID {
			return nil, apperr.Conflict("原班级创建已完成，但当前记录不可读")
		}
		result := copyValue(*class)
		return &result, nil
	}
	teacherName := ""
	if input.TeacherID != "" {
		member := s.orgMemberLocked(actor.OrganizationID, input.TeacherID)
		user := s.users[input.TeacherID]
		if member == nil || member.Role != identity.RoleTeacher || member.Status != identity.StatusActive || user == nil || user.OrganizationID != actor.OrganizationID || user.Role != identity.RoleTeacher || user.Status != identity.StatusActive {
			return nil, apperr.BadRequest("班级教师必须是当前机构的有效教师")
		}
		teacherName = user.Nickname
	}
	for _, id := range input.CourseIDs {
		course := s.courses[id]
		if course == nil || course.Status != "published" || course.SchoolID != "" && course.SchoolID != actor.OrganizationID {
			return nil, apperr.BadRequest("分配课程必须是已发布的公共课程或当前机构课程")
		}
	}
	class := &education.ClassGroup{
		ID:             idgen.New("cls"),
		OrganizationID: actor.OrganizationID,
		Name:           strings.TrimSpace(input.Name),
		Grade:          strings.TrimSpace(input.Grade),
		TeacherID:      input.TeacherID,
		TeacherName:    teacherName,
		CourseIDs:      append([]string{}, input.CourseIDs...),
		CreatedAt:      time.Now().UTC(),
	}
	s.classes[class.ID] = class
	s.auditLocked(actor, "org.class.create", "class", class.ID, "创建班级 "+class.Name)
	s.recordOrgOperationLocked(actor, input.RequestKey, "class.create", digest, class.ID, "", 0)
	s.markDirtyLocked()
	result := copyValue(*class)
	return &result, nil
}

func (s *Service) OrgCourses(actor identity.Actor) []education.Course {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.Course, 0)
	actor, err := s.orgActorLocked(actor, "courses.read")
	if err != nil {
		return result
	}
	teacherClasses := s.teacherClassIDsLocked(actor)
	allowedCourses := map[string]bool{}
	if teacherClasses != nil {
		for classID := range teacherClasses {
			if class := s.classes[classID]; class != nil {
				for _, courseID := range class.CourseIDs {
					allowedCourses[courseID] = true
				}
			}
		}
	}
	for _, course := range s.courses {
		if course != nil && (course.SchoolID == actor.OrganizationID || course.SchoolID == "" && course.Status == "published") {
			if teacherClasses != nil && !allowedCourses[course.ID] {
				continue
			}
			result = append(result, copyValue(*course))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) OrgAssignments(actor identity.Actor) []education.Assignment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.Assignment, 0)
	actor, err := s.orgActorLocked(actor, "classes.read")
	if err != nil {
		return result
	}
	teacherClasses := s.teacherClassIDsLocked(actor)
	for _, assignment := range s.assignments {
		if assignment != nil && assignment.OrganizationID == actor.OrganizationID && s.classes[assignment.ClassID] != nil && s.classes[assignment.ClassID].OrganizationID == actor.OrganizationID {
			if teacherClasses != nil && !teacherClasses[assignment.ClassID] {
				continue
			}
			result = append(result, copyValue(*assignment))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

type StudentAssignmentView struct {
	Assignment  education.Assignment            `json:"assignment"`
	Submission  *education.AssignmentSubmission `json:"submission,omitempty"`
	ClassName   string                          `json:"className"`
	CourseTitle string                          `json:"courseTitle,omitempty"`
}

// StudentAssignments lists only assignments from classes the student belongs to
// in their own organization, together with the student's latest submission.
func (s *Service) StudentAssignments(userID string) []StudentAssignmentView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, classes := s.studentClassesLocked(userID)
	if user == nil {
		return []StudentAssignmentView{}
	}
	assignments := make([]education.Assignment, 0)
	for _, assignment := range s.assignments {
		if assignment.OrganizationID == user.OrganizationID && classes[assignment.ClassID] != nil && assignment.Status != "draft" {
			assignments = append(assignments, copyValue(*assignment))
		}
	}
	sort.SliceStable(assignments, func(i, j int) bool { return assignments[i].CreatedAt.After(assignments[j].CreatedAt) })
	result := make([]StudentAssignmentView, 0, len(assignments))
	for _, assignment := range assignments {
		view := StudentAssignmentView{Assignment: assignment, ClassName: classes[assignment.ClassID].Name}
		if course := s.courses[assignment.CourseID]; course != nil && (course.SchoolID == "" || course.SchoolID == user.OrganizationID) {
			view.CourseTitle = course.Title
		}
		for _, submission := range s.assignmentSubmissions {
			if submission.AssignmentID == assignment.ID && submission.StudentID == userID && submission.OrganizationID == user.OrganizationID && submission.ClassID == assignment.ClassID {
				item := copyValue(*submission)
				view.Submission = &item
				break
			}
		}
		result = append(result, view)
	}
	return result
}

type StudentSubmissionInput = education.SubmissionInput

// SubmitAssignment preserves reviews on identical replay; changed content can
// check the previous submission time before re-entering the review queue.
func (s *Service) SubmitAssignment(userID, assignmentID string, input StudentSubmissionInput) (*education.AssignmentSubmission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, classes := s.studentClassesLocked(userID)
	if user == nil {
		return nil, apperr.Forbidden("仅机构学生可以提交作业")
	}
	assignment := s.assignments[assignmentID]
	if assignment == nil || assignment.OrganizationID != user.OrganizationID {
		return nil, apperr.NotFound("作业不存在")
	}
	if classes[assignment.ClassID] == nil {
		return nil, apperr.Forbidden("你不属于该作业所在班级")
	}
	if assignment.Status != "active" {
		return nil, apperr.Conflict("该作业已关闭或尚未发布，不能提交")
	}
	workID := strings.TrimSpace(input.WorkID)
	if workID != "" {
		work := s.works[workID]
		if work == nil || work.DeletedAt != nil || work.OwnerID != userID {
			return nil, apperr.BadRequest("只能提交自己的作品")
		}
	}
	now := time.Now().UTC()
	var submission *education.AssignmentSubmission
	for _, existing := range s.assignmentSubmissions {
		if existing.AssignmentID == assignmentID && existing.StudentID == userID {
			if existing.OrganizationID != user.OrganizationID || existing.ClassID != assignment.ClassID {
				return nil, apperr.Conflict("已有提交归属不一致，请联系老师核对")
			}
			submission = existing
			break
		}
	}
	next, changed, err := education.PrepareSubmission(submission, input, now)
	if errors.Is(err, education.ErrSubmissionConflict) {
		return nil, apperr.Conflict(err.Error())
	}
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if !changed {
		result := copyValue(next)
		return &result, nil
	}
	if submission == nil {
		next.ID = idgen.New("sub")
		// Identity is supplied by the application, never by the submitted form.
		submission = &education.AssignmentSubmission{
			ID: next.ID, AssignmentID: assignmentID, OrganizationID: user.OrganizationID,
			ClassID: assignment.ClassID, StudentID: userID, StudentName: user.Nickname, SubmittedAt: now,
		}
	}
	next.ID, next.AssignmentID, next.OrganizationID, next.ClassID = submission.ID, assignmentID, user.OrganizationID, assignment.ClassID
	next.StudentID, next.StudentName = userID, user.Nickname
	*submission = next
	s.assignmentSubmissions[submission.ID] = submission
	s.refreshAssignmentSubmissionCountsLocked(assignment)
	s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "org.assignment.submit", "assignment", assignmentID, "提交作业 "+assignment.Title)
	result := copyValue(*submission)
	return &result, nil
}

type ReviewSubmissionInput = education.InstitutionReviewInput

func (s *Service) OrgAssignmentSubmissions(actor identity.Actor, assignmentID string) ([]education.AssignmentSubmission, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err := s.orgActorLocked(actor, "classes.read")
	if err != nil {
		return nil, err
	}
	assignment := s.assignments[assignmentID]
	if assignment == nil || assignment.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("作业不存在")
	}
	if actor.Role == identity.RoleTeacher && !s.teacherClassIDsLocked(actor)[assignment.ClassID] {
		return nil, apperr.Forbidden("只能查看自己负责班级的作业提交")
	}
	result := make([]education.AssignmentSubmission, 0)
	for _, submission := range s.assignmentSubmissions {
		if submission != nil && submission.AssignmentID == assignmentID && submission.OrganizationID == actor.OrganizationID && submission.ClassID == assignment.ClassID {
			result = append(result, copyValue(*submission))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].SubmittedAt.After(result[j].SubmittedAt) })
	return result, nil
}

func (s *Service) ReviewAssignmentSubmission(actor identity.Actor, submissionID string, input ReviewSubmissionInput) (*education.AssignmentSubmission, error) {
	if input.Score < 0 || input.Score > 100 {
		return nil, apperr.BadRequest("评分需在 0-100 之间")
	}
	feedback := strings.TrimSpace(input.Feedback)
	if feedback == "" {
		return nil, apperr.BadRequest("请填写点评内容")
	}
	if len([]rune(feedback)) > 1000 {
		return nil, apperr.BadRequest("点评内容不能超过 1000 个字符")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "submissions.review")
	if err != nil {
		return nil, err
	}
	submission := s.assignmentSubmissions[submissionID]
	if submission == nil || submission.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("提交记录不存在")
	}
	assignment := s.assignments[submission.AssignmentID]
	if assignment == nil || assignment.OrganizationID != actor.OrganizationID || assignment.ClassID != submission.ClassID {
		return nil, apperr.NotFound("关联作业不存在或归属不一致")
	}
	if actor.Role == identity.RoleTeacher && !s.teacherClassIDsLocked(actor)[submission.ClassID] {
		return nil, apperr.Forbidden("只能点评自己负责班级的作业")
	}
	if input.ExpectedSubmittedAt != nil && !timestamp.Matches(*input.ExpectedSubmittedAt, submission.SubmittedAt) {
		return nil, apperr.Conflict("学生已重新提交作业，请重新读取后点评")
	}
	if input.ExpectedReviewedAt != nil {
		matches := submission.ReviewedAt == nil && *input.ExpectedReviewedAt == ""
		if submission.ReviewedAt != nil {
			expected, err := time.Parse(time.RFC3339Nano, *input.ExpectedReviewedAt)
			matches = err == nil && timestamp.Matches(expected, *submission.ReviewedAt)
		}
		if !matches {
			return nil, apperr.Conflict("点评已被修改，请重新读取后核对")
		}
	}
	if submission.Status != "submitted" && submission.Status != "reviewed" {
		return nil, apperr.Conflict("当前提交状态不能点评")
	}
	if submission.Status == "reviewed" && submission.Score == input.Score && submission.Feedback == feedback {
		result := copyValue(*submission)
		return &result, nil
	}
	previousReview := submission.SubmittedAt
	if submission.ReviewedAt != nil {
		previousReview = *submission.ReviewedAt
	}
	now := timestamp.Next(previousReview, time.Now().UTC())
	submission.Score = input.Score
	submission.Feedback = feedback
	submission.Status = "reviewed"
	submission.ReviewedAt = &now
	submission.ReviewedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	s.addNotificationLocked(submission.StudentID, "system", "作业已点评", fmt.Sprintf("《%s》已点评，得分 %d。%s", assignment.Title, submission.Score, submission.Feedback), "/assignments?assignment="+assignment.ID)
	s.auditLocked(actor, "org.assignment.review", "submission", submission.ID, "点评作业提交")
	result := copyValue(*submission)
	return &result, nil
}

func (s *Service) refreshAssignmentSubmissionCountsLocked(assignment *education.Assignment) {
	submitted := 0
	for _, submission := range s.assignmentSubmissions {
		if submission.AssignmentID == assignment.ID && submission.OrganizationID == assignment.OrganizationID && submission.ClassID == assignment.ClassID {
			submitted++
		}
	}
	assignment.SubmittedCount = submitted
}

func (s *Service) CreateOrgAssignment(actor identity.Actor, input CreateAssignmentInput) (*education.Assignment, error) {
	rawDueAt := input.DueAt
	input, err := education.NormalizeInstitutionAssignment(input, time.Time{})
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digestInput := input
	digestInput.DueAt = rawDueAt
	digest, err := orgInputDigest(digestInput)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "assignments.write")
	if err != nil {
		return nil, err
	}
	if operation, operationErr := s.orgOperationLocked(actor, input.RequestKey, "assignment.create", digest); operationErr != nil {
		return nil, operationErr
	} else if operation != nil {
		assignment := s.assignments[operation.ResourceID]
		if assignment == nil || assignment.OrganizationID != actor.OrganizationID {
			return nil, apperr.Conflict("原作业创建已完成，但当前记录不可读")
		}
		result := copyValue(*assignment)
		return &result, nil
	}
	input.DueAt = rawDueAt
	input, err = education.NormalizeInstitutionAssignment(input, time.Now().UTC())
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	class := s.classes[input.ClassID]
	if class == nil || class.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("班级不存在")
	}
	if actor.Role == identity.RoleTeacher && !s.teacherClassIDsLocked(actor)[class.ID] {
		return nil, apperr.Forbidden("只能向自己负责的班级发布作业")
	}
	if input.CourseID != "" {
		course := s.courses[input.CourseID]
		if course == nil || course.Status != "published" || course.SchoolID != "" && course.SchoolID != actor.OrganizationID || !containsString(class.CourseIDs, input.CourseID) {
			return nil, apperr.BadRequest("关联课程必须是该班级已分配的已发布课程")
		}
	}
	assignment := &education.Assignment{
		ID:             idgen.New("asg"),
		OrganizationID: actor.OrganizationID,
		ClassID:        input.ClassID,
		CourseID:       input.CourseID,
		Title:          strings.TrimSpace(input.Title),
		Description:    strings.TrimSpace(input.Description),
		DueAt:          input.DueAt,
		Status:         "active",
		TotalCount:     s.orgClassStudentCountLocked(actor.OrganizationID, class.ID),
		CreatedAt:      time.Now().UTC(),
	}
	s.assignments[assignment.ID] = assignment
	s.auditLocked(actor, "org.assignment.create", "assignment", assignment.ID, "发布作业 "+assignment.Title)
	s.recordOrgOperationLocked(actor, input.RequestKey, "assignment.create", digest, assignment.ID, "", 0)
	s.markDirtyLocked()
	result := copyValue(*assignment)
	return &result, nil
}

func (s *Service) OrgWorks(actor identity.Actor) []content.Work {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]content.Work, 0)
	actor, err := s.orgActorLocked(actor, "works.read")
	if err != nil {
		return result
	}
	memberUsers := s.orgVisibleMembersLocked(actor)
	for _, work := range s.works {
		if work != nil && work.DeletedAt == nil && memberUsers[work.OwnerID] {
			result = append(result, copyValue(*work))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

func (s *Service) OrgFeaturedWorks(actor identity.Actor) []OrgFeaturedWorkView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]OrgFeaturedWorkView, 0)
	actor, err := s.orgActorLocked(actor, "works.read")
	if err != nil {
		return result
	}
	memberUsers := s.orgVisibleMembersLocked(actor)
	for _, featured := range s.orgFeaturedWorks {
		if featured == nil || featured.OrganizationID != actor.OrganizationID {
			continue
		}
		work := s.works[featured.WorkID]
		if work == nil || work.DeletedAt != nil || !memberUsers[work.OwnerID] {
			continue
		}
		result = append(result, OrgFeaturedWorkView{Work: copyValue(*work), Featured: copyValue(*featured)})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Featured.Sort != result[j].Featured.Sort {
			return result[i].Featured.Sort < result[j].Featured.Sort
		}
		return result[i].Featured.FeaturedAt.After(result[j].Featured.FeaturedAt)
	})
	return result
}

type OrgFeaturedWorkInput = education.InstitutionFeaturedInput

func (s *Service) FeatureOrgWork(actor identity.Actor, workID string, input OrgFeaturedWorkInput) (*education.OrgFeaturedWork, error) {
	input.Note = strings.TrimSpace(input.Note)
	if input.Note == "" || utf8.RuneCountInString(input.Note) > 200 || input.Sort < 0 || input.Sort > 100000 {
		return nil, apperr.BadRequest("推荐语需为 1–200 字，顺序需为 0–100000")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("作品不存在")
	}
	if !s.orgWorkVisibleLocked(actor, work) {
		return nil, apperr.Forbidden("只能推荐当前机构的成员作品")
	}
	featured := s.orgFeaturedWorks[workID]
	if featured == nil {
		featured = &education.OrgFeaturedWork{WorkID: workID, OrganizationID: actor.OrganizationID}
		s.orgFeaturedWorks[workID] = featured
	}
	featured.Note = input.Note
	featured.Sort = input.Sort
	featured.FeaturedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	featured.FeaturedAt = time.Now().UTC()
	s.auditLocked(actor, "org.work.feature", "work", workID, "推荐校内作品《"+work.Title+"》")
	result := copyValue(*featured)
	return &result, nil
}

func (s *Service) UnfeatureOrgWork(actor identity.Actor, workID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "works.write")
	if err != nil {
		return err
	}
	featured := s.orgFeaturedWorks[workID]
	if featured == nil || featured.OrganizationID != actor.OrganizationID {
		return apperr.NotFound("推荐记录不存在")
	}
	delete(s.orgFeaturedWorks, workID)
	s.auditLocked(actor, "org.work.unfeature", "work", workID, "取消校内作品推荐")
	return nil
}

func (s *Service) OrgQuota(actor identity.Actor) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "quota.read")
	if err != nil {
		return map[string]any{}
	}
	return s.orgQuotaLocked(actor)
}

func (s *Service) orgQuotaLocked(actor identity.Actor) map[string]any {
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return map[string]any{}
	}
	scope := "organization"
	quotaPoints := organization.QuotaPoints
	usedPoints := organization.UsedPoints
	remaining := organization.QuotaPoints - organization.UsedPoints
	if actor.Role == identity.RoleTeacher {
		scope = "teacher"
		account := s.accountViewLocked(actor.UserID)
		quotaPoints = account.Balance
		usedPoints = 0
		remaining = account.Balance
	}
	visibleUsers := s.orgVisibleMembersLocked(actor)
	seen := map[string]bool{}
	allocations := make([]map[string]any, 0)
	for _, member := range s.orgMembers {
		if member == nil || !visibleUsers[member.UserID] || seen[member.UserID] {
			continue
		}
		if actor.Role == identity.RoleTeacher && (member.UserID == actor.UserID || member.Role != identity.RoleStudent) {
			continue
		}
		user := s.users[member.UserID]
		if user == nil {
			continue
		}
		account := s.accountViewLocked(user.ID)
		seen[user.ID] = true
		allocations = append(allocations, map[string]any{
			"userId":   user.ID,
			"name":     user.Nickname,
			"role":     member.Role,
			"balance":  account.Balance,
			"lifetime": account.LifetimeSpent,
		})
	}
	sort.Slice(allocations, func(i, j int) bool { return allocations[i]["userId"].(string) < allocations[j]["userId"].(string) })
	return map[string]any{
		"organizationId": organization.ID,
		"scope":          scope,
		"quotaPoints":    quotaPoints,
		"usedPoints":     usedPoints,
		"remaining":      remaining,
		"storageQuotaMb": organization.StorageQuota,
		"allocations":    allocations,
	}
}

type OrgAllocatePointsInput struct {
	UserID     string `json:"userId"`
	Points     int64  `json:"points"`
	Reason     string `json:"reason"`
	RequestKey string `json:"requestKey,omitempty"`
}

// OrgAllocatePoints moves points from the school's annual pool into a member's
// wallet. Both sides are mutated in one lock so a concurrent allocation cannot
// overspend the pool, and the user ledger plus organization audit stay aligned.
func (s *Service) OrgAllocatePoints(actor identity.Actor, input OrgAllocatePointsInput) (map[string]any, error) {
	if input.Points <= 0 || input.Points > 1_000_000_000 {
		return nil, apperr.BadRequest("分配积分需为 1–1000000000")
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 200 {
		return nil, apperr.BadRequest("分配原因需为 1–200 字")
	}
	input.Reason = reason
	input.UserID = strings.TrimSpace(input.UserID)
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgInputDigest(input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "quota.write")
	if err != nil {
		return nil, err
	}
	if operation, operationErr := s.orgOperationLocked(actor, input.RequestKey, "quota.allocate", digest); operationErr != nil {
		return nil, operationErr
	} else if operation != nil {
		return s.orgQuotaLocked(actor), nil
	}
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	member := s.orgMemberLocked(actor.OrganizationID, input.UserID)
	if member == nil || !s.orgVisibleMembersLocked(actor)[input.UserID] {
		return nil, apperr.Forbidden("目标成员不属于当前机构或已停用")
	}
	user := s.users[input.UserID]
	accountView := billing.Account{UserID: input.UserID}
	if existing := s.accounts[input.UserID]; existing != nil {
		accountView = copyValue(*existing)
	}
	if accountView.Balance > math.MaxInt64-input.Points || accountView.LifetimeEarned > math.MaxInt64-input.Points {
		return nil, apperr.Conflict("成员积分累计值已达到上限")
	}
	if actor.Role == identity.RoleTeacher {
		if member.Role != identity.RoleStudent || member.UserID == actor.UserID {
			return nil, apperr.Forbidden("教师只能向自己班级的学生分配积分")
		}
		classes := s.teacherClassIDsLocked(actor)
		allowed := false
		for _, classID := range member.ClassIDs {
			if classes[classID] {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, apperr.Forbidden("目标学生不属于教师负责的班级")
		}
		teacherView := billing.Account{UserID: actor.UserID}
		if existing := s.accounts[actor.UserID]; existing != nil {
			teacherView = copyValue(*existing)
		}
		if teacherView.Balance < input.Points {
			return nil, apperr.InsufficientPoints(fmt.Sprintf("个人积分不足，当前余额 %d", teacherView.Balance))
		}
		teacherAccount := s.accountLocked(actor.UserID)
		teacherAccount.Balance -= input.Points
		s.consumePointLotsLocked(teacherAccount, input.Points)
		teacherAccount.UpdatedAt = time.Now().UTC()
		s.appendLedgerLocked(billing.LedgerEntry{
			UserID: actor.UserID, Type: billing.LedgerAdjust, Amount: -input.Points,
			BalanceAfter: teacherAccount.Balance, HeldAfter: teacherAccount.Held,
			Scene: "教师向学生分配积分", RefID: input.UserID, Note: reason,
		})
		account := s.accountLocked(input.UserID)
		account.Balance += input.Points
		account.LifetimeEarned += input.Points
		account.UpdatedAt = time.Now().UTC()
		s.appendLedgerLocked(billing.LedgerEntry{
			UserID: input.UserID, Type: billing.LedgerGrant, Amount: input.Points,
			BalanceAfter: account.Balance, HeldAfter: account.Held,
			Scene: "教师课堂积分", RefID: actor.UserID, Note: reason,
		})
		s.addNotificationLocked(input.UserID, "billing", "教师发放课堂积分", fmt.Sprintf("老师为你分配了 %d 积分：%s", input.Points, reason), "/billing")
		s.auditChangeLocked(actor, "org.quota.teacher_allocate", "member", input.UserID,
			fmt.Sprintf("向 %s 分配 %d 积分：%s", member.UserID, input.Points, reason),
			map[string]any{"teacherBalance": teacherAccount.Balance + input.Points},
			map[string]any{"teacherBalance": teacherAccount.Balance, "studentBalance": account.Balance, "userId": input.UserID})
		s.markDirtyLocked()
		s.recordOrgOperationLocked(actor, input.RequestKey, "quota.allocate", digest, input.UserID, input.UserID, input.Points)
		return s.orgQuotaLocked(actor), nil
	}
	remaining := organization.QuotaPoints - organization.UsedPoints
	if input.Points > remaining {
		return nil, apperr.Conflict(fmt.Sprintf("机构可用配额不足，仅剩 %d 积分", remaining))
	}
	organization.UsedPoints += input.Points
	account := s.accountLocked(input.UserID)
	account.Balance += input.Points
	account.LifetimeEarned += input.Points
	account.UpdatedAt = time.Now().UTC()
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID: input.UserID, Type: billing.LedgerGrant, Amount: input.Points,
		BalanceAfter: account.Balance, HeldAfter: account.Held,
		Scene: "机构积分分配", RefID: organization.ID, Note: reason,
	})
	s.addNotificationLocked(input.UserID, "billing", "机构积分已到账", fmt.Sprintf("学校为你分配了 %d 积分：%s", input.Points, reason), "/billing")
	s.auditChangeLocked(actor, "org.quota.allocate", "organization", organization.ID,
		fmt.Sprintf("向 %s 分配 %d 积分：%s", user.Nickname, input.Points, reason),
		map[string]any{"usedPoints": organization.UsedPoints - input.Points, "memberBalance": account.Balance - input.Points},
		map[string]any{"usedPoints": organization.UsedPoints, "memberBalance": account.Balance, "userId": input.UserID})
	s.recordOrgOperationLocked(actor, input.RequestKey, "quota.allocate", digest, input.UserID, input.UserID, input.Points)
	s.markDirtyLocked()
	result := s.orgQuotaLocked(actor)
	return result, nil
}

func (s *Service) orgMemberLocked(organizationID, userID string) *identity.OrgMember {
	var fallback *identity.OrgMember
	for _, member := range s.orgMembers {
		if member != nil && member.OrganizationID == organizationID && member.UserID == userID {
			if member.Status == identity.StatusActive {
				return member
			}
			fallback = member
		}
	}
	return fallback
}

func (s *Service) UpdateOrgSettings(actor identity.Actor, input UpdateOrgSettingsInput) (*identity.Organization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "settings.write")
	if err != nil {
		return nil, err
	}
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, organization.UpdatedAt) {
		return nil, apperr.Conflict("机构设置已被修改，请重新读取后核对")
	}
	next, err := identity.PrepareOrgSettings(*organization, input, time.Now().UTC())
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	before := map[string]any{"name": organization.Name, "brandColor": organization.BrandColor, "minorPolicy": copyValue(organization.MinorPolicy)}
	s.organizations[next.ID] = &next
	s.auditChangeLocked(actor, "org.settings.update", "organization", next.ID, "更新机构设置", before, map[string]any{"name": next.Name, "brandColor": next.BrandColor, "minorPolicy": copyValue(next.MinorPolicy)})
	s.markDirtyLocked()
	result := copyValue(next)
	return &result, nil
}

func (s *Service) OrgAudit(actor identity.Actor) []any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]any, 0)
	actor, err := s.orgActorLocked(actor, "audit.read")
	if err != nil {
		return result
	}
	memberUsers := map[string]bool{}
	for _, member := range s.orgMembers {
		if member != nil && member.OrganizationID == actor.OrganizationID {
			memberUsers[member.UserID] = true
		}
	}
	for _, principal := range s.orgAdmins {
		if principal != nil && principal.OrganizationID == actor.OrganizationID {
			memberUsers[principal.ID] = true
		}
	}
	for _, audit := range s.audits {
		if audit == nil || audit.OrganizationID != "" && audit.OrganizationID != actor.OrganizationID {
			continue
		}
		if strings.HasPrefix(audit.Action, "org.") && (audit.OrganizationID == actor.OrganizationID || audit.OrganizationID == "" && memberUsers[audit.ActorID]) {
			result = append(result, copyValue(*audit))
		}
	}
	return result
}
