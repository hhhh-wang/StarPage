package education

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type InstitutionReviewInput struct {
	Score               int        `json:"score"`
	Feedback            string     `json:"feedback"`
	ExpectedSubmittedAt *time.Time `json:"expectedSubmittedAt,omitempty"`
	ExpectedReviewedAt  *string    `json:"expectedReviewedAt,omitempty"`
	RequestKey          string     `json:"requestKey,omitempty"`
}

type InstitutionFeaturedInput struct {
	Note       string `json:"note"`
	Sort       int    `json:"sort"`
	RequestKey string `json:"requestKey,omitempty"`
}

type InstitutionSettingsInput = identity.OrgSettingsInput

type InstitutionReviewDigestInput struct {
	SubmissionID string
	Input        InstitutionReviewInput
}

type InstitutionFeaturedDigestInput struct {
	WorkID string
	Input  InstitutionFeaturedInput
	Active bool
}

type InstitutionCommandDigest struct {
	Kind  string
	Input any
}

type InstitutionCommands interface {
	CreateInstitutionClass(context.Context, identity.Actor, InstitutionClassInput) (*ClassGroup, error)
	CreateInstitutionAssignment(context.Context, identity.Actor, InstitutionAssignmentInput) (*Assignment, error)
	SetLessonCompletion(context.Context, identity.Actor, string, string, bool) (*LearningProgress, error)
	SubmitInstitutionAssignment(context.Context, identity.Actor, string, SubmissionInput) (*AssignmentSubmission, error)
	ReviewInstitutionSubmission(context.Context, identity.Actor, string, InstitutionReviewInput) (*AssignmentSubmission, error)
	SetInstitutionFeaturedWork(context.Context, identity.Actor, string, InstitutionFeaturedInput, bool) (*OrgFeaturedWork, error)
	UpdateInstitutionSettings(context.Context, identity.Actor, InstitutionSettingsInput) (*identity.Organization, error)
}

func PrepareInstitutionClass(organizationID, id string, input InstitutionClassInput, teacherName string, now time.Time) (ClassGroup, error) {
	input, err := NormalizeInstitutionClass(input)
	if err != nil {
		return ClassGroup{}, apperr.BadRequest(err.Error())
	}
	if organizationID == "" || id == "" || now.IsZero() {
		return ClassGroup{}, errors.New("institution class identity is invalid")
	}
	return ClassGroup{ID: id, OrganizationID: organizationID, Name: input.Name, Grade: input.Grade, TeacherID: input.TeacherID, TeacherName: teacherName, CourseIDs: append([]string{}, input.CourseIDs...), CreatedAt: now}, nil
}

func PrepareInstitutionAssignment(organizationID, id string, input InstitutionAssignmentInput, students int, now time.Time) (Assignment, error) {
	input, err := NormalizeInstitutionAssignment(input, now)
	if err != nil {
		return Assignment{}, apperr.BadRequest(err.Error())
	}
	if organizationID == "" || id == "" || students < 0 || now.IsZero() {
		return Assignment{}, errors.New("institution assignment identity is invalid")
	}
	return Assignment{ID: id, OrganizationID: organizationID, ClassID: input.ClassID, CourseID: input.CourseID, Title: input.Title, Description: input.Description, DueAt: input.DueAt, Status: "active", TotalCount: students, CreatedAt: now}, nil
}

func PrepareInstitutionReview(current AssignmentSubmission, input InstitutionReviewInput, reviewer string, now time.Time) (AssignmentSubmission, bool, error) {
	input.Feedback = strings.TrimSpace(input.Feedback)
	if input.Score < 0 || input.Score > 100 || input.Feedback == "" || utf8.RuneCountInString(input.Feedback) > 1000 {
		return current, false, apperr.BadRequest("评分需为0–100，点评需为1–1000个字符")
	}
	if input.ExpectedSubmittedAt != nil && !timestamp.Matches(*input.ExpectedSubmittedAt, current.SubmittedAt) {
		return current, false, apperr.Conflict("学生已重新提交作业，请重新读取后点评")
	}
	if input.ExpectedReviewedAt != nil {
		matches := current.ReviewedAt == nil && *input.ExpectedReviewedAt == ""
		if current.ReviewedAt != nil {
			expected, err := time.Parse(time.RFC3339Nano, *input.ExpectedReviewedAt)
			matches = err == nil && timestamp.Matches(expected, *current.ReviewedAt)
		}
		if !matches {
			return current, false, apperr.Conflict("点评已被修改，请重新读取后核对")
		}
	}
	if current.Status != "submitted" && current.Status != "reviewed" {
		return current, false, apperr.Conflict("当前提交状态不能点评")
	}
	if current.Status == "reviewed" && current.Score == input.Score && current.Feedback == input.Feedback {
		return current, false, nil
	}
	previous := current.SubmittedAt
	if current.ReviewedAt != nil {
		previous = *current.ReviewedAt
	}
	at := timestamp.Next(previous, now)
	next := current
	next.Score, next.Feedback, next.Status, next.ReviewedBy, next.ReviewedAt = input.Score, input.Feedback, "reviewed", reviewer, &at
	return next, true, nil
}

func NormalizeInstitutionFeatured(input InstitutionFeaturedInput) (InstitutionFeaturedInput, error) {
	input.Note = strings.TrimSpace(input.Note)
	if input.Note == "" || utf8.RuneCountInString(input.Note) > 200 || input.Sort < 0 || input.Sort > 100000 {
		return input, apperr.BadRequest("推荐语需为1–200字，顺序需为0–100000")
	}
	return input, nil
}
