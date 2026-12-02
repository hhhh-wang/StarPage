package education

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func requireCurriculumDomainStatus(t *testing.T, err error, status int) {
	t.Helper()
	var failure *apperr.Error
	if !errors.As(err, &failure) || failure.Status != status {
		t.Fatalf("课程模板规则未返回预期HTTP%d", status)
	}
}

func TestInstitutionCurriculumCoursePreservesIdentityStatisticsAndIndependentLessons(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond).Add(123 * time.Nanosecond)
	current := Course{ID: "course", SchoolID: "organization", TeacherName: "原教师", TeacherTitle: "原职务", Featured: true, StudentCount: 17, Rating: 4.5, CreatedAt: now.Add(-time.Hour), UpdatedAt: now}
	input := InstitutionCourseInput{Title: "  校本课程  ", Status: "published", ExpectedUpdatedAt: &now, Lessons: []Lesson{{ID: "lesson", Title: "完整课时", Duration: 8, Content: "保留作者正文"}, {Title: "新增课时", VideoURL: "/education/lesson.mp4", Duration: 5}}}
	next, err := PrepareInstitutionCourse(current, input, "organization", func() string { return "new-lesson" }, now.Add(time.Second))
	if err != nil || next.ID != current.ID || next.SchoolID != current.SchoolID || next.CreatedAt != current.CreatedAt || next.TeacherName != current.TeacherName || next.TeacherTitle != current.TeacherTitle || next.StudentCount != current.StudentCount || next.Rating != current.Rating || !next.Featured {
		t.Fatal("课程保存改写了身份或实际统计字段")
	}
	if next.Title != "校本课程" || next.Duration != 13 || next.LessonCount != 2 || next.Lessons[0].Sort != 1 || next.Lessons[1].Sort != 2 || next.Lessons[1].ID != "new-lesson" || !next.UpdatedAt.After(now) {
		t.Fatal("课程课时完整数组、顺序或原时间规则不符")
	}
	next.Lessons[0].Content = "后续改变"
	if input.Lessons[0].Content != "保留作者正文" || current.Lessons != nil {
		t.Fatal("课程准备修改了调用方正文或原课程")
	}
}

func TestInstitutionCurriculumCourseRejectsStaleVersionAndIncompletePublishedLesson(t *testing.T) {
	now := time.Now().UTC()
	current := Course{ID: "course", SchoolID: "organization", CreatedAt: now.Add(-time.Hour), UpdatedAt: now}
	stale := now.Add(-time.Second)
	_, err := PrepareInstitutionCourse(current, InstitutionCourseInput{Title: "课程", ExpectedUpdatedAt: &stale}, "organization", func() string { return "lesson" }, now)
	requireCurriculumDomainStatus(t, err, 409)
	_, err = PrepareInstitutionCourse(current, InstitutionCourseInput{Title: "课程", Status: "published", Lessons: []Lesson{{Title: "未完成课时"}}}, "organization", func() string { return "lesson" }, now)
	requireCurriculumDomainStatus(t, err, 400)
	if _, err := PrepareInstitutionCourse(current, InstitutionCourseInput{Title: "课程"}, "another-organization", func() string { return "lesson" }, now); err == nil {
		t.Fatal("课程准备允许借用另一机构归属")
	}
}

func TestInstitutionCurriculumTemplateUpdatePreservesUsageAndCreator(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond).Add(456 * time.Nanosecond)
	current := OrgTemplate{ID: "template", OrganizationID: "organization", CreatedBy: "原创建者", CreatedAt: now.Add(-time.Hour), UpdatedAt: now, UsageCount: 12, Tags: []string{"原标签"}}
	input := InstitutionTemplateInput{Title: "原正文的新版本", Type: "worksheet", Status: "published", Content: "完整模板正文", Tags: []string{" 教学 ", "教学"}, ExpectedUpdatedAt: &now}
	next, err := PrepareInstitutionTemplateCommand(current, input, "organization", now.Add(time.Second))
	if err != nil || next.ID != current.ID || next.OrganizationID != current.OrganizationID || next.CreatedBy != current.CreatedBy || next.CreatedAt != current.CreatedAt || next.UsageCount != 12 || !reflect.DeepEqual(next.Tags, []string{"教学"}) || !next.UpdatedAt.After(now) {
		t.Fatal("模板修改丢失创建者、计数或原内容版本")
	}
	next.Tags[0] = "后续修改"
	if input.Tags[0] != " 教学 " || current.Tags[0] != "原标签" {
		t.Fatal("模板修改共享了调用方标签数组")
	}
}

func TestInstitutionCurriculumTemplateUseHasNoContentVersionMutationAndChecksOverflow(t *testing.T) {
	now := time.Now().UTC()
	current := OrgTemplate{ID: "template", OrganizationID: "organization", Status: "published", Content: "原教学正文", UpdatedAt: now, CreatedAt: now, UsageCount: 41, Tags: []string{"教学"}}
	next, err := PrepareInstitutionTemplateUse(current, "organization")
	if err != nil || next.UsageCount != 42 || next.UpdatedAt != now || next.Content != current.Content || current.UsageCount != 41 {
		t.Fatal("模板使用改写正文版本或原计数")
	}
	next.Tags[0] = "后续修改"
	if current.Tags[0] != "教学" {
		t.Fatal("模板使用结果共享原标签数组")
	}
	current.Status = "archived"
	_, err = PrepareInstitutionTemplateUse(current, "organization")
	requireCurriculumDomainStatus(t, err, 404)
	current.Status, current.UsageCount = "published", math.MaxInt
	_, err = PrepareInstitutionTemplateUse(current, "organization")
	requireCurriculumDomainStatus(t, err, 409)
}
