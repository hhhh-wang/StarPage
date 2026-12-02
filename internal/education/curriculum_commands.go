package education

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

const (
	InstitutionCourseCreate   = "course.create"
	InstitutionCourseUpdate   = "course.update"
	InstitutionTemplateCreate = "template.create"
	InstitutionTemplateUpdate = "template.update"
	InstitutionTemplateUse    = "template.use"
)

type InstitutionCourseInput struct {
	Title             string     `json:"title"`
	Summary           string     `json:"summary"`
	Grade             string     `json:"grade"`
	Category          string     `json:"category"`
	Level             string     `json:"level"`
	Status            string     `json:"status"`
	CoverURL          string     `json:"coverUrl"`
	Lessons           []Lesson   `json:"lessons"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	RequestKey        string     `json:"requestKey,omitempty"`
}

type InstitutionCourseDigestInput struct {
	CourseID string
	Input    InstitutionCourseInput
}

type InstitutionTemplateDigestInput struct {
	TemplateID string
	Input      InstitutionTemplateInput
}

type CurriculumCommandResult struct {
	RequestKey string       `json:"requestKey"`
	Kind       string       `json:"kind"`
	Course     *Course      `json:"course,omitempty"`
	Template   *OrgTemplate `json:"template,omitempty"`
	Legacy     bool         `json:"legacy,omitempty"`
}

type InstitutionCurriculumCommands interface {
	UpsertInstitutionCourse(context.Context, identity.Actor, string, InstitutionCourseInput) (*Course, error)
	UpsertInstitutionTemplate(context.Context, identity.Actor, string, InstitutionTemplateInput) (*OrgTemplate, error)
	UseInstitutionTemplate(context.Context, identity.Actor, string, string) (*OrgTemplate, error)
}

type InstitutionCurriculumCommandResults interface {
	LoadInstitutionCurriculumCommandResult(context.Context, identity.Actor, string) (*CurriculumCommandResult, error)
}

func CurriculumCommandPermission(kind string) string {
	switch kind {
	case InstitutionCourseCreate, InstitutionCourseUpdate, InstitutionTemplateCreate, InstitutionTemplateUpdate:
		return "courses.write"
	case InstitutionTemplateUse:
		return "courses.read"
	default:
		return ""
	}
}

func ValidateInstitutionCurriculumResult(result CurriculumCommandResult, organizationID, key, kind, resourceID string) error {
	if organizationID == "" {
		return errors.New("institution original curriculum result organization is invalid")
	}
	if key == "" || result.RequestKey != key {
		return errors.New("institution original curriculum result request key is invalid")
	}
	if resourceID == "" {
		return errors.New("institution original curriculum result resource is invalid")
	}
	if result.Kind != kind {
		return errors.New("institution original curriculum result kind is invalid")
	}
	switch kind {
	case InstitutionCourseCreate, InstitutionCourseUpdate:
		if result.Course == nil || result.Template != nil || result.Course.ID != resourceID || result.Course.SchoolID != organizationID {
			return errors.New("institution original course result ownership is invalid")
		}
	case InstitutionTemplateCreate, InstitutionTemplateUpdate, InstitutionTemplateUse:
		if result.Template == nil || result.Course != nil || result.Template.ID != resourceID || result.Template.OrganizationID != organizationID {
			return errors.New("institution original template result ownership is invalid")
		}
	default:
		return errors.New("institution original curriculum result kind is invalid")
	}
	return nil
}

func PrepareInstitutionCourse(current Course, input InstitutionCourseInput, organizationID string, newID func() string, now time.Time) (Course, error) {
	if current.ID == "" || organizationID == "" || current.SchoolID != organizationID || now.IsZero() {
		return current, errors.New("institution course identity is invalid")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, current.UpdatedAt) {
		return current, apperr.Conflict("课程已被修改，请重新读取后核对")
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "draft"
	}
	next, err := PrepareCourse(current, CourseInput{
		SchoolID: organizationID, Title: input.Title, Summary: input.Summary,
		Grade: input.Grade, Category: input.Category, Level: input.Level,
		Status: status, CoverURL: input.CoverURL, Lessons: input.Lessons,
		TeacherName: current.TeacherName, TeacherTitle: current.TeacherTitle, Featured: current.Featured,
	}, newID, now)
	if err != nil {
		return current, apperr.BadRequest(err.Error())
	}
	return next, nil
}

func PrepareInstitutionTemplateCommand(current OrgTemplate, input InstitutionTemplateInput, organizationID string, now time.Time) (OrgTemplate, error) {
	if current.ID == "" || organizationID == "" || current.OrganizationID != organizationID || current.UsageCount < 0 || now.IsZero() {
		return current, errors.New("institution template identity is invalid")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, current.UpdatedAt) {
		return current, apperr.Conflict("模板已被修改，请重新读取后核对")
	}
	next, err := PrepareInstitutionTemplate(current, input, now)
	if err != nil {
		return current, apperr.BadRequest(err.Error())
	}
	return next, nil
}

func PrepareInstitutionTemplateUse(current OrgTemplate, organizationID string) (OrgTemplate, error) {
	if current.ID == "" || current.OrganizationID != organizationID || current.Status != "published" {
		return current, apperr.NotFound("教学内容模板不存在或未发布")
	}
	if current.UsageCount < 0 {
		return current, errors.New("institution template usage is invalid")
	}
	if current.UsageCount == math.MaxInt {
		return current, apperr.Conflict("模板使用次数已达到上限")
	}
	next := current
	next.Tags = append([]string(nil), current.Tags...)
	next.UsageCount++
	return next, nil
}
