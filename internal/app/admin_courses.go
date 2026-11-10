package app

import (
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type AdminCourseRow struct {
	Course     education.Course `json:"course"`
	SchoolName string           `json:"schoolName"`
}

type AdminCourseInput struct {
	SchoolID     string             `json:"schoolId"`
	Title        string             `json:"title"`
	Summary      string             `json:"summary"`
	CoverURL     string             `json:"coverUrl"`
	Grade        string             `json:"grade"`
	Category     string             `json:"category"`
	Level        string             `json:"level"`
	Status       string             `json:"status"`
	Featured     bool               `json:"featured"`
	TeacherName  string             `json:"teacherName"`
	TeacherTitle string             `json:"teacherTitle"`
	Lessons      []education.Lesson `json:"lessons"`
}

func (s *Service) AdminCourses(query, status, schoolID string) []AdminCourseRow {
	query = strings.ToLower(strings.TrimSpace(query))
	status = strings.TrimSpace(status)
	schoolID = strings.TrimSpace(schoolID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]AdminCourseRow, 0)
	for _, course := range s.courses {
		if status != "" && status != "all" && course.Status != status {
			continue
		}
		if schoolID != "" && course.SchoolID != schoolID {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(course.Title+" "+course.Summary+" "+course.TeacherName+" "+course.Category), query) {
			continue
		}
		schoolName := ""
		if organization := s.organizations[course.SchoolID]; organization != nil {
			schoolName = organization.Name
		}
		result = append(result, AdminCourseRow{Course: copyValue(*course), SchoolName: schoolName})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Course.UpdatedAt.After(result[j].Course.UpdatedAt) })
	return result
}

func (s *Service) UpsertAdminCourse(actor identity.Actor, courseID string, input AdminCourseInput) (*education.Course, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 80 {
		return nil, apperr.BadRequest("课程标题需为 1-80 个字符")
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "draft"
	}
	if status != "draft" && status != "published" && status != "archived" {
		return nil, apperr.BadRequest("课程状态需为 draft、published 或 archived")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if schoolID := strings.TrimSpace(input.SchoolID); schoolID != "" {
		if s.organizations[schoolID] == nil {
			return nil, apperr.NotFound("所属机构不存在")
		}
	}
	now := time.Now().UTC()
	course := s.courses[courseID]
	action := "admin.course.update"
	before := map[string]any{}
	if courseID != "" && course == nil {
		return nil, apperr.NotFound("课程不存在")
	}
	if course == nil {
		course = &education.Course{
			ID: idgen.New("crs"), CreatedAt: now,
		}
		action = "admin.course.create"
	} else {
		before = map[string]any{"title": course.Title, "status": course.Status, "schoolId": course.SchoolID, "lessonCount": course.LessonCount}
	}
	course.SchoolID = strings.TrimSpace(input.SchoolID)
	course.Title = title
	course.Summary = truncateRunes(strings.TrimSpace(input.Summary), 400)
	course.CoverURL = strings.TrimSpace(input.CoverURL)
	course.Grade = truncateRunes(strings.TrimSpace(input.Grade), 40)
	course.Category = truncateRunes(strings.TrimSpace(input.Category), 40)
	course.Level = truncateRunes(strings.TrimSpace(input.Level), 40)
	course.TeacherName = truncateRunes(strings.TrimSpace(input.TeacherName), 30)
	course.TeacherTitle = truncateRunes(strings.TrimSpace(input.TeacherTitle), 40)
	course.Status = status
	course.Featured = input.Featured
	course.Lessons = normalizeOrgLessons(input.Lessons)
	course.LessonCount = len(course.Lessons)
	course.Duration = 0
	for _, lesson := range course.Lessons {
		course.Duration += lesson.Duration
	}
	course.UpdatedAt = now
	s.courses[course.ID] = course
	s.auditChangeLocked(actor, action, "course", course.ID, "保存平台课程《"+course.Title+"》",
		before, map[string]any{"title": course.Title, "status": course.Status, "schoolId": course.SchoolID, "lessonCount": course.LessonCount})
	s.markDirtyLocked()
	result := copyValue(*course)
	return &result, nil
}

func (s *Service) DeleteAdminCourse(actor identity.Actor, courseID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	course := s.courses[courseID]
	if course == nil {
		return apperr.NotFound("课程不存在")
	}
	for _, class := range s.classes {
		if containsString(class.CourseIDs, courseID) {
			return apperr.Conflict("课程已分配给班级，不能删除；可转为归档")
		}
	}
	for _, assignment := range s.assignments {
		if assignment.CourseID == courseID {
			return apperr.Conflict("课程已有作业引用，不能删除；可转为归档")
		}
	}
	delete(s.courses, courseID)
	s.auditLocked(actor, "admin.course.delete", "course", courseID, "删除课程《"+course.Title+"》")
	s.markDirtyLocked()
	return nil
}

func (s *Service) AdminCourseSchools() []map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]map[string]string, 0, len(s.organizations))
	for _, organization := range s.organizations {
		result = append(result, map[string]string{"id": organization.ID, "name": organization.Name, "code": organization.Code})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i]["name"] < result[j]["name"] })
	return result
}
