package app

import (
	"encoding/csv"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func testCourseInput() AdminCourseInput {
	return AdminCourseInput{Title: "课程测试", Status: "published", TeacherName: "测试教师", Lessons: []education.Lesson{{ID: "lesson-test", Title: "第一课", Content: "教学内容", Duration: 30}}}
}

func TestAdminCourseValidatesAllBeforeCommitting(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	created, err := s.UpsertAdminCourse(actor, "", testCourseInput())
	if err != nil {
		t.Fatal(err)
	}
	before := copyValue(*s.courses[created.ID])
	audits := len(s.audits)
	input := testCourseInput()
	input.Title = "不得先更新"
	input.Lessons[0].Title = ""
	_, err = s.UpsertAdminCourse(actor, created.ID, input)
	adminStatus(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(before, *s.courses[created.ID]) || len(s.audits) != audits {
		t.Fatal("失败保存留下部分修改")
	}
	old := time.Time{}
	input = testCourseInput()
	input.ExpectedUpdatedAt = &old
	_, err = s.UpsertAdminCourse(actor, created.ID, input)
	adminStatus(t, err, http.StatusConflict)
	input.ExpectedUpdatedAt = &created.UpdatedAt
	input.Title = "新标题"
	saved, err := s.UpsertAdminCourse(actor, created.ID, input)
	if err != nil || saved.Title != "新标题" {
		t.Fatal("合法版本未保存")
	}
	saved.Lessons[0].Content = "changed"
	if s.courses[created.ID].Lessons[0].Content == "changed" {
		t.Fatal("返回课时别名泄露")
	}
}

func TestAdminCourseSourceAndLearningReferencesProtected(t *testing.T) {
	for _, reference := range []string{"class", "assignment", "progress"} {
		t.Run(reference, func(t *testing.T) {
			s, actor := adminAccountsFixture(t)
			course, err := s.UpsertAdminCourse(actor, "", testCourseInput())
			if err != nil {
				t.Fatal(err)
			}
			s.organizations["org"] = &identity.Organization{ID: "org", Status: identity.StatusActive}
			switch reference {
			case "class":
				s.classes["class"] = &education.ClassGroup{ID: "class", CourseIDs: []string{course.ID}}
			case "assignment":
				s.assignments["assignment"] = &education.Assignment{CourseID: course.ID}
			case "progress":
				s.courseLessonProgress["student"] = map[string]map[string]time.Time{course.ID: {"lesson-test": time.Now()}}
			}
			input := testCourseInput()
			input.SchoolID = "org"
			_, err = s.UpsertAdminCourse(actor, course.ID, input)
			adminStatus(t, err, http.StatusConflict)
			adminStatus(t, s.DeleteAdminCourse(actor, course.ID), http.StatusConflict)
			if reference == "progress" {
				input = testCourseInput()
				input.Status = "draft"
				input.Lessons = []education.Lesson{}
				_, err = s.UpsertAdminCourse(actor, course.ID, input)
				adminStatus(t, err, http.StatusConflict)
			}
			if s.courses[course.ID].SchoolID != "" || len(s.courses[course.ID].Lessons) != 1 {
				t.Fatal("保护失败产生部分变更")
			}
		})
	}
}

func TestCourseStatusChangeDoesNotOverwriteContent(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	course, err := s.UpsertAdminCourse(actor, "", testCourseInput())
	if err != nil {
		t.Fatal(err)
	}
	archived, err := s.SetAdminCourseStatus(actor, course.ID, AdminCourseStatusInput{Status: "archived", ExpectedUpdatedAt: &course.UpdatedAt})
	if err != nil || archived.Lessons[0].Content != "教学内容" {
		t.Fatal("状态修改覆盖正文")
	}
	archived.Lessons[0].Content = "changed"
	if s.courses[course.ID].Lessons[0].Content == "changed" {
		t.Fatal("状态返回共享切片")
	}
	_, err = s.SetAdminCourseStatus(actor, course.ID, AdminCourseStatusInput{Status: "published", ExpectedUpdatedAt: &course.UpdatedAt})
	adminStatus(t, err, http.StatusConflict)
	s.admins[actor.AdminID].Role = "auditor"
	_, err = s.SetAdminCourseStatus(actor, course.ID, AdminCourseStatusInput{Status: "published"})
	adminStatus(t, err, http.StatusForbidden)
}

func TestCourseQueriesDistinguishPublicAndOrphanedSchool(t *testing.T) {
	s, _ := adminAccountsFixture(t)
	s.courses["public"] = &education.Course{ID: "public", Title: "公开", Status: "published"}
	s.courses["orphan"] = &education.Course{ID: "orphan", Title: "学校", SchoolID: "missing", Status: "published"}
	rows := s.AdminCourses("", "all", "public")
	if len(rows) != 1 || rows[0].Course.ID != "public" {
		t.Fatal("公开课程过滤错误")
	}
	rows = s.AdminCourses("orphan", "all", "")
	if len(rows) != 1 || rows[0].SchoolName == "" {
		t.Fatal("孤立机构课程被显示成公共")
	}
}

func TestLearningAnalyticsDeduplicatesValidStudentsAndCourses(t *testing.T) {
	s, _ := adminAccountsFixture(t)
	now := time.Now().UTC()
	for _, id := range []string{"a", "b", "empty"} {
		s.organizations[id] = &identity.Organization{ID: id, Name: id, Status: identity.StatusActive}
	}
	s.organizations["disabled"] = &identity.Organization{ID: "disabled", Status: identity.StatusDisabled}
	s.courses["course-a"] = &education.Course{ID: "course-a", SchoolID: "a", Status: "published", Lessons: []education.Lesson{{ID: "one"}, {ID: "two"}}}
	s.courses["course-b"] = &education.Course{ID: "course-b", SchoolID: "b", Status: "published", Lessons: []education.Lesson{{ID: "b-one"}}}
	s.courses["draft"] = &education.Course{ID: "draft", SchoolID: "a", Status: "draft", Lessons: []education.Lesson{{ID: "draft"}}}
	s.classes["a1"] = &education.ClassGroup{ID: "a1", OrganizationID: "a", CourseIDs: []string{"course-a", "course-a", "course-b", "draft"}}
	s.classes["a2"] = &education.ClassGroup{ID: "a2", OrganizationID: "a", CourseIDs: []string{"course-a"}}
	s.classes["b1"] = &education.ClassGroup{ID: "b1", OrganizationID: "b", CourseIDs: []string{"course-b"}}
	for _, id := range []string{"student-a", "student-b1", "student-b2"} {
		org := "b"
		classes := []string{"b1"}
		if id == "student-a" {
			org = "a"
			classes = []string{"a1", "a2", "b1"}
		}
		s.users[id] = &identity.User{ID: id, Role: identity.RoleStudent, Status: identity.StatusActive, OrganizationID: org, CreatedAt: now.AddDate(0, 0, -100), LastLoginAt: &now}
		s.orgMembers[id] = &identity.OrgMember{ID: id, UserID: id, OrganizationID: org, Role: identity.RoleStudent, Status: identity.StatusActive, ClassIDs: classes}
	}
	s.orgMembers["duplicate"] = &identity.OrgMember{UserID: "student-a", OrganizationID: "a", Role: identity.RoleStudent, Status: identity.StatusActive, ClassIDs: []string{"a2"}}
	s.orgMembers["missing"] = &identity.OrgMember{UserID: "missing", OrganizationID: "a", Role: identity.RoleStudent, Status: identity.StatusActive}
	s.users["teacher"] = &identity.User{ID: "teacher", Role: identity.RoleTeacher, OrganizationID: "a", Status: identity.StatusActive}
	s.orgMembers["teacher"] = &identity.OrgMember{UserID: "teacher", OrganizationID: "a", Role: identity.RoleTeacher, Status: identity.StatusActive, ClassIDs: []string{"a1"}}
	s.courseLessonProgress["student-a"] = map[string]map[string]time.Time{"course-a": {"one": now, "removed": now}, "course-b": {"b-one": now}}
	for _, id := range []string{"student-b1", "student-b2"} {
		s.courseLessonProgress[id] = map[string]map[string]time.Time{"course-b": {"b-one": now}}
	}
	report := s.AdminLearningAnalytics()
	if report.Organizations != 3 || report.Students != 3 || report.Teachers != 1 || report.ActiveWeek != 3 || report.CompletionRate != 83.3 {
		t.Fatalf("汇总不正确：%+v", report)
	}
	for _, row := range report.Rows {
		if row.OrganizationID == "a" && row.CompletionRate != 50 {
			t.Fatal("重复分配或过期课时扭曲了完成率")
		}
	}
}

func TestLearningExportPermissionAndCSVCellSafety(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.organizations["org"] = &identity.Organization{ID: "org", Name: "=1+1", Code: "@test", Status: identity.StatusActive}
	data, _, err := s.AdminLearningExport(actor)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil || rows[1][1] != "'=1+1" || rows[1][2] != "'@test" {
		t.Fatal("导出公式单元格未转为文本")
	}
	s.admins[actor.AdminID].Role = "auditor"
	_, _, err = s.AdminLearningExport(actor)
	adminStatus(t, err, http.StatusForbidden)
}
