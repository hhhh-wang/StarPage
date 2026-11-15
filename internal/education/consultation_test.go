package education

import (
	"strings"
	"testing"
)

func TestNormalizeConsultationValidatesAllFields(t *testing.T) {
	input := ConsultationInput{School: " 测试学校 ", Contact: " 测试联系人 ", Phone: "1" + strings.Repeat("0", 10), Needs: " 课堂需求 ", RequestKey: "request-test"}
	result, err := NormalizeConsultation(input)
	if err != nil || result.School != "测试学校" || result.Needs != "课堂需求" || input.School != " 测试学校 " {
		t.Fatal("咨询规范化错误")
	}
	for _, change := range []func(*ConsultationInput){func(v *ConsultationInput) { v.School = "" }, func(v *ConsultationInput) { v.Contact = strings.Repeat("星", 41) }, func(v *ConsultationInput) { v.Phone = "invalid" }, func(v *ConsultationInput) { v.Needs = strings.Repeat("星", 2001) }, func(v *ConsultationInput) { v.RequestKey = "bad/key" }} {
		value := input
		change(&value)
		if _, err := NormalizeConsultation(value); err == nil {
			t.Fatal("非法咨询未拒绝")
		}
	}
}

func TestPublishedCourseUsesUniqueOrderedLessons(t *testing.T) {
	course := Course{LessonCount: 99, Duration: 999, Lessons: []Lesson{{ID: "second", Sort: 2, Duration: 20}, {ID: "first", Sort: 1, Duration: 10}, {ID: "second", Sort: 3, Duration: 40}, {ID: "negative", Sort: 4, Duration: -10}, {ID: "", Duration: 50}}}
	detail := PublishedCourse(course, true)
	if detail.LessonCount != 3 || detail.Duration != 30 || detail.Lessons[0].ID != "first" {
		t.Fatal("课时统计未按实际目录生成")
	}
	detail.Lessons[0].Title = "后续修改"
	if course.Lessons[1].Title != "" || course.LessonCount != 99 {
		t.Fatal("查询修改了保存数据")
	}
	if summary := PublishedCourse(course, false); summary.Lessons != nil || summary.Duration != detail.Duration {
		t.Fatal("目录摘要和详情统计不一致")
	}
}
