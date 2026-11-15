package education

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func TestInstitutionCommandClassAndAssignmentPreserveInputAndTime(t *testing.T) {
	now := time.Date(2026, 11, 16, 1, 2, 3, 123456000, time.UTC)
	input := InstitutionClassInput{Name: " 当前班级 ", Grade: " 三年级 ", TeacherID: " teacher ", CourseIDs: []string{"second", "first", "second"}}
	original := input
	original.CourseIDs = append([]string{}, input.CourseIDs...)
	class, err := PrepareInstitutionClass("school", "class", input, "当前教师", now)
	if err != nil || class.Name != "当前班级" || !reflect.DeepEqual(class.CourseIDs, []string{"second", "first"}) || !class.CreatedAt.Equal(now) || !reflect.DeepEqual(input, original) {
		t.Fatal("班级输入、原顺序或时间不正确", err)
	}
	class.CourseIDs[0] = "changed"
	if !reflect.DeepEqual(input, original) {
		t.Fatal("班级结果与输入共享课程切片")
	}
	assignment, err := PrepareInstitutionAssignment("school", "assignment", InstitutionAssignmentInput{ClassID: " class ", Title: " 作业 "}, 3, now)
	if err != nil || !assignment.DueAt.Equal(now.AddDate(0, 0, 7)) || assignment.TotalCount != 3 || assignment.Status != "active" || assignment.ClassID != "class" {
		t.Fatal("作业默认期限、有效人数或身份不正确", err)
	}
}

func TestInstitutionCommandReviewPreservesZeroAndRejectsOriginalVersionConflict(t *testing.T) {
	at := time.Date(2026, 11, 16, 1, 2, 3, 987654321, time.UTC)
	current := AssignmentSubmission{ID: "submitted", SubmittedAt: at, Content: "作者内容", Status: "submitted"}
	empty := ""
	input := InstitutionReviewInput{Score: 0, Feedback: " 原点评 ", ExpectedSubmittedAt: &at, ExpectedReviewedAt: &empty}
	value, changed, err := PrepareInstitutionReview(current, input, "当前教师", at.Add(-time.Second))
	if err != nil || !changed || value.Score != 0 || value.Status != "reviewed" || value.Feedback != "原点评" || value.ReviewedAt == nil || !value.ReviewedAt.After(at) || current.Status != "submitted" || current.ReviewedAt != nil || value.Content != "作者内容" {
		t.Fatal("零分、原内容、时间或输入隔离不正确", err)
	}
	input.ExpectedReviewedAt = nil
	replayed, changed, err := PrepareInstitutionReview(value, input, "后来教师", at.Add(time.Hour))
	if err != nil || changed || !reflect.DeepEqual(replayed, value) {
		t.Fatal("相同点评改变原结果", err)
	}
	wrong := at.Add(-time.Microsecond)
	input.ExpectedSubmittedAt = &wrong
	_, _, err = PrepareInstitutionReview(value, input, "当前教师", at)
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 409 {
		t.Fatal("旧提交版本没有冲突", err)
	}
}
