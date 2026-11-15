package education

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestInstitutionClassAndAssignmentValidateWithoutDroppingFields(t *testing.T) {
	class, err := NormalizeInstitutionClass(InstitutionClassInput{Name: " 测试班 ", Grade: " 三年级 ", CourseIDs: []string{"course", " course "}})
	if err != nil || class.Name != "测试班" || !reflect.DeepEqual(class.CourseIDs, []string{"course"}) {
		t.Fatal("班级规范化错误", err)
	}
	for _, input := range []InstitutionClassInput{{Name: strings.Repeat("星", 81)}, {Name: "班级", CourseIDs: []string{""}}, {Name: "班级", Grade: strings.Repeat("星", 41)}} {
		if _, err := NormalizeInstitutionClass(input); err == nil {
			t.Fatal("班级无效字段被接收")
		}
	}
	now := time.Now().UTC()
	assignment, err := NormalizeInstitutionAssignment(InstitutionAssignmentInput{ClassID: " class ", Title: " 作业 "}, now)
	if err != nil || assignment.ClassID != "class" || !assignment.DueAt.Equal(now.AddDate(0, 0, 7)) {
		t.Fatal("默认截止或完整字段错误", err)
	}
	for _, input := range []InstitutionAssignmentInput{{ClassID: "class", Title: "作业", DueAt: now.Add(-time.Hour)}, {ClassID: "class", Title: strings.Repeat("星", 81)}, {ClassID: "class", Title: "作业", Description: strings.Repeat("星", 2001)}} {
		if _, err := NormalizeInstitutionAssignment(input, now); err == nil {
			t.Fatal("作业无效字段被接收")
		}
	}
}

func TestInstitutionTemplateAndExhibitionPrepareIndependentCopies(t *testing.T) {
	now := time.Now().UTC()
	current := OrgTemplate{Title: "原模板", Tags: []string{"原标签"}, UpdatedAt: now}
	next, err := PrepareInstitutionTemplate(current, InstitutionTemplateInput{Title: "新模板", Type: "worksheet", Status: "published", Content: "教学正文", Tags: []string{"标签", "标签"}}, now)
	if err != nil || next.Content != "教学正文" || len(next.Tags) != 1 || !next.UpdatedAt.After(current.UpdatedAt) || current.Title != "原模板" {
		t.Fatal("模板准备或版本错误", err)
	}
	for _, input := range []InstitutionTemplateInput{{Title: "模板", Status: "published"}, {Title: "模板", Tags: []string{strings.Repeat("星", 21)}}, {Title: "模板", Summary: strings.Repeat("星", 401)}} {
		if _, err := PrepareInstitutionTemplate(current, input, now); err == nil || current.Tags[0] != "原标签" {
			t.Fatal("模板错误没有保留原状态")
		}
	}
	ids := []string{"work"}
	exhibition, err := PrepareInstitutionExhibition(OrgExhibition{UpdatedAt: now}, InstitutionExhibitionInput{Title: "展映", WorkIDs: ids, CoverURL: "/cover.png", Sort: 0}, now)
	if err != nil || !exhibition.EndAt.After(exhibition.StartAt) || !exhibition.UpdatedAt.After(now) {
		t.Fatal("展映版本或时间错误", err)
	}
	ids[0] = "changed"
	if exhibition.WorkIDs[0] != "work" {
		t.Fatal("展映结果共享请求引用")
	}
	for _, input := range []InstitutionExhibitionInput{{Title: "展映", Sort: -1}, {Title: "展映", CoverURL: "//outside.invalid"}, {Title: "展映", Description: strings.Repeat("星", 501)}, {Title: "展映", StartAt: now, EndAt: now}} {
		if _, err := PrepareInstitutionExhibition(OrgExhibition{}, input, now); err == nil {
			t.Fatal("无效展映被接收")
		}
	}
}
