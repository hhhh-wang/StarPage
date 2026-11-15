package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func learningServiceFixture() *Service {
	s := profileServiceFixture()
	s.users["owner-test"].Role = identity.RoleStudent
	s.users["owner-test"].OrganizationID = "org-test"
	s.users["other-test"] = &identity.User{ID: "other-test", Role: identity.RoleStudent, Status: identity.StatusActive, OrganizationID: "org-other"}
	s.organizations = map[string]*identity.Organization{"org-test": {ID: "org-test", Status: identity.StatusActive}, "org-other": {ID: "org-other", Status: identity.StatusActive}}
	s.orgMembers = map[string]*identity.OrgMember{"member-test": {UserID: "owner-test", OrganizationID: "org-test", Role: identity.RoleStudent, Status: identity.StatusActive, ClassIDs: []string{"class-test", "class-other"}}, "member-other": {UserID: "other-test", OrganizationID: "org-other", Role: identity.RoleStudent, Status: identity.StatusActive, ClassIDs: []string{"class-other"}}}
	s.classes = map[string]*education.ClassGroup{"class-test": {ID: "class-test", Name: "测试班级", OrganizationID: "org-test", CourseIDs: []string{"course-test", "public", "foreign"}}, "class-other": {ID: "class-other", Name: "其他班级", OrganizationID: "org-other", CourseIDs: []string{"foreign"}}}
	s.courses = map[string]*education.Course{
		"course-test": {ID: "course-test", SchoolID: "org-test", Status: "published", Title: "班级课程", Lessons: []education.Lesson{{ID: "lesson-test", Title: "课时", Content: "内容"}}},
		"public":      {ID: "public", Status: "published", Title: "公开课", Lessons: []education.Lesson{{ID: "public-lesson"}}},
		"unassigned":  {ID: "unassigned", SchoolID: "org-test", Status: "published"},
		"foreign":     {ID: "foreign", SchoolID: "org-other", Status: "published", Lessons: []education.Lesson{{ID: "foreign-lesson"}}},
		"draft":       {ID: "draft", Status: "draft"},
	}
	s.assignments = map[string]*education.Assignment{
		"assignment-test": {ID: "assignment-test", OrganizationID: "org-test", ClassID: "class-test", CourseID: "course-test", Title: "课堂作业", Status: "active", DueAt: time.Now().Add(-time.Hour)},
		"draft":           {ID: "draft", OrganizationID: "org-test", ClassID: "class-test", Status: "draft"},
		"foreign":         {ID: "foreign", OrganizationID: "org-other", ClassID: "class-other", Status: "active"},
		"bad-reference":   {ID: "bad-reference", OrganizationID: "org-test", ClassID: "class-other", Status: "active"},
	}
	s.assignmentSubmissions = map[string]*education.AssignmentSubmission{}
	s.works = map[string]*content.Work{"work-test": {ID: "work-test", OwnerID: "owner-test", Type: "video"}, "other-work": {ID: "other-work", OwnerID: "other-test"}}
	s.courseLessonProgress = map[string]map[string]map[string]time.Time{}
	s.orgAdmins = map[string]*identity.OrgAdmin{"teacher-test": {ID: "teacher-test", OrganizationID: "org-test", Role: "org_admin", Status: identity.StatusActive}}
	return s
}

func TestStudentCoursesAndPublicCoursesEnforceTenantClassBoundary(t *testing.T) {
	s := learningServiceFixture()
	public := s.Courses(CourseFilter{})
	if len(public) != 1 || public[0].ID != "public" {
		t.Fatal("公开目录暴露校本或草稿课程")
	}
	if _, err := s.Course("course-test"); err == nil {
		t.Fatal("校本课程允许匿名读取")
	}
	items, err := s.StudentCourses("owner-test")
	if err != nil || len(items) != 2 {
		t.Fatalf("学生课程范围错误：%v", err)
	}
	for _, item := range items {
		if item.Course.Lessons != nil || !item.Assigned || len(item.ClassNames) != 1 {
			t.Fatal("目录未使用正确班级摘要")
		}
	}
	for _, id := range []string{"foreign", "unassigned", "draft"} {
		if _, err := s.LearningCourse("owner-test", id); err == nil {
			t.Fatal("读取了不属于学生班级的课程")
		}
		if _, err := s.CourseProgress("owner-test", id); err == nil {
			t.Fatal("越权读取了课程进度")
		}
	}
	if _, err := s.CompleteCourseLesson("owner-test", "foreign", "foreign-lesson"); err == nil || len(s.courseLessonProgress) != 0 {
		t.Fatal("越权操作写入进度")
	}
	s.orgMembers["member-test"].Status = identity.StatusDisabled
	if _, err := s.StudentCourses("owner-test"); err == nil {
		t.Fatal("停用成员仍可读取校本目录")
	}
}

func TestCourseCompletionIdempotentAndAccountIsolated(t *testing.T) {
	s := learningServiceFixture()
	for i := 0; i < 2; i++ {
		if _, err := s.CompleteCourseLesson("owner-test", "course-test", "lesson-test"); err != nil {
			t.Fatal(err)
		}
	}
	progress, err := s.CourseProgress("owner-test", "course-test")
	if err != nil || progress.CompletedLessons != 1 || progress.ProgressPercent != 100 {
		t.Fatal("课时重复计数")
	}
	detail, err := s.LearningCourse("owner-test", "course-test")
	if err != nil {
		t.Fatal(err)
	}
	detail.Course.Lessons[0].Content = "篡改副本"
	if s.courses["course-test"].Lessons[0].Content != "内容" {
		t.Fatal("课程返回对象共享可变切片")
	}
	if _, err := s.CompleteCourseLesson("other-test", "public", "public-lesson"); err != nil {
		t.Fatal(err)
	}
	publicProgress, _ := s.CourseProgress("owner-test", "public")
	if publicProgress.CompletedLessons != 0 {
		t.Fatal("混入其他用户进度")
	}
	if result, err := s.UncompleteCourseLesson("owner-test", "course-test", "lesson-test"); err != nil || result.CompletedLessons != 0 {
		t.Fatal("无法取消完成标记")
	}
}

func TestAssignmentsRequireActiveStudentAndRealClass(t *testing.T) {
	s := learningServiceFixture()
	items := s.StudentAssignments("owner-test")
	if len(items) != 1 || items[0].ClassName != "测试班级" || items[0].CourseTitle != "班级课程" {
		t.Fatal("作业列表泄露草稿/越权班级或缺少上下文")
	}
	for _, id := range []string{"foreign", "bad-reference", "draft"} {
		if _, err := s.SubmitAssignment("owner-test", id, StudentSubmissionInput{Content: "测试说明"}); err == nil {
			t.Fatal("无效作业允许提交")
		}
	}
	s.assignments["assignment-test"].Status = "closed"
	if _, err := s.SubmitAssignment("owner-test", "assignment-test", StudentSubmissionInput{Content: "测试说明"}); err == nil {
		t.Fatal("关闭的作业允许提交")
	}
	s.users["owner-test"].Role = identity.RoleTeacher
	if len(s.StudentAssignments("owner-test")) != 0 {
		t.Fatal("教师进入学生作业列表")
	}
	if _, err := s.SubmitAssignment("owner-test", "assignment-test", StudentSubmissionInput{Content: "测试说明"}); err == nil {
		t.Fatal("教师以学生身份提交")
	}
	if len(s.assignmentSubmissions) != 0 {
		t.Fatal("失败提交改变了状态")
	}
}

func TestSubmissionRejectsInvalidWorkAndOversizedWithoutMutation(t *testing.T) {
	s := learningServiceFixture()
	for _, input := range []StudentSubmissionInput{{WorkID: "other-work"}, {WorkID: "missing"}, {Content: strings.Repeat("星", 2001)}} {
		if _, err := s.SubmitAssignment("owner-test", "assignment-test", input); err == nil {
			t.Fatal("无效内容未拒绝")
		}
	}
	if len(s.assignmentSubmissions) != 0 || s.assignments["assignment-test"].SubmittedCount != 0 {
		t.Fatal("无效请求产生部分修改")
	}
}

func TestSubmissionConcurrentConflictAndReplayPreserveReview(t *testing.T) {
	s := learningServiceFixture()
	empty := ""
	first, err := s.SubmitAssignment("owner-test", "assignment-test", StudentSubmissionInput{WorkID: "work-test", Content: "原说明", ExpectedSubmittedAt: &empty})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ReviewAssignmentSubmission(identity.Actor{OrganizationID: "org-test", Role: "owner", AdminID: "teacher-test"}, first.ID, ReviewSubmissionInput{Score: 0, Feedback: "请继续完善"})
	if err != nil {
		t.Fatal(err)
	}
	reviewed := *s.assignmentSubmissions[first.ID]
	replay, err := s.SubmitAssignment("owner-test", "assignment-test", StudentSubmissionInput{WorkID: "work-test", Content: "原说明", ExpectedSubmittedAt: &empty})
	if err != nil || !reflect.DeepEqual(*replay, reviewed) {
		t.Fatal("重放清空了老师点评")
	}
	encoded, _ := json.Marshal(replay)
	if !strings.Contains(string(encoded), `"score":0`) {
		t.Fatal("零分未进入响应")
	}
	expected := first.SubmittedAt.Format(time.RFC3339Nano)
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, text := range []string{"修改一", "修改二"} {
		group.Add(1)
		go func(value string) {
			defer group.Done()
			_, err := s.SubmitAssignment("owner-test", "assignment-test", StudentSubmissionInput{Content: value, ExpectedSubmittedAt: &expected})
			results <- err
		}(text)
	}
	group.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
			continue
		}
		var appErr *apperr.Error
		if errors.As(err, &appErr) && appErr.Status == http.StatusConflict {
			conflicts++
		} else {
			t.Error(err)
		}
	}
	if success != 1 || conflicts != 1 || len(s.assignmentSubmissions) != 1 || s.assignments["assignment-test"].SubmittedCount != 1 {
		t.Fatal("并发改写未互斥或提交计数错误")
	}
}

func TestReviewMissingAssignmentReturnsErrorWithoutMutation(t *testing.T) {
	s := learningServiceFixture()
	s.assignmentSubmissions["orphan"] = &education.AssignmentSubmission{ID: "orphan", AssignmentID: "missing", OrganizationID: "org-test", ClassID: "class-test", Status: "submitted"}
	before := *s.assignmentSubmissions["orphan"]
	if _, err := s.ReviewAssignmentSubmission(identity.Actor{OrganizationID: "org-test", AdminID: "teacher-test", Role: "owner"}, "orphan", ReviewSubmissionInput{Score: 50, Feedback: "测试"}); err == nil {
		t.Fatal("孤立记录被点评")
	}
	if !reflect.DeepEqual(before, *s.assignmentSubmissions["orphan"]) {
		t.Fatal("失败点评修改记录")
	}
}
