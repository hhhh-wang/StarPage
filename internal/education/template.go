package education

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type InstitutionTemplateInput struct {
	Title             string     `json:"title"`
	Type              string     `json:"type"`
	Grade             string     `json:"grade"`
	Subject           string     `json:"subject"`
	Summary           string     `json:"summary"`
	Content           string     `json:"content"`
	Tags              []string   `json:"tags"`
	Status            string     `json:"status"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	RequestKey        string     `json:"requestKey,omitempty"`
}

func PrepareInstitutionTemplate(current OrgTemplate, input InstitutionTemplateInput, now time.Time) (OrgTemplate, error) {
	next := current
	next.Title, next.Type, next.Status = strings.TrimSpace(input.Title), strings.TrimSpace(input.Type), strings.TrimSpace(input.Status)
	next.Grade, next.Subject, next.Summary, next.Content = strings.TrimSpace(input.Grade), strings.TrimSpace(input.Subject), strings.TrimSpace(input.Summary), strings.TrimSpace(input.Content)
	if next.Title == "" || utf8.RuneCountInString(next.Title) > 80 {
		return current, errors.New("模板标题需为 1–80 个字符")
	}
	if next.Type == "" {
		next.Type = "lesson-plan"
	}
	switch next.Type {
	case "lesson-plan", "activity", "worksheet", "rubric":
	default:
		return current, errors.New("模板类型无效")
	}
	if next.Status == "" {
		next.Status = "draft"
	}
	if next.Status != "draft" && next.Status != "published" && next.Status != "archived" {
		return current, errors.New("模板状态无效")
	}
	if utf8.RuneCountInString(next.Grade) > 40 || utf8.RuneCountInString(next.Subject) > 40 || utf8.RuneCountInString(next.Summary) > 400 || utf8.RuneCountInString(next.Content) > 8000 {
		return current, errors.New("年级/学科/说明/正文不得超过 40/40/400/8000 个字符")
	}
	if next.Status == "published" && next.Content == "" {
		return current, errors.New("发布模板需填写教学正文")
	}
	if len(input.Tags) > 10 {
		return current, errors.New("模板最多 10 个标签")
	}
	next.Tags = make([]string, 0, len(input.Tags))
	seen := map[string]bool{}
	for _, value := range input.Tags {
		tag := strings.TrimSpace(value)
		if tag == "" || utf8.RuneCountInString(tag) > 20 {
			return current, errors.New("模板标签需为 1–20 个字符")
		}
		if !seen[tag] {
			seen[tag] = true
			next.Tags = append(next.Tags, tag)
		}
	}
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	return next, nil
}
