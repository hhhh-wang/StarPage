package app

import (
	"sort"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type StudentCourseView struct {
	Course     education.Course           `json:"course"`
	Progress   education.LearningProgress `json:"progress"`
	Assigned   bool                       `json:"assigned"`
	ClassNames []string                   `json:"classNames"`
}

func (s *Service) studentClassesLocked(userID string) (*identity.User, map[string]*education.ClassGroup) {
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive || user.Role != identity.RoleStudent || user.OrganizationID == "" {
		return nil, nil
	}
	organization := s.organizations[user.OrganizationID]
	if organization == nil || organization.Status != identity.StatusActive {
		return nil, nil
	}
	member := s.orgMemberLocked(user.OrganizationID, user.ID)
	if member == nil || member.Status != identity.StatusActive || member.Role != identity.RoleStudent {
		return nil, nil
	}
	classes := map[string]*education.ClassGroup{}
	for _, id := range member.ClassIDs {
		if class := s.classes[id]; class != nil && class.OrganizationID == user.OrganizationID {
			classes[id] = class
		}
	}
	return user, classes
}

func (s *Service) canLearnCourseLocked(userID string, course *education.Course) bool {
	if course == nil || course.Status != "published" {
		return false
	}
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive {
		return false
	}
	if course.SchoolID == "" {
		return true
	}
	student, classes := s.studentClassesLocked(userID)
	if student == nil || student.OrganizationID != course.SchoolID {
		return false
	}
	for _, class := range classes {
		if containsString(class.CourseIDs, course.ID) {
			return true
		}
	}
	return false
}

func (s *Service) StudentCourses(userID string) ([]StudentCourseView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, classes := s.studentClassesLocked(userID)
	if user == nil {
		return nil, apperr.Forbidden("当前账号没有有效的机构学生身份")
	}
	result := []StudentCourseView{}
	for _, course := range s.courses {
		if !s.canLearnCourseLocked(userID, course) {
			continue
		}
		names := []string{}
		for _, class := range classes {
			if containsString(class.CourseIDs, course.ID) {
				names = append(names, class.Name)
			}
		}
		sort.Strings(names)
		progress := education.CourseProgress(*course, s.courseLessonProgress[userID][course.ID])
		summary := education.PublishedCourse(*course, false)
		result = append(result, StudentCourseView{Course: summary, Progress: progress, Assigned: len(names) > 0, ClassNames: names})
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

func (s *Service) LearningCourse(userID, courseID string) (*StudentCourseView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	course := s.courses[courseID]
	if !s.canLearnCourseLocked(userID, course) {
		return nil, apperr.NotFound("课程不存在或当前账号无学习权限")
	}
	_, classes := s.studentClassesLocked(userID)
	names := []string{}
	for _, class := range classes {
		if containsString(class.CourseIDs, course.ID) {
			names = append(names, class.Name)
		}
	}
	sort.Strings(names)
	progress := education.CourseProgress(*course, s.courseLessonProgress[userID][course.ID])
	detail := education.PublishedCourse(*course, true)
	return &StudentCourseView{Course: detail, Progress: progress, Assigned: len(names) > 0, ClassNames: names}, nil
}
