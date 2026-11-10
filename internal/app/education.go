package app

import (
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type CourseFilter struct {
	Grade    string
	Category string
	Query    string
	Sort     string
}

type CourseLearningProgress struct {
	CourseID           string    `json:"courseId"`
	CompletedLessonIDs []string  `json:"completedLessonIds"`
	TotalLessons       int       `json:"totalLessons"`
	CompletedLessons   int       `json:"completedLessons"`
	ProgressPercent    float64   `json:"progressPercent"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

type OrgMemberView struct {
	Member identity.OrgMember `json:"member"`
	User   identity.User      `json:"user"`
}

type CreateOrgMemberInput struct {
	Role             string   `json:"role"`
	Name             string   `json:"name"`
	Phone            string   `json:"phone"`
	Password         string   `json:"password"`
	ClassIDs         []string `json:"classIds"`
	Title            string   `json:"title"`
	GuardianName     string   `json:"guardianName"`
	GuardianPhone    string   `json:"guardianPhone"`
	GuardianRelation string   `json:"guardianRelation"`
}

type UpdateOrgGuardianInput struct {
	GuardianName     string `json:"guardianName"`
	GuardianPhone    string `json:"guardianPhone"`
	GuardianRelation string `json:"guardianRelation"`
}

type CreateClassInput struct {
	Name      string   `json:"name"`
	Grade     string   `json:"grade"`
	TeacherID string   `json:"teacherId"`
	CourseIDs []string `json:"courseIds"`
}

type CreateAssignmentInput struct {
	ClassID     string    `json:"classId"`
	CourseID    string    `json:"courseId"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	DueAt       time.Time `json:"dueAt"`
}

type UpdateOrgSettingsInput struct {
	Name        string                `json:"name"`
	Contact     string                `json:"contact"`
	Phone       string                `json:"phone"`
	BrandColor  string                `json:"brandColor"`
	MinorPolicy *identity.MinorPolicy `json:"minorPolicy"`
}

type OrgDashboard struct {
	Organization   identity.Organization       `json:"organization"`
	TeacherCount   int                         `json:"teacherCount"`
	StudentCount   int                         `json:"studentCount"`
	ClassCount     int                         `json:"classCount"`
	CourseCount    int                         `json:"courseCount"`
	WorkCount      int                         `json:"workCount"`
	Published      int                         `json:"published"`
	ActiveToday    int                         `json:"activeToday"`
	PointsQuota    int64                       `json:"pointsQuota"`
	PointsUsed     int64                       `json:"pointsUsed"`
	RecentWorks    []content.Work              `json:"recentWorks"`
	ClassActivity  []education.StudentProgress `json:"classActivity"`
	ActiveWeek     int                         `json:"activeWeek"`
	ActiveMonth    int                         `json:"activeMonth"`
	CompletionRate float64                     `json:"completionRate"`
}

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
	if member := s.orgMemberLocked(actor.OrganizationID, actor.UserID); member != nil {
		for _, classID := range member.ClassIDs {
			if class := s.classes[classID]; class != nil && class.OrganizationID == actor.OrganizationID {
				classes[classID] = true
			}
		}
	}
	for _, class := range s.classes {
		if class.OrganizationID == actor.OrganizationID && class.TeacherID == actor.UserID {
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
		if member.OrganizationID != actor.OrganizationID || member.Status != identity.StatusActive {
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
	orgAdmin, member, principalErr := s.resolveOrgPrincipalLocked(subject, actor.OrganizationID)
	if principalErr != nil {
		return nil, principalErr
	}
	permissions := []string{"dashboard.read", "members.read", "classes.read", "courses.read", "works.read", "quota.read"}
	if member != nil {
		permissions = append(permissions, "assignments.write", "submissions.review")
	} else if identity.OrgRoleCanManage(orgAdmin.Role) {
		permissions = append(permissions, "members.write", "classes.write", "courses.write", "works.write", "assignments.write", "settings.write", "audit.read", "quota.write")
	}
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
		if course.Status != "published" {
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
		result = append(result, copyValue(*course))
	}
	switch filter.Sort {
	case "popular":
		sort.SliceStable(result, func(i, j int) bool { return result[i].StudentCount > result[j].StudentCount })
	case "rating":
		sort.SliceStable(result, func(i, j int) bool { return result[i].Rating > result[j].Rating })
	default:
		sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	}
	return result
}

func (s *Service) Course(courseID string) (*education.Course, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	course := s.courses[courseID]
	if course == nil || course.Status != "published" {
		return nil, apperr.NotFound("课程不存在")
	}
	result := copyValue(*course)
	return &result, nil
}

func (s *Service) CourseProgress(userID, courseID string) (*CourseLearningProgress, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if user := s.users[userID]; user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("请先登录")
	}
	course := s.courses[courseID]
	if course == nil || course.Status != "published" {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("请先登录")
	}
	course := s.courses[courseID]
	if course == nil || course.Status != "published" {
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
	completed := s.courseLessonProgress[userID][course.ID]
	ids := make([]string, 0, len(completed))
	updatedAt := course.UpdatedAt
	for _, lesson := range course.Lessons {
		if completedAt, ok := completed[lesson.ID]; ok {
			ids = append(ids, lesson.ID)
			if completedAt.After(updatedAt) {
				updatedAt = completedAt
			}
		}
	}
	total := len(course.Lessons)
	percent := 0.0
	if total > 0 {
		percent = math.Round(float64(len(ids))/float64(total)*1000) / 10
	}
	return &CourseLearningProgress{
		CourseID:           course.ID,
		CompletedLessonIDs: ids,
		TotalLessons:       total,
		CompletedLessons:   len(ids),
		ProgressPercent:    percent,
		UpdatedAt:          updatedAt,
	}
}

func (s *Service) OrgDashboard(actor identity.Actor) (*OrgDashboard, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	teacherClasses := s.teacherClassIDsLocked(actor)
	visibleUsers := s.orgVisibleUserIDsLocked(actor)
	teacherCount, studentCount := 0, 0
	memberUserIDs := map[string]bool{}
	for _, member := range s.orgMembers {
		if member.OrganizationID != actor.OrganizationID || member.Status != identity.StatusActive {
			continue
		}
		if visibleUsers != nil && !visibleUsers[member.UserID] {
			continue
		}
		memberUserIDs[member.UserID] = true
		switch member.Role {
		case identity.RoleTeacher:
			teacherCount++
		case identity.RoleStudent:
			studentCount++
		}
	}
	now := time.Now().UTC()
	activeToday, activeWeek, activeMonth := 0, 0, 0
	for userID := range memberUserIDs {
		user := s.users[userID]
		if user == nil {
			continue
		}
		last := user.CreatedAt
		if user.LastLoginAt != nil && user.LastLoginAt.After(last) {
			last = *user.LastLoginAt
		}
		if !last.Before(now.Add(-24 * time.Hour)) {
			activeToday++
		}
		if !last.Before(now.AddDate(0, 0, -7)) {
			activeWeek++
		}
		if !last.Before(now.AddDate(0, -1, 0)) {
			activeMonth++
		}
	}
	classes := make([]education.StudentProgress, 0)
	for _, class := range s.classes {
		if class.OrganizationID == actor.OrganizationID {
			if teacherClasses != nil && !teacherClasses[class.ID] {
				continue
			}
			classStudentCount := 0
			classActive := 0
			submittedAssignments := 0
			reviewedAssignments := 0
			var lastActive time.Time
			classWorkCount := 0
			memberSet := map[string]bool{}
			for _, member := range s.orgMembers {
				if member.OrganizationID != actor.OrganizationID || !containsString(member.ClassIDs, class.ID) {
					continue
				}
				memberSet[member.UserID] = true
				classStudentCount++
				if student := s.users[member.UserID]; student != nil {
					activeAt := student.CreatedAt
					if student.LastLoginAt != nil && student.LastLoginAt.After(activeAt) {
						activeAt = *student.LastLoginAt
					}
					if activeAt.After(lastActive) {
						lastActive = activeAt
					}
					if !activeAt.Before(now.AddDate(0, 0, -7)) {
						classActive++
					}
				}
				for _, work := range s.works {
					if work.OwnerID == member.UserID && work.DeletedAt == nil {
						classWorkCount++
						if work.UpdatedAt.After(lastActive) {
							lastActive = work.UpdatedAt
						}
					}
				}
			}
			for _, submission := range s.assignmentSubmissions {
				if submission.OrganizationID != actor.OrganizationID || submission.ClassID != class.ID || !memberSet[submission.StudentID] {
					continue
				}
				submittedAssignments++
				if submission.Status == "reviewed" {
					reviewedAssignments++
				}
			}
			classes = append(classes, education.StudentProgress{
				UserID:               class.ID,
				Name:                 class.Name,
				ClassID:              class.ID,
				ActiveDays:           classActive,
				WorkCount:            classWorkCount,
				Completed:            0,
				Total:                len(class.CourseIDs),
				SubmittedAssignments: submittedAssignments,
				ReviewedAssignments:  reviewedAssignments,
				LastActive:           lastActive,
			})
		}
	}
	classCount := len(classes)
	courseCount := 0
	scopedCourses := map[string]bool{}
	if teacherClasses != nil {
		for classID := range teacherClasses {
			if class := s.classes[classID]; class != nil {
				for _, courseID := range class.CourseIDs {
					scopedCourses[courseID] = true
				}
			}
		}
	}
	for _, course := range s.courses {
		if course.SchoolID == actor.OrganizationID && (teacherClasses == nil || scopedCourses[course.ID]) {
			courseCount++
		}
	}
	recentWorks := make([]content.Work, 0)
	published := 0
	workCount := 0
	for _, work := range s.works {
		if work.DeletedAt != nil || !memberUserIDs[work.OwnerID] {
			continue
		}
		workCount++
		if work.Status == content.StatusPublished {
			published++
		}
		recentWorks = append(recentWorks, copyValue(*work))
	}
	sort.SliceStable(recentWorks, func(i, j int) bool { return recentWorks[i].UpdatedAt.After(recentWorks[j].UpdatedAt) })
	if len(recentWorks) > 6 {
		recentWorks = recentWorks[:6]
	}
	completionRate := 0.0
	totalLessons, completedLessons := 0, 0
	for _, class := range classes {
		totalLessons += class.Total
		completedLessons += class.Completed
	}
	if totalLessons > 0 {
		completionRate = math.Round(float64(completedLessons)/float64(totalLessons)*1000) / 10
	}
	return &OrgDashboard{
		Organization:   copyValue(*organization),
		TeacherCount:   teacherCount,
		StudentCount:   studentCount,
		ClassCount:     classCount,
		CourseCount:    courseCount,
		WorkCount:      workCount,
		Published:      published,
		ActiveToday:    activeToday,
		ActiveWeek:     activeWeek,
		ActiveMonth:    activeMonth,
		PointsQuota:    organization.QuotaPoints,
		PointsUsed:     organization.UsedPoints,
		RecentWorks:    recentWorks,
		ClassActivity:  classes,
		CompletionRate: completionRate,
	}, nil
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
	visibleUsers := s.orgVisibleUserIDsLocked(actor)
	for _, member := range s.orgMembers {
		if member.OrganizationID != actor.OrganizationID {
			continue
		}
		if visibleUsers != nil && !visibleUsers[member.UserID] {
			continue
		}
		if role != "" && role != "all" && member.Role != role {
			continue
		}
		user := s.users[member.UserID]
		if user == nil {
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
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无成员管理权限")
	}
	role := strings.TrimSpace(input.Role)
	if role != identity.RoleTeacher && role != identity.RoleStudent {
		return nil, apperr.BadRequest("成员角色必须是教师或学生")
	}
	if strings.TrimSpace(input.Name) == "" || !validPhone(strings.TrimSpace(input.Phone)) {
		return nil, apperr.BadRequest("请填写姓名和有效手机号")
	}
	guardianName := strings.TrimSpace(input.GuardianName)
	guardianPhone := strings.TrimSpace(input.GuardianPhone)
	guardianRelation := strings.TrimSpace(input.GuardianRelation)
	if role == identity.RoleStudent && (guardianName != "" || guardianPhone != "") {
		if guardianName == "" || !validPhone(guardianPhone) {
			return nil, apperr.BadRequest("请填写家长姓名和有效手机号")
		}
	}
	password := input.Password
	if password == "" {
		password = "StarPage@2026"
	}
	passwordHash, err := identity.HashPassword(password)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, user := range s.users {
		if user.Phone == strings.TrimSpace(input.Phone) {
			return nil, apperr.Conflict("手机号已存在")
		}
	}
	now := time.Now().UTC()
	user := &identity.User{
		ID:                       idgen.New("usr"),
		Phone:                    strings.TrimSpace(input.Phone),
		Nickname:                 strings.TrimSpace(input.Name),
		Role:                     role,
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
		Role:             role,
		Status:           identity.StatusActive,
		ClassIDs:         append([]string(nil), input.ClassIDs...),
		GuardianName:     truncateRunes(guardianName, 30),
		GuardianPhone:    guardianPhone,
		GuardianRelation: truncateRunes(guardianRelation, 20),
		CreatedAt:        now,
	}
	s.orgMembers[member.ID] = member
	s.auditLocked(actor, "org.member.create", "member", user.ID, "新增机构成员 "+user.Nickname)
	result := OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}
	return &result, nil
}

func (s *Service) ImportOrgMembers(actor identity.Actor, inputs []CreateOrgMemberInput) ([]OrgMemberView, []string) {
	success := make([]OrgMemberView, 0)
	failures := make([]string, 0)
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
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无成员管理权限")
	}
	if status != identity.StatusActive && status != identity.StatusDisabled {
		return nil, apperr.BadRequest("成员状态无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	member := s.orgMembers[memberID]
	if member == nil || member.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("机构成员不存在")
	}
	member.Status = status
	user := s.users[member.UserID]
	if user != nil {
		user.Status = status
		user.UpdatedAt = time.Now().UTC()
	}
	s.auditLocked(actor, "org.member.status", "member", memberID, "调整成员状态为 "+status)
	return &OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}, nil
}

func (s *Service) UpdateOrgMemberGuardian(actor identity.Actor, memberID string, input UpdateOrgGuardianInput) (*OrgMemberView, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无成员管理权限")
	}
	name := strings.TrimSpace(input.GuardianName)
	phone := strings.TrimSpace(input.GuardianPhone)
	relation := strings.TrimSpace(input.GuardianRelation)
	if name == "" || !validPhone(phone) {
		return nil, apperr.BadRequest("请填写家长姓名和有效手机号")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	member := s.orgMembers[memberID]
	if member == nil || member.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("机构成员不存在")
	}
	if member.Role != identity.RoleStudent {
		return nil, apperr.BadRequest("仅学生成员可维护家长信息")
	}
	user := s.users[member.UserID]
	if user == nil {
		return nil, apperr.NotFound("成员账号不存在")
	}
	before := map[string]any{"guardianName": member.GuardianName, "guardianPhone": member.GuardianPhone, "guardianRelation": member.GuardianRelation}
	member.GuardianName = truncateRunes(name, 30)
	member.GuardianPhone = phone
	member.GuardianRelation = truncateRunes(relation, 20)
	s.auditChangeLocked(actor, "org.member.guardian", "member", memberID, "更新学生家长信息",
		before, map[string]any{"guardianName": member.GuardianName, "guardianPhone": member.GuardianPhone, "guardianRelation": member.GuardianRelation})
	s.markDirtyLocked()
	return &OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}, nil
}

func (s *Service) OrgClasses(actor identity.Actor) []education.ClassGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.ClassGroup, 0)
	teacherClasses := s.teacherClassIDsLocked(actor)
	for _, class := range s.classes {
		if class.OrganizationID == actor.OrganizationID {
			if teacherClasses != nil && !teacherClasses[class.ID] {
				continue
			}
			result = append(result, copyValue(*class))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) CreateOrgClass(actor identity.Actor, input CreateClassInput) (*education.ClassGroup, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无班级管理权限")
	}
	if strings.TrimSpace(input.Name) == "" {
		return nil, apperr.BadRequest("班级名称不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	teacherName := ""
	for _, member := range s.orgMembers {
		if member.UserID == input.TeacherID && member.OrganizationID == actor.OrganizationID {
			if user := s.users[member.UserID]; user != nil {
				teacherName = user.Nickname
			}
		}
	}
	class := &education.ClassGroup{
		ID:             idgen.New("cls"),
		OrganizationID: actor.OrganizationID,
		Name:           strings.TrimSpace(input.Name),
		Grade:          strings.TrimSpace(input.Grade),
		TeacherID:      input.TeacherID,
		TeacherName:    teacherName,
		CourseIDs:      append([]string(nil), input.CourseIDs...),
		CreatedAt:      time.Now().UTC(),
	}
	s.classes[class.ID] = class
	s.auditLocked(actor, "org.class.create", "class", class.ID, "创建班级 "+class.Name)
	result := copyValue(*class)
	return &result, nil
}

func (s *Service) OrgCourses(actor identity.Actor) []education.Course {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.Course, 0)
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
		if course.SchoolID == actor.OrganizationID {
			if teacherClasses != nil && !allowedCourses[course.ID] {
				continue
			}
			result = append(result, copyValue(*course))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

type OrgCourseInput struct {
	Title    string             `json:"title"`
	Summary  string             `json:"summary"`
	Grade    string             `json:"grade"`
	Category string             `json:"category"`
	Level    string             `json:"level"`
	Status   string             `json:"status"`
	CoverURL string             `json:"coverUrl"`
	Lessons  []education.Lesson `json:"lessons"`
}

// UpsertOrgCourse keeps the institution's curriculum library editable without
// letting one tenant modify another school's course. Lesson totals are derived
// from the submitted outline so the library card and detail stay consistent.
func (s *Service) UpsertOrgCourse(actor identity.Actor, courseID string, input OrgCourseInput) (*education.Course, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无课程管理权限")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 80 {
		return nil, apperr.BadRequest("请填写 1-80 个字符的课程标题")
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "published"
	}
	if status != "draft" && status != "published" && status != "archived" {
		return nil, apperr.BadRequest("课程状态需为 draft、published 或 archived")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	course := s.courses[courseID]
	if courseID != "" && (course == nil || course.SchoolID != actor.OrganizationID) {
		return nil, apperr.NotFound("课程不存在")
	}
	action := "org.course.update"
	before := map[string]any{}
	if course == nil {
		course = &education.Course{
			ID: idgen.New("crs"), SchoolID: actor.OrganizationID,
			TeacherName: actor.DisplayName, CreatedAt: now,
		}
		action = "org.course.create"
	} else {
		before = map[string]any{"title": course.Title, "status": course.Status, "lessonCount": course.LessonCount}
	}
	course.Title = title
	course.Summary = truncateRunes(strings.TrimSpace(input.Summary), 400)
	course.Grade = truncateRunes(strings.TrimSpace(input.Grade), 40)
	course.Category = truncateRunes(strings.TrimSpace(input.Category), 40)
	course.Level = truncateRunes(strings.TrimSpace(input.Level), 40)
	course.Status = status
	course.CoverURL = strings.TrimSpace(input.CoverURL)
	course.Lessons = normalizeOrgLessons(input.Lessons)
	course.LessonCount = len(course.Lessons)
	course.Duration = 0
	for _, lesson := range course.Lessons {
		course.Duration += lesson.Duration
	}
	course.UpdatedAt = now
	s.courses[course.ID] = course
	s.auditChangeLocked(actor, action, "course", course.ID, "保存校本课程《"+course.Title+"》",
		before, map[string]any{"title": course.Title, "status": course.Status, "lessonCount": course.LessonCount})
	result := copyValue(*course)
	return &result, nil
}

func normalizeOrgLessons(lessons []education.Lesson) []education.Lesson {
	result := make([]education.Lesson, 0, len(lessons))
	for index, lesson := range lessons {
		title := strings.TrimSpace(lesson.Title)
		if title == "" {
			continue
		}
		lesson.ID = firstNonEmpty(strings.TrimSpace(lesson.ID), idgen.New("lsn"))
		lesson.Title = truncateRunes(title, 80)
		lesson.Summary = truncateRunes(strings.TrimSpace(lesson.Summary), 300)
		lesson.Content = truncateRunes(strings.TrimSpace(lesson.Content), 2000)
		lesson.VideoURL = strings.TrimSpace(lesson.VideoURL)
		lesson.Sort = index + 1
		if lesson.Duration < 0 {
			lesson.Duration = 0
		}
		result = append(result, lesson)
	}
	return result
}

func (s *Service) OrgAssignments(actor identity.Actor) []education.Assignment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.Assignment, 0)
	teacherClasses := s.teacherClassIDsLocked(actor)
	for _, assignment := range s.assignments {
		if assignment.OrganizationID == actor.OrganizationID {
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
	Assignment education.Assignment            `json:"assignment"`
	Submission *education.AssignmentSubmission `json:"submission,omitempty"`
}

// StudentAssignments lists only assignments from classes the student belongs to
// in their own organization, together with the student's latest submission.
func (s *Service) StudentAssignments(userID string) []StudentAssignmentView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user := s.users[userID]
	if user == nil || strings.TrimSpace(user.OrganizationID) == "" {
		return []StudentAssignmentView{}
	}
	member := s.orgMemberLocked(user.OrganizationID, userID)
	if member == nil || member.Status != identity.StatusActive {
		return []StudentAssignmentView{}
	}
	classSet := make(map[string]bool, len(member.ClassIDs))
	for _, classID := range member.ClassIDs {
		classSet[classID] = true
	}
	assignments := make([]education.Assignment, 0)
	for _, assignment := range s.assignments {
		if assignment.OrganizationID == user.OrganizationID && classSet[assignment.ClassID] {
			assignments = append(assignments, copyValue(*assignment))
		}
	}
	sort.SliceStable(assignments, func(i, j int) bool { return assignments[i].CreatedAt.After(assignments[j].CreatedAt) })
	result := make([]StudentAssignmentView, 0, len(assignments))
	for _, assignment := range assignments {
		view := StudentAssignmentView{Assignment: assignment}
		for _, submission := range s.assignmentSubmissions {
			if submission.AssignmentID == assignment.ID && submission.StudentID == userID {
				item := copyValue(*submission)
				view.Submission = &item
				break
			}
		}
		result = append(result, view)
	}
	return result
}

type StudentSubmissionInput struct {
	WorkID  string `json:"workId"`
	Content string `json:"content"`
}

// SubmitAssignment is idempotent per student and assignment: resubmitting
// updates the existing record and returns it to the review queue.
func (s *Service) SubmitAssignment(userID, assignmentID string, input StudentSubmissionInput) (*education.AssignmentSubmission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive || user.OrganizationID == "" {
		return nil, apperr.Forbidden("仅机构学生可以提交作业")
	}
	member := s.orgMemberLocked(user.OrganizationID, userID)
	if member == nil || member.Status != identity.StatusActive || member.Role != identity.RoleStudent {
		return nil, apperr.Forbidden("仅机构学生可以提交作业")
	}
	assignment := s.assignments[assignmentID]
	if assignment == nil || assignment.OrganizationID != user.OrganizationID {
		return nil, apperr.NotFound("作业不存在")
	}
	if !containsString(member.ClassIDs, assignment.ClassID) {
		return nil, apperr.Forbidden("你不属于该作业所在班级")
	}
	content := truncateRunes(strings.TrimSpace(input.Content), 2000)
	workID := strings.TrimSpace(input.WorkID)
	if workID != "" {
		work := s.works[workID]
		if work == nil || work.DeletedAt != nil || work.OwnerID != userID {
			return nil, apperr.BadRequest("只能提交自己的作品")
		}
	}
	if content == "" && workID == "" {
		return nil, apperr.BadRequest("请填写提交说明或选择作品")
	}
	now := time.Now().UTC()
	var submission *education.AssignmentSubmission
	for _, existing := range s.assignmentSubmissions {
		if existing.AssignmentID == assignmentID && existing.StudentID == userID {
			submission = existing
			break
		}
	}
	if submission == nil {
		submission = &education.AssignmentSubmission{
			ID: idgen.New("sub"), AssignmentID: assignmentID, OrganizationID: user.OrganizationID,
			ClassID: assignment.ClassID, StudentID: userID, StudentName: user.Nickname, SubmittedAt: now,
		}
		s.assignmentSubmissions[submission.ID] = submission
	}
	submission.WorkID = workID
	submission.Content = content
	submission.Status = "submitted"
	submission.SubmittedAt = now
	submission.Score = 0
	submission.Feedback = ""
	submission.ReviewedAt = nil
	submission.ReviewedBy = ""
	s.refreshAssignmentSubmissionCountsLocked(assignment)
	s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "org.assignment.submit", "assignment", assignmentID, "提交作业 "+assignment.Title)
	result := copyValue(*submission)
	return &result, nil
}

type ReviewSubmissionInput struct {
	Score    int    `json:"score"`
	Feedback string `json:"feedback"`
}

func (s *Service) OrgAssignmentSubmissions(actor identity.Actor, assignmentID string) ([]education.AssignmentSubmission, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	assignment := s.assignments[assignmentID]
	if assignment == nil || assignment.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("作业不存在")
	}
	if actor.Role == identity.RoleTeacher && !s.teacherClassIDsLocked(actor)[assignment.ClassID] {
		return nil, apperr.Forbidden("只能查看自己负责班级的作业提交")
	}
	result := make([]education.AssignmentSubmission, 0)
	for _, submission := range s.assignmentSubmissions {
		if submission.AssignmentID == assignmentID && submission.OrganizationID == actor.OrganizationID {
			result = append(result, copyValue(*submission))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].SubmittedAt.After(result[j].SubmittedAt) })
	return result, nil
}

func (s *Service) ReviewAssignmentSubmission(actor identity.Actor, submissionID string, input ReviewSubmissionInput) (*education.AssignmentSubmission, error) {
	if !identity.OrgRoleCanManage(actor.Role) && actor.Role != identity.RoleTeacher {
		return nil, apperr.Forbidden("当前角色无点评权限")
	}
	if input.Score < 0 || input.Score > 100 {
		return nil, apperr.BadRequest("评分需在 0-100 之间")
	}
	feedback := strings.TrimSpace(input.Feedback)
	if feedback == "" {
		return nil, apperr.BadRequest("请填写点评内容")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	submission := s.assignmentSubmissions[submissionID]
	if submission == nil || submission.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("提交记录不存在")
	}
	if actor.Role == identity.RoleTeacher && !s.teacherClassIDsLocked(actor)[submission.ClassID] {
		return nil, apperr.Forbidden("只能点评自己负责班级的作业")
	}
	now := time.Now().UTC()
	submission.Score = input.Score
	submission.Feedback = truncateRunes(feedback, 1000)
	submission.Status = "reviewed"
	submission.ReviewedAt = &now
	submission.ReviewedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	s.addNotificationLocked(submission.StudentID, "assignment", "作业已点评", fmt.Sprintf("《%s》已点评，得分 %d。%s", s.assignments[submission.AssignmentID].Title, submission.Score, submission.Feedback), "/assignments")
	s.auditLocked(actor, "org.assignment.review", "submission", submission.ID, "点评作业提交")
	result := copyValue(*submission)
	return &result, nil
}

func (s *Service) refreshAssignmentSubmissionCountsLocked(assignment *education.Assignment) {
	submitted := 0
	for _, submission := range s.assignmentSubmissions {
		if submission.AssignmentID == assignment.ID {
			submitted++
		}
	}
	assignment.SubmittedCount = submitted
}

func (s *Service) CreateOrgAssignment(actor identity.Actor, input CreateAssignmentInput) (*education.Assignment, error) {
	if actor.Role != identity.RoleTeacher && !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无作业发布权限")
	}
	if strings.TrimSpace(input.Title) == "" {
		return nil, apperr.BadRequest("作业标题不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	class := s.classes[input.ClassID]
	if class == nil || class.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("班级不存在")
	}
	if actor.Role == identity.RoleTeacher && !s.teacherClassIDsLocked(actor)[class.ID] {
		return nil, apperr.Forbidden("只能向自己负责的班级发布作业")
	}
	dueAt := input.DueAt
	if dueAt.IsZero() {
		dueAt = time.Now().UTC().AddDate(0, 0, 7)
	}
	assignment := &education.Assignment{
		ID:             idgen.New("asg"),
		OrganizationID: actor.OrganizationID,
		ClassID:        input.ClassID,
		CourseID:       input.CourseID,
		Title:          strings.TrimSpace(input.Title),
		Description:    strings.TrimSpace(input.Description),
		DueAt:          dueAt,
		Status:         "active",
		TotalCount:     class.StudentCount,
		CreatedAt:      time.Now().UTC(),
	}
	s.assignments[assignment.ID] = assignment
	s.auditLocked(actor, "org.assignment.create", "assignment", assignment.ID, "发布作业 "+assignment.Title)
	result := copyValue(*assignment)
	return &result, nil
}

func (s *Service) OrgWorks(actor identity.Actor) []content.Work {
	s.mu.RLock()
	defer s.mu.RUnlock()
	memberUsers := map[string]bool{}
	visibleUsers := s.orgVisibleUserIDsLocked(actor)
	for _, member := range s.orgMembers {
		if member.OrganizationID == actor.OrganizationID {
			if visibleUsers != nil && !visibleUsers[member.UserID] {
				continue
			}
			memberUsers[member.UserID] = true
		}
	}
	result := make([]content.Work, 0)
	for _, work := range s.works {
		if work.DeletedAt == nil && memberUsers[work.OwnerID] {
			result = append(result, copyValue(*work))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

type OrgFeaturedWorkView struct {
	Work     content.Work              `json:"work"`
	Featured education.OrgFeaturedWork `json:"featured"`
}

func (s *Service) OrgFeaturedWorks(actor identity.Actor) []OrgFeaturedWorkView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	memberUsers := make(map[string]bool)
	visibleUsers := s.orgVisibleUserIDsLocked(actor)
	for _, member := range s.orgMembers {
		if member.OrganizationID == actor.OrganizationID && member.Status == identity.StatusActive {
			if visibleUsers != nil && !visibleUsers[member.UserID] {
				continue
			}
			memberUsers[member.UserID] = true
		}
	}
	result := make([]OrgFeaturedWorkView, 0)
	for _, featured := range s.orgFeaturedWorks {
		if featured.OrganizationID != actor.OrganizationID {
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

type OrgFeaturedWorkInput struct {
	Note string `json:"note"`
	Sort int    `json:"sort"`
}

func (s *Service) FeatureOrgWork(actor identity.Actor, workID string, input OrgFeaturedWorkInput) (*education.OrgFeaturedWork, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无作品推荐权限")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("作品不存在")
	}
	member := s.orgMemberLocked(actor.OrganizationID, work.OwnerID)
	if member == nil || member.Status != identity.StatusActive {
		return nil, apperr.Forbidden("只能推荐当前机构的成员作品")
	}
	featured := s.orgFeaturedWorks[workID]
	if featured == nil {
		featured = &education.OrgFeaturedWork{WorkID: workID, OrganizationID: actor.OrganizationID}
		s.orgFeaturedWorks[workID] = featured
	}
	featured.Note = truncateRunes(strings.TrimSpace(input.Note), 200)
	featured.Sort = input.Sort
	featured.FeaturedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	featured.FeaturedAt = time.Now().UTC()
	s.auditLocked(actor, "org.work.feature", "work", workID, "推荐校内作品《"+work.Title+"》")
	result := copyValue(*featured)
	return &result, nil
}

func (s *Service) UnfeatureOrgWork(actor identity.Actor, workID string) error {
	if !identity.OrgRoleCanManage(actor.Role) {
		return apperr.Forbidden("当前机构角色无作品推荐权限")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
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
	visibleUsers := s.orgVisibleUserIDsLocked(actor)
	allocations := make([]map[string]any, 0)
	for _, member := range s.orgMembers {
		if member.OrganizationID != actor.OrganizationID {
			continue
		}
		if visibleUsers != nil && !visibleUsers[member.UserID] {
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
		allocations = append(allocations, map[string]any{
			"userId":   user.ID,
			"name":     user.Nickname,
			"role":     member.Role,
			"balance":  account.Balance,
			"lifetime": account.LifetimeSpent,
		})
	}
	return map[string]any{
		"organizationId": organization.ID,
		"scope":          scope,
		"quotaPoints":    quotaPoints,
		"usedPoints":     usedPoints,
		"remaining":      remaining,
		"allocations":    allocations,
	}
}

type OrgAllocatePointsInput struct {
	UserID string `json:"userId"`
	Points int64  `json:"points"`
	Reason string `json:"reason"`
}

// OrgAllocatePoints moves points from the school's annual pool into a member's
// wallet. Both sides are mutated in one lock so a concurrent allocation cannot
// overspend the pool, and the user ledger plus organization audit stay aligned.
func (s *Service) OrgAllocatePoints(actor identity.Actor, input OrgAllocatePointsInput) (map[string]any, error) {
	if actor.Role != identity.RoleTeacher && !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无积分分配权限")
	}
	if input.Points <= 0 {
		return nil, apperr.BadRequest("分配积分必须大于 0")
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, apperr.BadRequest("请填写分配原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	member := s.orgMemberLocked(actor.OrganizationID, input.UserID)
	if member == nil || member.Status != identity.StatusActive {
		return nil, apperr.Forbidden("目标成员不属于当前机构或已停用")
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
		teacherAccount := s.accountLocked(actor.UserID)
		if teacherAccount.Balance < input.Points {
			return nil, apperr.InsufficientPoints(fmt.Sprintf("个人积分不足，当前余额 %d", teacherAccount.Balance))
		}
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
		return s.orgQuotaLocked(actor), nil
	}
	user := s.users[input.UserID]
	if user == nil {
		return nil, apperr.NotFound("成员账号不存在")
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
	result := s.orgQuotaLocked(actor)
	return result, nil
}

func (s *Service) orgMemberLocked(organizationID, userID string) *identity.OrgMember {
	for _, member := range s.orgMembers {
		if member.OrganizationID == organizationID && member.UserID == userID {
			return member
		}
	}
	return nil
}

func (s *Service) UpdateOrgSettings(actor identity.Actor, input UpdateOrgSettingsInput) (*identity.Organization, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无设置权限")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	if strings.TrimSpace(input.Name) != "" {
		organization.Name = strings.TrimSpace(input.Name)
	}
	organization.Contact = strings.TrimSpace(input.Contact)
	organization.Phone = strings.TrimSpace(input.Phone)
	if strings.TrimSpace(input.BrandColor) != "" {
		organization.BrandColor = strings.TrimSpace(input.BrandColor)
	}
	if input.MinorPolicy != nil {
		policy := copyValue(*input.MinorPolicy)
		if policy.DailyGenerationLimit < 0 {
			policy.DailyGenerationLimit = 0
		}
		if policy.DailyGenerationLimit > 100 {
			policy.DailyGenerationLimit = 100
		}
		organization.MinorPolicy = &policy
	}
	s.auditLocked(actor, "org.settings.update", "organization", organization.ID, "更新机构设置")
	result := copyValue(*organization)
	return &result, nil
}

func (s *Service) OrgAudit(actor identity.Actor) []any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	memberUsers := map[string]bool{}
	for _, member := range s.orgMembers {
		if member.OrganizationID == actor.OrganizationID {
			memberUsers[member.UserID] = true
		}
	}
	visibleUsers := s.orgVisibleUserIDsLocked(actor)
	result := make([]any, 0)
	for _, audit := range s.audits {
		if visibleUsers != nil && !visibleUsers[audit.ActorID] {
			continue
		}
		if strings.HasPrefix(audit.Action, "org.") && (audit.ActorID == actor.AdminID || memberUsers[audit.ActorID]) {
			result = append(result, copyValue(*audit))
		}
	}
	return result
}

// OrgLearningExport returns a tenant-scoped CSV of member progress. It is
// generated from the same dashboard view used by the UI so exports and screens
// cannot diverge, and it never includes accounts outside the organization.
func (s *Service) OrgLearningExport(actor identity.Actor) ([]byte, string, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, "", apperr.Forbidden("当前机构角色无导出权限")
	}
	s.mu.RLock()
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		s.mu.RUnlock()
		return nil, "", apperr.NotFound("机构不存在")
	}
	members := make([]identity.OrgMember, 0)
	for _, member := range s.orgMembers {
		if member.OrganizationID == actor.OrganizationID {
			members = append(members, copyValue(*member))
		}
	}
	s.mu.RUnlock()
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	_ = writer.Write([]string{"成员ID", "姓名", "角色", "状态", "班级数", "作品数", "已发布", "提交作业", "已点评作业", "积分余额", "最近登录"})
	sort.SliceStable(members, func(i, j int) bool { return members[i].CreatedAt.Before(members[j].CreatedAt) })
	for _, member := range members {
		s.mu.RLock()
		user := s.users[member.UserID]
		if user == nil {
			s.mu.RUnlock()
			continue
		}
		workCount, published := 0, 0
		for _, work := range s.works {
			if work.OwnerID == user.ID && work.DeletedAt == nil {
				workCount++
				if work.Status == content.StatusPublished {
					published++
				}
			}
		}
		account := s.accountViewLocked(user.ID)
		submittedAssignments, reviewedAssignments := 0, 0
		for _, submission := range s.assignmentSubmissions {
			if submission.StudentID != user.ID {
				continue
			}
			submittedAssignments++
			if submission.Status == "reviewed" {
				reviewedAssignments++
			}
		}
		lastLogin := ""
		if user.LastLoginAt != nil {
			lastLogin = user.LastLoginAt.In(chinaNow().Location()).Format("2006-01-02 15:04")
		}
		s.mu.RUnlock()
		_ = writer.Write([]string{
			user.ID, user.Nickname, member.Role, member.Status,
			fmt.Sprintf("%d", len(member.ClassIDs)), fmt.Sprintf("%d", workCount), fmt.Sprintf("%d", published),
			fmt.Sprintf("%d", submittedAssignments), fmt.Sprintf("%d", reviewedAssignments),
			fmt.Sprintf("%d", account.Balance), lastLogin,
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", err
	}
	return []byte(builder.String()), safeFilename(organization.Name) + "-学情.csv", nil
}
