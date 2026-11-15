package orgadmin

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func overviewFixture() OverviewInput {
	now := time.Date(2026, 1, 7, 12, 0, 0, 0, time.UTC)
	login := now.Add(-time.Hour)
	user := func(id, role, organization string) *identity.User {
		return &identity.User{ID: id, Nickname: "测试成员 " + id, Role: role, OrganizationID: organization, Status: identity.StatusActive}
	}
	member := func(id, role string, classes ...string) *identity.OrgMember {
		return &identity.OrgMember{ID: "member-" + id, UserID: id, Role: role, OrganizationID: "org-test", Status: identity.StatusActive, ClassIDs: classes}
	}
	users := map[string]*identity.User{
		"teacher-a": user("teacher-a", identity.RoleTeacher, "org-test"),
		"teacher-b": user("teacher-b", identity.RoleTeacher, "org-test"),
		"student-a": user("student-a", identity.RoleStudent, "org-test"),
		"student-b": user("student-b", identity.RoleStudent, "org-test"),
		"student-c": user("student-c", identity.RoleStudent, "org-test"),
		"foreign":   user("foreign", identity.RoleStudent, "org-other"),
		"disabled":  user("disabled", identity.RoleStudent, "org-test"),
		"mismatch":  user("mismatch", identity.RoleStudent, "org-test"),
	}
	users["teacher-a"].LastLoginAt = &login
	users["disabled"].Status = identity.StatusDisabled
	members := map[string]*identity.OrgMember{
		"teacher-a": member("teacher-a", identity.RoleTeacher, "class-a"),
		"teacher-b": member("teacher-b", identity.RoleTeacher, "class-b"),
		"student-a": member("student-a", identity.RoleStudent, "class-a", "class-b", "foreign-class"),
		"student-b": member("student-b", identity.RoleStudent, "class-b"),
		"student-c": member("student-c", identity.RoleStudent),
		"duplicate": member("student-a", identity.RoleStudent, "class-a"),
		"foreign":   member("foreign", identity.RoleStudent, "class-a"),
		"disabled":  member("disabled", identity.RoleStudent, "class-a"),
		"mismatch":  member("mismatch", identity.RoleTeacher, "class-a"),
		"missing":   member("missing", identity.RoleStudent, "class-a"),
		"nil":       nil,
	}
	deleted := now.Add(-time.Hour)
	works := map[string]*content.Work{
		"student-a": {ID: "work-a", OwnerID: "student-a", Type: "book", Status: "draft", UpdatedAt: now.Add(-2 * time.Hour)},
		"student-b": {ID: "work-b", OwnerID: "student-b", Type: "video", UpdatedAt: now.AddDate(0, 0, -10)},
		"student-c": {ID: "work-c", OwnerID: "student-c", Type: "cards", UpdatedAt: now.AddDate(0, 0, -40)},
		"teacher-a": {ID: "work-teacher", OwnerID: "teacher-a", UpdatedAt: now.Add(-time.Hour)},
		"deleted":   {ID: "work-deleted", OwnerID: "student-a", UpdatedAt: now, DeletedAt: &deleted},
		"foreign":   {ID: "work-foreign", OwnerID: "foreign", UpdatedAt: now},
		"disabled":  {ID: "work-disabled", OwnerID: "disabled", UpdatedAt: now},
		"nil":       nil,
	}
	assignments := map[string]*education.Assignment{
		"assignment-a": {ID: "assignment-a", OrganizationID: "org-test", ClassID: "class-a", Status: "active"},
		"assignment-b": {ID: "assignment-b", OrganizationID: "org-test", ClassID: "class-b", Status: "active"},
		"draft":        {ID: "draft", OrganizationID: "org-test", ClassID: "class-a", Status: "draft"},
		"foreign":      {ID: "foreign", OrganizationID: "org-other", ClassID: "class-a", Status: "active"},
	}
	submission := func(id, student, class, assignment, status string) *education.AssignmentSubmission {
		return &education.AssignmentSubmission{ID: id, StudentID: student, OrganizationID: "org-test", ClassID: class, AssignmentID: assignment, Status: status, SubmittedAt: now.AddDate(0, 0, -4)}
	}
	return OverviewInput{
		Organization: identity.Organization{ID: "org-test", QuotaPoints: 1000, UsedPoints: 125}, Actor: identity.Actor{OrganizationID: "org-test", Role: "org_admin"},
		Users: users, Members: members, Works: works, PublicWorks: map[string]bool{"work-a": true, "work-deleted": true}, Now: now,
		Classes: map[string]*education.ClassGroup{
			"class-a":       {ID: "class-a", OrganizationID: "org-test", TeacherID: "teacher-a", Name: "甲班", CourseIDs: []string{"school", "public", "public", "draft", "foreign"}},
			"class-b":       {ID: "class-b", OrganizationID: "org-test", TeacherID: "teacher-b", Name: "乙班", CourseIDs: []string{"public"}},
			"foreign-class": {ID: "foreign-class", OrganizationID: "org-other", CourseIDs: []string{"foreign"}}, "nil": nil,
		},
		Courses: map[string]*education.Course{
			"school":  {ID: "school", SchoolID: "org-test", Status: "published", Lessons: []education.Lesson{{ID: "lesson-a"}, {ID: "lesson-b"}}},
			"public":  {ID: "public", Status: "published", Lessons: []education.Lesson{{ID: "public-lesson"}}},
			"draft":   {ID: "draft", SchoolID: "org-test", Status: "draft", Lessons: []education.Lesson{{ID: "draft-lesson"}}},
			"foreign": {ID: "foreign", SchoolID: "org-other", Status: "published", Lessons: []education.Lesson{{ID: "foreign-lesson"}}}, "nil": nil,
		},
		Completed: map[string]map[string]map[string]time.Time{
			"student-a": {"school": {"lesson-a": now.AddDate(0, 0, -3), "removed-lesson": now}, "public": {"public-lesson": now.Add(-2 * time.Hour)}, "foreign": {"foreign-lesson": now}},
			"student-b": {"public": {"public-lesson": now.AddDate(0, 0, -5)}},
			"teacher-a": {"school": {"lesson-a": now}},
		},
		Assignments: assignments,
		Submissions: map[string]*education.AssignmentSubmission{
			"a":       submission("submission-a", "student-a", "class-a", "assignment-a", "reviewed"),
			"b":       submission("submission-b", "student-a", "class-b", "assignment-b", "submitted"),
			"c":       submission("submission-c", "student-b", "class-b", "assignment-b", "reviewed"),
			"orphan":  submission("orphan", "student-a", "class-a", "missing", "reviewed"),
			"draft":   submission("draft", "student-a", "class-a", "draft", "submitted"),
			"foreign": submission("foreign", "student-a", "class-a", "foreign", "reviewed"),
			"nil":     nil,
		},
	}
}

func TestOverviewUsesEffectiveMembersAndAssignedLessons(t *testing.T) {
	input := overviewFixture()
	result := BuildOverview(input)
	if result.TeacherCount != 2 || result.StudentCount != 3 || result.ClassCount != 2 || result.CourseCount != 2 || result.WorkCount != 4 || result.Published != 1 {
		t.Fatal("概览包含重复、无效或跨机构成员，或课程与作品统计不正确")
	}
	if result.CompletionRate != 83.3 || result.LearningStudents != 2 {
		t.Fatalf("完成率应按有已分配课时的学生去重平均：%.1f", result.CompletionRate)
	}
	if result.ActiveToday != 2 || result.ActiveWeek != 3 || result.ActiveMonth != 3 {
		t.Fatal("有效活动记录的时间窗口计数错误")
	}
	if result.PointsQuota != 1000 || result.PointsUsed != 125 || result.Scope != "organization" {
		t.Fatal("机构范围或配额不正确")
	}
	if len(result.ClassActivity) != 2 || result.ClassActivity[0].ClassID != "class-a" || result.ClassActivity[1].ClassID != "class-b" {
		t.Fatal("班级范围或稳定顺序不正确")
	}
	a, b := result.ClassActivity[0], result.ClassActivity[1]
	if a.StudentCount != 1 || a.TotalLessons != 3 || a.CompletedLessons != 2 || a.SubmittedAssignments != 1 || a.ReviewedAssignments != 1 || b.StudentCount != 2 || b.TotalLessons != 2 || b.CompletedLessons != 2 || b.SubmittedAssignments != 2 || b.ReviewedAssignments != 1 {
		t.Fatal("班级分配、过期学习记录、零分点评或孤立提交未按实际边界统计")
	}
	encoded, err := json.Marshal(result)
	if err != nil || strings.Contains(string(encoded), "lastLogin") || strings.Contains(string(encoded), "MemberLearning") {
		t.Fatal("概览响应泄漏内部导出成员记录")
	}
}

func TestTeacherOverviewRestrictsAssignedClassesAndSelf(t *testing.T) {
	input := overviewFixture()
	input.Actor = identity.Actor{OrganizationID: "org-test", UserID: "teacher-a", Role: identity.RoleTeacher}
	result := BuildOverview(input)
	if result.Scope != "classes" || result.TeacherCount != 1 || result.StudentCount != 1 || result.ClassCount != 1 || result.CourseCount != 2 || result.WorkCount != 2 || result.CompletionRate != 66.7 || result.LearningStudents != 1 {
		t.Fatal("教师概览泄漏其他班级或未正确计算班级可学课程")
	}
	if len(result.Members) != 2 || result.ClassActivity[0].ClassID != "class-a" || result.ClassActivity[0].SubmittedAssignments != 1 {
		t.Fatal("教师成员/提交范围不正确")
	}
	input.Members["teacher-a"].ClassIDs = nil
	input.Classes["class-a"].TeacherID = "teacher-b"
	result = BuildOverview(input)
	if result.ClassCount != 0 || result.StudentCount != 0 || result.WorkCount != 1 || result.CourseCount != 0 || result.CompletionRate != 0 {
		t.Fatal("未任课教师仍能读取班级学生数据")
	}
}

func TestOverviewIgnoresFutureActivityAndOrdersEqualUpdates(t *testing.T) {
	input := overviewFixture()
	future := input.Now.Add(time.Hour)
	input.Users["teacher-a"].LastLoginAt = &future
	input.Works["teacher-a"].UpdatedAt = future
	input.Works["student-a"].UpdatedAt = future
	input.Submissions["a"].SubmittedAt = future
	input.Submissions["b"].SubmittedAt = future
	input.Completed["student-a"]["public"]["public-lesson"] = future
	result := BuildOverview(input)
	if result.ActiveToday != 0 || result.ActiveWeek != 2 || result.ActiveMonth != 2 {
		t.Fatal("未来时间或无效登录记录污染活跃计数")
	}
	if result.RecentWorks[0].ID != "work-a" || result.RecentWorks[1].ID != "work-teacher" {
		t.Fatal("相同更新时间没有使用稳定 ID 顺序")
	}
	before := BuildOverview(input)
	after := BuildOverview(input)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("相同输入的报告顺序不稳定")
	}
}

func TestOverviewEmptyAndRecentWorksLimit(t *testing.T) {
	empty := BuildOverview(OverviewInput{Organization: identity.Organization{ID: "empty"}, Now: time.Now()})
	if empty.RecentWorks == nil || empty.ClassActivity == nil || empty.CompletionRate != 0 || empty.StudentCount != 0 {
		t.Fatal("空机构没有返回可辨认的零状态与空列表")
	}
	input := overviewFixture()
	for index := 0; index < 10; index++ {
		id := "extra-" + string(rune('a'+index))
		input.Works[id] = &content.Work{ID: id, OwnerID: "student-a", UpdatedAt: input.Now}
	}
	result := BuildOverview(input)
	if len(result.RecentWorks) != 6 || result.WorkCount != 14 || result.RecentWorks[0].ID != "extra-a" {
		t.Fatal("最近作品截断改变总数或缺少稳定排序")
	}
}
