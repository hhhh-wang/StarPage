package app

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) educationRepository() education.Repository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.educationStore
}

func (s *Service) CoursesContext(ctx context.Context, filter CourseFilter) ([]education.Course, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadPublicCourses(ctx, education.CourseQuery{Grade: filter.Grade, Category: filter.Category, Query: filter.Query, Sort: filter.Sort})
		return result, repositoryReadError(err)
	}
	return s.Courses(filter), nil
}

func (s *Service) CourseContext(ctx context.Context, id string) (*education.Course, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadPublicCourse(ctx, id)
		return result, repositoryReadError(err)
	}
	return s.Course(id)
}

func (s *Service) CourseProgressContext(ctx context.Context, userID, courseID string) (*CourseLearningProgress, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadProgress(ctx, userID, courseID)
		return result, repositoryReadError(err)
	}
	return s.CourseProgress(userID, courseID)
}

func (s *Service) StudentCoursesContext(ctx context.Context, userID string) ([]StudentCourseView, error) {
	if repository := s.educationRepository(); repository != nil {
		rows, err := repository.LoadStudentCourses(ctx, userID)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]StudentCourseView, 0, len(rows))
		for _, value := range rows {
			result = append(result, StudentCourseView{Course: value.Course, Progress: value.Progress, Assigned: value.Assigned, ClassNames: value.ClassNames})
		}
		return result, nil
	}
	return s.StudentCourses(userID)
}

func (s *Service) LearningCourseContext(ctx context.Context, userID, courseID string) (*StudentCourseView, error) {
	if repository := s.educationRepository(); repository != nil {
		value, err := repository.LoadLearningCourse(ctx, userID, courseID)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return &StudentCourseView{Course: value.Course, Progress: value.Progress, Assigned: value.Assigned, ClassNames: value.ClassNames}, nil
	}
	return s.LearningCourse(userID, courseID)
}

func (s *Service) StudentAssignmentsContext(ctx context.Context, userID string) ([]StudentAssignmentView, error) {
	if repository := s.educationRepository(); repository != nil {
		rows, err := repository.LoadStudentAssignments(ctx, userID)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]StudentAssignmentView, 0, len(rows))
		for _, value := range rows {
			result = append(result, StudentAssignmentView{Assignment: value.Assignment, Submission: value.Submission, ClassName: value.ClassName, CourseTitle: value.CourseTitle})
		}
		return result, nil
	}
	return s.StudentAssignments(userID), nil
}

func (s *Service) OrgClassesContext(ctx context.Context, actor identity.Actor) ([]education.ClassGroup, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadInstitution(ctx, actor, "classes.read")
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return result.Classes, nil
	}
	return s.OrgClasses(actor), nil
}

func (s *Service) OrgCoursesContext(ctx context.Context, actor identity.Actor) ([]education.Course, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadInstitution(ctx, actor, "courses.read")
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return result.Courses, nil
	}
	return s.OrgCourses(actor), nil
}

func (s *Service) OrgAssignmentsContext(ctx context.Context, actor identity.Actor) ([]education.Assignment, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadInstitution(ctx, actor, "classes.read")
		if err != nil {
			return nil, repositoryReadError(err)
		}
		sort.SliceStable(result.Assignments, func(i, j int) bool {
			if !result.Assignments[i].CreatedAt.Equal(result.Assignments[j].CreatedAt) {
				return result.Assignments[i].CreatedAt.After(result.Assignments[j].CreatedAt)
			}
			return result.Assignments[i].ID < result.Assignments[j].ID
		})
		return result.Assignments, nil
	}
	return s.OrgAssignments(actor), nil
}

func (s *Service) OrgTemplatesContext(ctx context.Context, actor identity.Actor, query, status string) ([]education.OrgTemplate, error) {
	if repository := s.educationRepository(); repository != nil {
		state, err := repository.LoadInstitution(ctx, actor, "courses.read")
		if err != nil {
			return nil, repositoryReadError(err)
		}
		query = strings.ToLower(strings.TrimSpace(query))
		result := make([]education.OrgTemplate, 0, len(state.Templates))
		for _, value := range state.Templates {
			if status != "" && status != "all" && value.Status != status {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(value.Title+" "+value.Subject+" "+value.Summary+" "+strings.Join(value.Tags, " ")), query) {
				continue
			}
			result = append(result, value)
		}
		return result, nil
	}
	return s.OrgTemplates(actor, query, status), nil
}

func (s *Service) OrgExhibitionsContext(ctx context.Context, actor identity.Actor) ([]education.OrgExhibition, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadInstitution(ctx, actor, "works.read")
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return result.Exhibitions, nil
	}
	return s.OrgExhibitions(actor), nil
}

func (s *Service) OrgAssignmentSubmissionsContext(ctx context.Context, actor identity.Actor, assignmentID string) ([]education.AssignmentSubmission, error) {
	if repository := s.educationRepository(); repository != nil {
		state, err := repository.LoadInstitution(ctx, actor, "submissions.review")
		if err != nil {
			return nil, repositoryReadError(err)
		}
		found := false
		for _, value := range state.Assignments {
			if value.ID == assignmentID {
				found = true
				break
			}
		}
		if !found {
			return nil, apperr.NotFound("作业不存在或当前账号无访问权限")
		}
		result := make([]education.AssignmentSubmission, 0)
		for _, value := range state.Submissions {
			if value.AssignmentID == assignmentID {
				result = append(result, value)
			}
		}
		return result, nil
	}
	return s.OrgAssignmentSubmissions(actor, assignmentID)
}

func (s *Service) AdminCoursesContext(ctx context.Context, actor identity.Actor, query, status, schoolID string) ([]AdminCourseRow, error) {
	if repository := s.educationRepository(); repository != nil {
		rows, err := repository.LoadAdminCourses(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		query = strings.ToLower(strings.TrimSpace(query))
		result := make([]AdminCourseRow, 0, len(rows))
		organizations := map[string]string{}
		for _, value := range rows {
			if status != "" && status != "all" && value.Status != status {
				continue
			}
			if schoolID == "public" && value.SchoolID != "" || schoolID != "" && schoolID != "public" && value.SchoolID != schoolID {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(value.ID+" "+value.Title+" "+value.Summary+" "+value.TeacherName+" "+value.Category), query) {
				continue
			}
			name := ""
			if value.SchoolID != "" {
				var ok bool
				name, ok = organizations[value.SchoolID]
				if !ok {
					name = "机构记录不可用"
					if identityRepository := s.identityRepository(); identityRepository != nil {
						organization, err := identityRepository.LoadOrganization(ctx, value.SchoolID)
						if err == nil {
							name = organization.Name
						} else {
							var businessError *apperr.Error
							if !errors.As(err, &businessError) || businessError.Status != 404 {
								return nil, repositoryReadError(err)
							}
						}
					}
					organizations[value.SchoolID] = name
				}
			}
			outline := education.PublishedCourse(value, false)
			value.LessonCount, value.Duration = outline.LessonCount, outline.Duration
			result = append(result, AdminCourseRow{Course: value, SchoolName: name})
		}
		sort.SliceStable(result, func(i, j int) bool {
			if !result[i].Course.UpdatedAt.Equal(result[j].Course.UpdatedAt) {
				return result[i].Course.UpdatedAt.After(result[j].Course.UpdatedAt)
			}
			return result[i].Course.ID < result[j].Course.ID
		})
		return result, nil
	}
	return s.AdminCourses(query, status, schoolID), nil
}

func (s *Service) AdminConsultationsContext(ctx context.Context, actor identity.Actor) ([]education.Consultation, error) {
	if repository := s.educationRepository(); repository != nil {
		result, err := repository.LoadConsultations(ctx, actor)
		return result, repositoryReadError(err)
	}
	return s.AdminConsultations(), nil
}
