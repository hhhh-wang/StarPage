package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func orgConsoleFixture(t *testing.T) (*Service, identity.Actor) {
	t.Helper()
	s := orgEntryServiceFixture(t)
	s.organizations["org-test"].BrandColor = "#123456"
	s.organizations["org-test"].QuotaPoints = 1000
	s.orgTemplates = map[string]*education.OrgTemplate{}
	s.orgExhibitions = map[string]*education.OrgExhibition{}
	s.orgFeaturedWorks = map[string]*education.OrgFeaturedWork{}
	s.documents = map[string]*editor.Document{"work-test": {WorkID: "work-test", Pages: []editor.Page{{ID: "page", Objects: []editor.CanvasObject{{ID: "text", Type: "text", Props: map[string]any{"text": "用户内容", "fontFamily": "KaiTi"}}}}}}}
	s.assets = map[string]*media.Asset{}
	return s, identity.Actor{AdminID: "org-admin", OrganizationID: "org-test", Role: "owner", RequestID: "org-console-test"}
}

func orgTestSecret(t *testing.T) string {
	t.Helper()
	body := make([]byte, 32)
	if _, err := rand.Read(body); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(body)
}

func requireOrgError(t *testing.T, err error, status int) {
	t.Helper()
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != status {
		t.Fatalf("错误状态不正确，预期 %d，实际 %v", status, err)
	}
}

func TestOrgConsoleMemberCreateReplayClassBoundaryAndTitle(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	input := CreateOrgMemberInput{Role: identity.RoleTeacher, Name: "新增测试教师", Title: "信息科技教师", Phone: "1" + strings.Repeat("0", 9) + "4", Password: orgTestSecret(t), ClassIDs: []string{"class-test", "class-test"}, RequestKey: "member-test-request"}
	first, err := s.CreateOrgMember(actor, input)
	if err != nil || first.Member.Title != input.Title || len(first.Member.ClassIDs) != 1 || !s.users[first.User.ID].PasswordChangeRequired {
		t.Fatal("职务/班级去重或新账号状态错误", err)
	}
	second, err := s.CreateOrgMember(actor, input)
	if err != nil || first.Member.ID != second.Member.ID || len(s.audits) != 1 {
		t.Fatal("同请求创建重复账号或审计", err)
	}
	operation, err := s.OrgOperation(actor, input.RequestKey)
	if err != nil || operation.Kind != "member.create" || operation.ResourceID != first.Member.ID || operation.OrganizationID != actor.OrganizationID {
		t.Fatal("成员创建结果无法核对", err)
	}
	encoded, _ := json.Marshal(operation)
	if strings.Contains(string(encoded), input.Password) || strings.Contains(string(encoded), input.Phone) || strings.Contains(string(encoded), "digest") {
		t.Fatal("操作查询泄漏凭据或个人字段")
	}
	input.Name = "不同请求"
	_, err = s.CreateOrgMember(actor, input)
	requireOrgError(t, err, http.StatusConflict)
	beforeUsers, beforeMembers, beforeAudit := len(s.users), len(s.orgMembers), len(s.audits)
	input.RequestKey = "invalid-class-request"
	input.ClassIDs = []string{"class-other"}
	input.Phone = "1" + strings.Repeat("0", 9) + "5"
	_, err = s.CreateOrgMember(actor, input)
	requireOrgError(t, err, http.StatusBadRequest)
	if len(s.users) != beforeUsers || len(s.orgMembers) != beforeMembers || len(s.audits) != beforeAudit {
		t.Fatal("跨机构班级导致部分创建")
	}
	student := CreateOrgMemberInput{Role: identity.RoleStudent, Name: "新增测试学生", Phone: input.Phone, Password: orgTestSecret(t), ClassIDs: []string{"class-test"}}
	if _, err := s.CreateOrgMember(actor, student); err != nil || s.classes["class-test"].StudentCount != 2 {
		t.Fatal("有效学生去重人数没有更新", err)
	}
}

func TestOrgConsoleCurrentPermissionMemberStatusAndGuardianConflict(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	forgedTeacher := identity.Actor{UserID: "teacher-test", OrganizationID: "org-test", Role: "owner"}
	_, err := s.CreateOrgMember(forgedTeacher, CreateOrgMemberInput{})
	requireOrgError(t, err, http.StatusForbidden)
	student := s.orgMembers["member-test"]
	student.ID = "member-test"
	original := identity.OrgGuardianSnapshot{GuardianName: "", GuardianPhone: "", GuardianRelation: ""}
	_, err = s.UpdateOrgMemberGuardian(actor, student.ID, UpdateOrgGuardianInput{GuardianName: "测试家长", GuardianPhone: "1" + strings.Repeat("0", 10), GuardianRelation: "parent", ExpectedGuardian: &original})
	if err != nil {
		t.Fatal(err)
	}
	before := copyValue(*student)
	_, err = s.UpdateOrgMemberGuardian(actor, student.ID, UpdateOrgGuardianInput{GuardianName: "未提交家长", GuardianPhone: "1" + strings.Repeat("0", 10), ExpectedGuardian: &original})
	requireOrgError(t, err, http.StatusConflict)
	if !reflect.DeepEqual(before, *student) {
		t.Fatal("原值冲突仍覆盖监护资料")
	}
	if _, err := s.SetOrgMemberStatus(actor, student.ID, identity.StatusDisabled, identity.StatusActive); err != nil {
		t.Fatal(err)
	}
	auditCount := len(s.audits)
	if _, err := s.SetOrgMemberStatus(actor, student.ID, identity.StatusDisabled, identity.StatusActive); err != nil || len(s.audits) != auditCount {
		t.Fatal("已达到目标状态重放重复审计", err)
	}
	_, err = s.SetOrgMemberStatus(actor, student.ID, identity.StatusActive, "unexpected")
	requireOrgError(t, err, http.StatusConflict)
	s.orgMembers["orphan"] = &identity.OrgMember{ID: "orphan", OrganizationID: "org-test", UserID: "missing", Role: identity.RoleStudent, Status: identity.StatusActive}
	_, err = s.UpdateOrgMemberStatus(actor, "orphan", identity.StatusDisabled)
	requireOrgError(t, err, http.StatusNotFound)
	if s.orgMembers["orphan"].Status != identity.StatusActive {
		t.Fatal("孤立成员状态被部分修改")
	}
	s.orgAdmins[actor.AdminID].Status = identity.StatusDisabled
	if len(s.OrgMembers(actor, "", "")) != 0 || len(s.OrgClasses(actor)) != 0 || len(s.OrgWorks(actor)) != 0 {
		t.Fatal("停用操作者仍通过旧角色读数据")
	}
}

func TestOrgConsoleCourseValidationConflictAndLearnedLessonProtection(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	current := s.courses["course-test"]
	before := copyValue(*current)
	valid := OrgCourseInput{Title: "校本课程", Status: "published", Lessons: copyValue(current.Lessons), ExpectedUpdatedAt: &current.UpdatedAt}
	valid.Lessons = append(valid.Lessons, education.Lesson{Title: "", Content: "不能丢弃的正文"})
	_, err := s.UpsertOrgCourse(actor, current.ID, valid)
	requireOrgError(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(before, *s.courses[current.ID]) {
		t.Fatal("无效课时造成部分课程变化")
	}
	valid.Lessons = []education.Lesson{{ID: "foreign-lesson", Title: "课时", Content: "正文"}}
	_, err = s.UpsertOrgCourse(actor, current.ID, valid)
	requireOrgError(t, err, http.StatusConflict)
	valid.Lessons = []education.Lesson{{Title: "新课时", Content: "新内容"}}
	_, err = s.UpsertOrgCourse(actor, current.ID, valid)
	requireOrgError(t, err, http.StatusConflict)
	valid.Lessons = copyValue(current.Lessons)
	valid.Lessons[0].VideoURL = "/lesson.mp4"
	updated, err := s.UpsertOrgCourse(actor, current.ID, valid)
	if err != nil || updated.Lessons[0].ID != current.Lessons[0].ID || updated.Lessons[0].VideoURL != "/lesson.mp4" || !updated.UpdatedAt.After(before.UpdatedAt) {
		t.Fatal("完整课时和原 ID 未保存", err)
	}
	_, err = s.UpsertOrgCourse(actor, current.ID, valid)
	requireOrgError(t, err, http.StatusConflict)
	_, err = s.UpsertOrgCourse(actor, "public", OrgCourseInput{Title: "越权课程", Status: "draft"})
	requireOrgError(t, err, http.StatusNotFound)
	create := OrgCourseInput{Title: "新校本课程", Status: "draft", RequestKey: "course-create-test"}
	first, err := s.UpsertOrgCourse(actor, "", create)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.UpsertOrgCourse(actor, "", create)
	if err != nil || first.ID != second.ID {
		t.Fatal("课程创建请求没有去重", err)
	}
}

func TestOrgConsoleClassAssignmentAndReviewScopeAndReplay(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	_, err := s.CreateOrgClass(actor, CreateClassInput{Name: "班级", TeacherID: "owner-test"})
	requireOrgError(t, err, http.StatusBadRequest)
	_, err = s.CreateOrgClass(actor, CreateClassInput{Name: "班级", CourseIDs: []string{"foreign"}})
	requireOrgError(t, err, http.StatusBadRequest)
	_, err = s.CreateOrgAssignment(actor, CreateAssignmentInput{ClassID: "class-test", CourseID: "unassigned", Title: "作业"})
	requireOrgError(t, err, http.StatusBadRequest)
	input := CreateAssignmentInput{ClassID: "class-test", CourseID: "course-test", Title: "作业", RequestKey: "assignment-create-test"}
	first, err := s.CreateOrgAssignment(actor, input)
	if err != nil || first.TotalCount != 1 {
		t.Fatal("作业创建或有效人数不正确", err)
	}
	second, err := s.CreateOrgAssignment(actor, input)
	if err != nil || first.ID != second.ID {
		t.Fatal("默认截止时间导致重复创建冲突", err)
	}
	empty := ""
	submitted, err := s.SubmitAssignment("owner-test", first.ID, StudentSubmissionInput{Content: "测试提交", ExpectedSubmittedAt: &empty})
	if err != nil {
		t.Fatal(err)
	}
	badTime := submitted.SubmittedAt.Add(-time.Second)
	_, err = s.ReviewAssignmentSubmission(actor, submitted.ID, ReviewSubmissionInput{Score: 0, Feedback: "零分点评", ExpectedSubmittedAt: &badTime})
	requireOrgError(t, err, http.StatusConflict)
	reviewInput := ReviewSubmissionInput{Score: 0, Feedback: "零分点评", ExpectedSubmittedAt: &submitted.SubmittedAt, ExpectedReviewedAt: &empty}
	reviewed, err := s.ReviewAssignmentSubmission(actor, submitted.ID, reviewInput)
	if err != nil || reviewed.Score != 0 || reviewed.Status != "reviewed" {
		t.Fatal("零分点评不正确", err)
	}
	count := len(s.notifications)
	reviewInput.ExpectedReviewedAt = nil
	if _, err := s.ReviewAssignmentSubmission(actor, submitted.ID, reviewInput); err != nil || len(s.notifications) != count {
		t.Fatal("相同点评重复通知", err)
	}
	old := ""
	reviewInput.ExpectedReviewedAt = &old
	_, err = s.ReviewAssignmentSubmission(actor, submitted.ID, reviewInput)
	requireOrgError(t, err, http.StatusConflict)
}

func TestOrgConsoleQuotaConcurrentReplayTeacherAndFailureInvariant(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	input := OrgAllocatePointsInput{UserID: "owner-test", Points: 20, Reason: "课堂奖励", RequestKey: "quota-concurrent-test"}
	var group sync.WaitGroup
	results := make(chan error, 4)
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() { defer group.Done(); _, err := s.OrgAllocatePoints(actor, input); results <- err }()
	}
	group.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	if s.organizations[actor.OrganizationID].UsedPoints != 20 || s.accounts[input.UserID].Balance != 20 || len(s.ledger) != 1 || len(s.notifications) != 1 || len(s.audits) != 1 {
		t.Fatal("同请求并发扣费或副作用重复")
	}
	operation, err := s.OrgOperation(actor, input.RequestKey)
	if err != nil || operation.Points != 20 || operation.UserID != input.UserID {
		t.Fatal("积分原结果不可核对", err)
	}
	input.Points++
	_, err = s.OrgAllocatePoints(actor, input)
	requireOrgError(t, err, http.StatusConflict)
	teacher := identity.Actor{UserID: "teacher-test", OrganizationID: "org-test", Role: "owner"}
	if _, err := s.OrgOperation(teacher, input.RequestKey); err == nil {
		t.Fatal("其他操作者读到请求记录")
	}
	s.accounts["teacher-test"] = &billing.Account{UserID: "teacher-test", Balance: 40}
	_, err = s.OrgAllocatePoints(teacher, OrgAllocatePointsInput{UserID: "owner-test", Points: 10, Reason: "教师奖励", RequestKey: "teacher-quota-test"})
	if err != nil || s.accounts["teacher-test"].Balance != 30 || s.accounts["owner-test"].Balance != 30 || len(s.ledger) != 3 || s.organizations[actor.OrganizationID].UsedPoints != 20 {
		t.Fatal("教师账本或机构额度不正确", err)
	}
	quota := s.OrgQuota(teacher)
	if quota["scope"] != "teacher" || len(quota["allocations"].([]map[string]any)) != 1 {
		t.Fatal("教师分配名单重复或包含本人")
	}
	beforeAccounts := copyValue(s.accounts)
	beforeLedger, beforeAudit := len(s.ledger), len(s.audits)
	_, err = s.OrgAllocatePoints(teacher, OrgAllocatePointsInput{UserID: "owner-test", Points: 100, Reason: "不能发放"})
	requireOrgError(t, err, http.StatusPaymentRequired)
	if !reflect.DeepEqual(beforeAccounts, s.accounts) || len(s.ledger) != beforeLedger || len(s.audits) != beforeAudit {
		t.Fatal("余额不足修改了账户或副作用")
	}
}

func TestOrgConsoleQuotaContextFreezesReceiptAndRollsBackKnownFailures(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	ctx := context.Background()
	sameState := func(left, right any) bool {
		leftBody, leftErr := json.Marshal(left)
		rightBody, rightErr := json.Marshal(right)
		return leftErr == nil && rightErr == nil && string(leftBody) == string(rightBody)
	}
	original := OrgAllocatePointsInput{UserID: "owner-test", Points: 20, Reason: "原课堂奖励", RequestKey: "frozen-quota-receipt"}
	first, err := s.OrgAllocatePointsContext(ctx, actor, original)
	if err != nil || first == nil || first.Receipt.MemberBalanceAfter == nil || *first.Receipt.MemberBalanceAfter != 20 || first.Receipt.UsedPointsAfter == nil || *first.Receipt.UsedPointsAfter != 20 {
		t.Fatal("首次积分分配没有返回本次真实余额事实", first, err)
	}
	s.accounts["teacher-test"] = &billing.Account{UserID: "teacher-test", Balance: 40, Lots: []billing.PointLot{{ID: "teacher-lot", Amount: 40, Remaining: 40}}}
	teacher := identity.Actor{UserID: "teacher-test", OrganizationID: "org-test", Role: identity.RoleTeacher}
	later := OrgAllocatePointsInput{UserID: "owner-test", Points: 5, Reason: "后续奖励", RequestKey: "later-quota-receipt"}
	teacherFirst, err := s.OrgAllocatePointsContext(ctx, teacher, later)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := s.OrgAllocatePointsContext(ctx, actor, original)
	if err != nil || replayed == nil || !reflect.DeepEqual(first.Receipt, replayed.Receipt) {
		t.Fatal("管理员原积分请求在教师分配后重放返回了后续时间或余额，而不是冻结回执", replayed, err)
	}
	memberBalance := int64(-1)
	for _, allocation := range replayed.Quota.Allocations {
		if allocation.UserID == "owner-test" {
			memberBalance = allocation.Balance
		}
	}
	if replayed.Quota.UsedPoints != 20 || memberBalance != 25 {
		t.Fatal("重放响应没有把冻结回执与当前成员余额和机构配额视图分开")
	}
	recovered, err := s.OrgQuotaCommandContext(ctx, actor, original.RequestKey)
	if err != nil || recovered == nil || !reflect.DeepEqual(first.Receipt, *recovered) {
		t.Fatal("积分恢复接口没有返回原冻结回执", recovered, err)
	}

	s.classes["class-test"].TeacherID = ""
	s.orgMembers["teacher-member"].ClassIDs = nil
	beforeAccounts := copyValue(s.accounts)
	beforeLedger := copyValue(s.ledger)
	beforeAudits := copyValue(s.audits)
	beforeNotifications := copyValue(s.notifications)
	beforeOperations := copyValue(s.orgOperations)
	classlessReplay, err := s.OrgAllocatePointsContext(ctx, teacher, later)
	if err != nil || classlessReplay == nil || !reflect.DeepEqual(teacherFirst.Receipt, classlessReplay.Receipt) {
		t.Fatal("教师失去班级责任后无法重放原积分回执", classlessReplay, err)
	}
	classlessRecovered, err := s.OrgQuotaCommandContext(ctx, teacher, later.RequestKey)
	if err != nil || classlessRecovered == nil || !reflect.DeepEqual(teacherFirst.Receipt, *classlessRecovered) {
		t.Fatal("教师失去班级责任后无法恢复原积分回执", classlessRecovered, err)
	}
	if !sameState(beforeAccounts, s.accounts) || !sameState(beforeLedger, s.ledger) || !sameState(beforeAudits, s.audits) || !sameState(beforeNotifications, s.notifications) || !sameState(beforeOperations, s.orgOperations) {
		t.Fatal("原积分回执恢复在教师班级关系变化后产生了额外写入")
	}

	s.classes["class-test"].TeacherID = "teacher-test"
	s.orgMembers["teacher-member"].ClassIDs = []string{"class-test"}
	s.orgMembers["member-test"].Status = identity.StatusDisabled
	s.orgMembers["duplicate-student"].Status = identity.StatusDisabled
	s.users["owner-test"].Status = identity.StatusDisabled
	beforeAccounts = copyValue(s.accounts)
	beforeLedger = copyValue(s.ledger)
	beforeAudits = copyValue(s.audits)
	beforeNotifications = copyValue(s.notifications)
	beforeOperations = copyValue(s.orgOperations)
	disabledTeacherReplay, err := s.OrgAllocatePointsContext(ctx, teacher, later)
	if err != nil || disabledTeacherReplay == nil || !reflect.DeepEqual(teacherFirst.Receipt, disabledTeacherReplay.Receipt) {
		t.Fatal("目标停用后教师无法重放原积分回执", disabledTeacherReplay, err)
	}
	disabledTeacherRecovered, err := s.OrgQuotaCommandContext(ctx, teacher, later.RequestKey)
	if err != nil || disabledTeacherRecovered == nil || !reflect.DeepEqual(teacherFirst.Receipt, *disabledTeacherRecovered) {
		t.Fatal("目标停用后教师无法恢复原积分回执", disabledTeacherRecovered, err)
	}
	disabledAdminReplay, err := s.OrgAllocatePointsContext(ctx, actor, original)
	if err != nil || disabledAdminReplay == nil || !reflect.DeepEqual(first.Receipt, disabledAdminReplay.Receipt) {
		t.Fatal("目标停用后管理员无法重放原积分回执", disabledAdminReplay, err)
	}
	disabledAdminRecovered, err := s.OrgQuotaCommandContext(ctx, actor, original.RequestKey)
	if err != nil || disabledAdminRecovered == nil || !reflect.DeepEqual(first.Receipt, *disabledAdminRecovered) {
		t.Fatal("目标停用后管理员无法恢复原积分回执", disabledAdminRecovered, err)
	}
	_, err = s.OrgAllocatePointsContext(ctx, teacher, OrgAllocatePointsInput{UserID: "owner-test", Points: 1, Reason: "生命周期变化后的新请求", RequestKey: "disabled-target-new-quota"})
	requireOrgError(t, err, http.StatusForbidden)
	if !sameState(beforeAccounts, s.accounts) || !sameState(beforeLedger, s.ledger) || !sameState(beforeAudits, s.audits) || !sameState(beforeNotifications, s.notifications) || !sameState(beforeOperations, s.orgOperations) {
		t.Fatal("原积分回执恢复或失效目标的新请求产生了额外写入")
	}

	s.orgMembers["member-test"].Status = identity.StatusActive
	s.orgMembers["duplicate-student"].Status = identity.StatusActive
	s.users["owner-test"].Status = identity.StatusActive
	beforeAccounts = copyValue(s.accounts)
	beforeLedger = copyValue(s.ledger)
	beforeAudits = copyValue(s.audits)
	beforeNotifications = copyValue(s.notifications)
	beforeOperations = copyValue(s.orgOperations)
	beforeUsed := s.organizations[actor.OrganizationID].UsedPoints
	changed := original
	changed.Points++
	_, err = s.OrgAllocatePointsContext(ctx, actor, changed)
	requireOrgError(t, err, http.StatusConflict)
	if !sameState(beforeAccounts, s.accounts) || !sameState(beforeLedger, s.ledger) || !sameState(beforeAudits, s.audits) || !sameState(beforeNotifications, s.notifications) || !sameState(beforeOperations, s.orgOperations) || s.organizations[actor.OrganizationID].UsedPoints != beforeUsed {
		t.Fatal("同键异输入留下了积分、配额、账本、通知、审计或回执变更")
	}

	s.accounts["teacher-test"] = &billing.Account{UserID: "teacher-test", Balance: 5, Lots: []billing.PointLot{{ID: "teacher-small-lot", Amount: 5, Remaining: 5}}}
	beforeAccounts = copyValue(s.accounts)
	beforeLedger = copyValue(s.ledger)
	beforeAudits = copyValue(s.audits)
	beforeNotifications = copyValue(s.notifications)
	beforeOperations = copyValue(s.orgOperations)
	_, err = s.OrgAllocatePointsContext(ctx, teacher, OrgAllocatePointsInput{UserID: "owner-test", Points: 100, Reason: "余额不足", RequestKey: "insufficient-memory-quota"})
	requireOrgError(t, err, http.StatusPaymentRequired)
	if !sameState(beforeAccounts, s.accounts) || !sameState(beforeLedger, s.ledger) || !sameState(beforeAudits, s.audits) || !sameState(beforeNotifications, s.notifications) || !sameState(beforeOperations, s.orgOperations) {
		t.Fatal("教师余额不足留下了账户、批次、账本、通知、审计或回执变更")
	}
}

func TestOrgConsoleSettingsPreviewExhibitionTemplateAndAuditTenant(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	preview, err := s.OrgWorkPreview(actor, "work-test")
	if err != nil || preview.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("结构化预览或作品字体丢失", err)
	}
	preview.Document.Pages[0].Objects[0].Props["text"] = "变更返回值"
	if s.documents["work-test"].Pages[0].Objects[0].Props["text"] != "用户内容" {
		t.Fatal("预览共享草稿对象")
	}
	s.works["foreign-work"] = &content.Work{ID: "foreign-work", OwnerID: "other-test"}
	if _, err := s.OrgWorkPreview(actor, "foreign-work"); err == nil {
		t.Fatal("预览跨租户作品")
	}
	exhibitionInput := OrgExhibitionInput{Title: "展映", WorkIDs: []string{"work-test"}, RequestKey: "exhibition-create-test"}
	exhibition, err := s.UpsertOrgExhibition(actor, "", exhibitionInput)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := s.UpsertOrgExhibition(actor, "", exhibitionInput)
	if err != nil || exhibition.ID != duplicate.ID {
		t.Fatal("展映未去重", err)
	}
	before := copyValue(*s.orgExhibitions[exhibition.ID])
	exhibitionInput.Description, exhibitionInput.Sort, exhibitionInput.RequestKey = "不能提交", -1, "exhibition-update-test"
	_, err = s.UpsertOrgExhibition(actor, exhibition.ID, exhibitionInput)
	requireOrgError(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(before, *s.orgExhibitions[exhibition.ID]) {
		t.Fatal("无效排序部分变更展映")
	}
	templateInput := OrgTemplateInput{Title: "模板", Content: "教学正文", Status: "published", RequestKey: "template-create-test"}
	template, err := s.UpsertOrgTemplate(actor, "", templateInput)
	if err != nil {
		t.Fatal(err)
	}
	s.orgTemplates["draft-template"] = &education.OrgTemplate{ID: "draft-template", OrganizationID: "org-test", Status: "draft"}
	teacher := identity.Actor{UserID: "teacher-test", OrganizationID: "org-test", Role: "owner"}
	if len(s.OrgTemplates(teacher, "", "all")) != 1 {
		t.Fatal("教师读取草稿模板")
	}
	for i := 0; i < 2; i++ {
		if _, err := s.UseOrgTemplateWithKey(teacher, template.ID, "template-use-test"); err != nil {
			t.Fatal(err)
		}
	}
	if s.orgTemplates[template.ID].UsageCount != 1 || !s.orgTemplates[template.ID].UpdatedAt.Equal(template.UpdatedAt) {
		t.Fatal("使用请求重复计数或改内容版本")
	}
	original := copyValue(*s.organizations[actor.OrganizationID])
	_, err = s.UpdateOrgSettings(actor, UpdateOrgSettingsInput{Name: "不能提交的名称", BrandColor: "invalid"})
	requireOrgError(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(original, *s.organizations[actor.OrganizationID]) {
		t.Fatal("无效颜色部分变更机构")
	}
	settings := UpdateOrgSettingsInput{Name: "新机构", BrandColor: "#abcdef", ExpectedUpdatedAt: &original.UpdatedAt}
	updated, err := s.UpdateOrgSettings(actor, settings)
	if err != nil || !updated.UpdatedAt.After(original.UpdatedAt) {
		t.Fatal("机构版本没有更新", err)
	}
	_, err = s.UpdateOrgSettings(actor, settings)
	requireOrgError(t, err, http.StatusConflict)
	s.orgAdmins["second-admin"] = &identity.OrgAdmin{ID: "second-admin", OrganizationID: "org-test", Role: "org_admin", Status: identity.StatusActive}
	s.orgAdmins["foreign-admin"] = &identity.OrgAdmin{ID: "foreign-admin", OrganizationID: "org-other", Role: "org_admin", Status: identity.StatusActive}
	s.auditLocked(identity.Actor{AdminID: "second-admin", OrganizationID: "org-test"}, "org.settings.update", "organization", "org-test", "同校审计")
	s.auditLocked(identity.Actor{AdminID: "second-admin", OrganizationID: "org-other"}, "org.settings.update", "organization", "org-other", "跨租户审计")
	audits, _ := json.Marshal(s.OrgAudit(actor))
	if !strings.Contains(string(audits), "同校审计") || strings.Contains(string(audits), "跨租户审计") {
		t.Fatal("机构审计范围依赖操作者而遗漏或串租户")
	}
}

func TestOrgConsoleOperationSurvivesSnapshotAndPreservesFailureBoundary(t *testing.T) {
	s, actor := orgConsoleFixture(t)
	input := OrgAllocatePointsInput{UserID: "owner-test", Points: 20, Reason: "课堂奖励", RequestKey: "persisted-quota-request"}
	if _, err := s.OrgAllocatePoints(actor, input); err != nil {
		t.Fatal(err)
	}
	s.cfg.UploadDir = t.TempDir()
	locked := time.Now().UTC().Add(time.Hour)
	s.users[input.UserID].PasswordChangeRequired = true
	s.users[input.UserID].FailedLoginAttempts = 4
	s.users[input.UserID].LockedUntil = &locked
	var restored persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, _ int, body []byte) error { return json.Unmarshal(body, &restored) }}
	if err := s.Persist(context.Background()); err != nil || len(restored.OrgOperations) != 1 {
		t.Fatal("请求记录未随成功账务快照保存", err)
	}
	second, _ := orgConsoleFixture(t)
	restored.CardThemes = map[string]*cards.Theme{"test-theme": {ID: "test-theme", Version: 1}}
	second.artworks = map[string]*generatedArtwork{}
	if err := second.applyPersistedState(restored); err != nil {
		t.Fatal(err)
	}
	if !second.users[input.UserID].PasswordChangeRequired || second.users[input.UserID].FailedLoginAttempts != 4 || !second.users[input.UserID].LockedUntil.Equal(locked) {
		t.Fatal("私有账号安全状态未随快照恢复")
	}
	if _, err := second.OrgAllocatePoints(actor, input); err != nil || second.accounts[input.UserID].Balance != 20 || len(second.ledger) != 1 {
		t.Fatal("恢复后请求重复扣费", err)
	}
}
