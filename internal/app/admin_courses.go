package app

import (
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type AdminCourseRow struct {
	Course     education.Course `json:"course"`
	SchoolName string           `json:"schoolName"`
}

type AdminCourseInput = education.CourseInput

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
		if schoolID == "public" && course.SchoolID != "" || schoolID != "" && schoolID != "public" && course.SchoolID != schoolID {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(course.ID+" "+course.Title+" "+course.Summary+" "+course.TeacherName+" "+course.Category), query) {
			continue
		}
		schoolName := ""
		if course.SchoolID != "" {
			schoolName = "机构记录不可用"
		}
		if organization := s.organizations[course.SchoolID]; organization != nil {
			schoolName = organization.Name
		}
		view := copyValue(*course)
		outline := education.PublishedCourse(view, false)
		view.LessonCount = outline.LessonCount
		view.Duration = outline.Duration
		result = append(result, AdminCourseRow{Course: view, SchoolName: schoolName})
	}
	sort.Slice(result, func(i, j int) bool {
		if !result[i].Course.UpdatedAt.Equal(result[j].Course.UpdatedAt) {
			return result[i].Course.UpdatedAt.After(result[j].Course.UpdatedAt)
		}
		return result[i].Course.ID < result[j].Course.ID
	})
	return result
}

func (s *Service) UpsertAdminCourse(actor identity.Actor, courseID string, input AdminCourseInput) (*education.Course, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "courses.write")
	if err != nil {
		return nil, err
	}
	if schoolID := strings.TrimSpace(input.SchoolID); schoolID != "" {
		if s.organizations[schoolID] == nil || s.organizations[schoolID].Status != identity.StatusActive {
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
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, course.UpdatedAt) {
		return nil, apperr.Conflict("课程已被修改，请重新读取后核对")
	}
	next, err := education.PrepareCourse(*course, input, func() string { return idgen.New("lsn") }, now)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if courseID != "" && next.SchoolID != course.SchoolID && s.courseReferencedLocked(courseID) {
		return nil, apperr.Conflict("课程已有班级、作业或学习记录引用，不能更改来源")
	}
	retained := map[string]bool{}
	for _, lesson := range next.Lessons {
		retained[lesson.ID] = true
		for _, other := range s.courses {
			if other.ID != course.ID {
				for _, existing := range other.Lessons {
					if lesson.ID == existing.ID {
						return nil, apperr.Conflict("课时 ID 已属于其他课程")
					}
				}
			}
		}
	}
	for _, progress := range s.courseLessonProgress {
		for lessonID := range progress[courseID] {
			if !retained[lessonID] {
				for _, old := range course.Lessons {
					if old.ID == lessonID {
						return nil, apperr.Conflict("课时已有学习记录，不能直接删除；可归档课程")
					}
				}
			}
		}
	}
	*course = next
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
	actor, err := s.contentAdminActorLocked(actor, "courses.write")
	if err != nil {
		return err
	}
	course := s.courses[courseID]
	if course == nil {
		return apperr.NotFound("课程不存在")
	}
	if s.courseReferencedLocked(courseID) {
		return apperr.Conflict("课程已有班级、作业或学习记录引用，不能删除；可归档")
	}
	delete(s.courses, courseID)
	s.auditLocked(actor, "admin.course.delete", "course", courseID, "删除课程《"+course.Title+"》")
	s.markDirtyLocked()
	return nil
}

func (s *Service) courseReferencedLocked(courseID string) bool {
	for _, class := range s.classes {
		if containsString(class.CourseIDs, courseID) {
			return true
		}
	}
	for _, assignment := range s.assignments {
		if assignment.CourseID == courseID {
			return true
		}
	}
	for _, progress := range s.courseLessonProgress {
		if len(progress[courseID]) > 0 {
			return true
		}
	}
	return false
}

type AdminCourseStatusInput struct {
	Status            string     `json:"status"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
}

func (s *Service) SetAdminCourseStatus(actor identity.Actor, courseID string, input AdminCourseStatusInput) (*education.Course, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "courses.write")
	if err != nil {
		return nil, err
	}
	current := s.courses[courseID]
	if current == nil {
		return nil, apperr.NotFound("课程不存在")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, current.UpdatedAt) {
		return nil, apperr.Conflict("课程已被修改，请重新读取")
	}
	if input.Status != "published" && input.Status != "draft" && input.Status != "archived" {
		return nil, apperr.BadRequest("课程状态无效")
	}
	if input.Status != "published" {
		next := copyValue(*current)
		next.Status = input.Status
		next.UpdatedAt = timestamp.Next(current.UpdatedAt, time.Now().UTC())
		s.courses[courseID] = &next
		s.auditChangeLocked(actor, "admin.course.status", "course", courseID, "变更课程状态", map[string]any{"status": current.Status}, map[string]any{"status": next.Status})
		result := copyValue(next)
		return &result, nil
	}
	if input.Status == "published" && current.SchoolID != "" {
		org := s.organizations[current.SchoolID]
		if org == nil || org.Status != identity.StatusActive {
			return nil, apperr.Conflict("所属机构不可用，不能上架")
		}
	}
	for _, lesson := range current.Lessons {
		if strings.TrimSpace(lesson.ID) == "" {
			return nil, apperr.Conflict("旧课时缺少标识，请先编辑保存课程后再上架")
		}
	}
	_, err = education.PrepareCourse(*current, AdminCourseInput{SchoolID: current.SchoolID, Title: current.Title, Summary: current.Summary, CoverURL: current.CoverURL, Grade: current.Grade, Category: current.Category, Level: current.Level, Status: input.Status, Featured: current.Featured, TeacherName: current.TeacherName, TeacherTitle: current.TeacherTitle, Lessons: current.Lessons}, func() string { return idgen.New("lsn") }, time.Now().UTC())
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	next := copyValue(*current)
	next.Status = input.Status
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, time.Now().UTC())
	before := current.Status
	s.courses[courseID] = &next
	s.auditChangeLocked(actor, "admin.course.status", "course", courseID, "变更课程状态", map[string]any{"status": before}, map[string]any{"status": next.Status})
	result := copyValue(next)
	return &result, nil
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
