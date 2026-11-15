package app

import (
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type OrgCourseInput struct {
	Title             string             `json:"title"`
	Summary           string             `json:"summary"`
	Grade             string             `json:"grade"`
	Category          string             `json:"category"`
	Level             string             `json:"level"`
	Status            string             `json:"status"`
	CoverURL          string             `json:"coverUrl"`
	Lessons           []education.Lesson `json:"lessons"`
	ExpectedUpdatedAt *time.Time         `json:"expectedUpdatedAt,omitempty"`
	RequestKey        string             `json:"requestKey,omitempty"`
}

func (s *Service) UpsertOrgCourse(actor identity.Actor, courseID string, input OrgCourseInput) (*education.Course, error) {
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
	actor, err = s.orgActorLocked(actor, "courses.write")
	if err != nil {
		return nil, err
	}
	if courseID == "" {
		if operation, operationErr := s.orgOperationLocked(actor, input.RequestKey, "course.create", digest); operationErr != nil {
			return nil, operationErr
		} else if operation != nil {
			course := s.courses[operation.ResourceID]
			if course == nil || course.SchoolID != actor.OrganizationID {
				return nil, apperr.Conflict("原课程创建已完成，但当前记录不可读")
			}
			result := copyValue(*course)
			return &result, nil
		}
	}
	now := time.Now().UTC()
	course := s.courses[courseID]
	if courseID != "" && (course == nil || course.SchoolID != actor.OrganizationID) {
		return nil, apperr.NotFound("课程不存在")
	}
	action := "org.course.update"
	before := map[string]any{}
	if course == nil {
		course = &education.Course{ID: idgen.New("crs"), SchoolID: actor.OrganizationID, TeacherName: actor.DisplayName, CreatedAt: now}
		action = "org.course.create"
	} else {
		before = map[string]any{"title": course.Title, "status": course.Status, "lessonCount": course.LessonCount}
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, course.UpdatedAt) {
		return nil, apperr.Conflict("课程已被修改，请重新读取后核对")
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "draft"
	}
	next, err := education.PrepareCourse(*course, education.CourseInput{SchoolID: actor.OrganizationID, Title: input.Title, Summary: input.Summary, Grade: input.Grade, Category: input.Category, Level: input.Level, Status: status, CoverURL: input.CoverURL, TeacherName: course.TeacherName, TeacherTitle: course.TeacherTitle, Featured: course.Featured, Lessons: input.Lessons}, func() string { return idgen.New("lsn") }, now)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	retained := map[string]bool{}
	for _, lesson := range next.Lessons {
		retained[lesson.ID] = true
		for _, other := range s.courses {
			if other != nil && other.ID != course.ID {
				for _, old := range other.Lessons {
					if old.ID == lesson.ID {
						return nil, apperr.Conflict("课时 ID 已属于其他课程")
					}
				}
			}
		}
	}
	for _, progress := range s.courseLessonProgress {
		for id := range progress[courseID] {
			if !retained[id] {
				for _, old := range course.Lessons {
					if old.ID == id {
						return nil, apperr.Conflict("课时已有学习记录，不能直接删除；可归档课程")
					}
				}
			}
		}
	}
	s.courses[next.ID] = &next
	s.auditChangeLocked(actor, action, "course", next.ID, "保存校本课程《"+next.Title+"》", before, map[string]any{"title": next.Title, "status": next.Status, "lessonCount": next.LessonCount})
	if courseID == "" {
		s.recordOrgOperationLocked(actor, input.RequestKey, "course.create", digest, next.ID, "", 0)
	}
	s.markDirtyLocked()
	result := copyValue(next)
	return &result, nil
}
