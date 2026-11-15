package education

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type InstitutionClassInput struct {
	Name       string   `json:"name"`
	Grade      string   `json:"grade"`
	TeacherID  string   `json:"teacherId"`
	CourseIDs  []string `json:"courseIds"`
	RequestKey string   `json:"requestKey,omitempty"`
}

type InstitutionAssignmentInput struct {
	ClassID     string    `json:"classId"`
	CourseID    string    `json:"courseId"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	DueAt       time.Time `json:"dueAt"`
	RequestKey  string    `json:"requestKey,omitempty"`
}

func NormalizeInstitutionClass(input InstitutionClassInput) (InstitutionClassInput, error) {
	input.Name, input.Grade, input.TeacherID = strings.TrimSpace(input.Name), strings.TrimSpace(input.Grade), strings.TrimSpace(input.TeacherID)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 80 || utf8.RuneCountInString(input.Grade) > 40 {
		return input, errors.New("班级名称需为 1–80 字，年级不得超过 40 字")
	}
	if len(input.CourseIDs) > 100 {
		return input, errors.New("班级最多分配 100 门课程")
	}
	ids := make([]string, 0, len(input.CourseIDs))
	seen := map[string]bool{}
	for _, value := range input.CourseIDs {
		id := strings.TrimSpace(value)
		if id == "" {
			return input, errors.New("课程标识不能为空")
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	input.CourseIDs = ids
	return input, nil
}

func NormalizeInstitutionAssignment(input InstitutionAssignmentInput, now time.Time) (InstitutionAssignmentInput, error) {
	input.ClassID, input.CourseID = strings.TrimSpace(input.ClassID), strings.TrimSpace(input.CourseID)
	input.Title, input.Description = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	if input.ClassID == "" || input.Title == "" || utf8.RuneCountInString(input.Title) > 80 || utf8.RuneCountInString(input.Description) > 2000 {
		return input, errors.New("作业需指定班级，标题需为 1–80 字，说明不得超过 2000 字")
	}
	if input.DueAt.IsZero() {
		input.DueAt = now.AddDate(0, 0, 7)
	}
	if !input.DueAt.After(now) {
		return input, errors.New("截止时间必须晚于当前时间")
	}
	return input, nil
}
