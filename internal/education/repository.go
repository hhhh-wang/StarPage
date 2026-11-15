package education

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type CourseQuery struct{ Grade, Category, Query, Sort string }
type StudentCourse struct {
	Course     Course           `json:"course"`
	Progress   LearningProgress `json:"progress"`
	Assigned   bool             `json:"assigned"`
	ClassNames []string         `json:"classNames"`
}
type StudentAssignment struct {
	Assignment  Assignment            `json:"assignment"`
	Submission  *AssignmentSubmission `json:"submission,omitempty"`
	ClassName   string                `json:"className"`
	CourseTitle string                `json:"courseTitle,omitempty"`
}
type InstitutionState struct {
	Organization identity.Organization
	Principal    identity.OrgAdmin
	Member       *identity.OrgMember
	Classes      []ClassGroup
	Courses      []Course
	Assignments  []Assignment
	Submissions  []AssignmentSubmission
	Templates    []OrgTemplate
	Exhibitions  []OrgExhibition
}

type Repository interface {
	LoadPublicCourses(context.Context, CourseQuery) ([]Course, error)
	LoadPublicCourse(context.Context, string) (*Course, error)
	LoadAdminCourses(context.Context, identity.Actor) ([]Course, error)
	LoadInstitution(context.Context, identity.Actor, string) (*InstitutionState, error)
	LoadStudentCourses(context.Context, string) ([]StudentCourse, error)
	LoadStudentAssignments(context.Context, string) ([]StudentAssignment, error)
	LoadLearningCourse(context.Context, string, string) (*StudentCourse, error)
	LoadProgress(context.Context, string, string) (*LearningProgress, error)
	LoadConsultations(context.Context, identity.Actor) ([]Consultation, error)
}

type ProgressRecord struct {
	UserID, CourseID, LessonID string
	CompletedAt                time.Time
}
