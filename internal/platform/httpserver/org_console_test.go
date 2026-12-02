package httpserver

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func TestOrgConsoleHTTPOperationsPreviewVersionsAndPermission(t *testing.T) {
	secret := func() string {
		value := make([]byte, 32)
		if _, err := rand.Read(value); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(value)
	}
	cfg := config.Config{Environment: "test", UploadDir: t.TempDir(), ExternalWorker: true, SessionSecret: secret(), AdminSessionSecret: secret(), OrgSessionSecret: secret(), AdminMFAEncryptionKey: secret(), BootstrapAdminPassword: secret(), AdminTwoFactorCode: adminMFAHTTPFixtureCode(t)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := app.New(cfg, logger)
	t.Cleanup(service.Close)
	handler := NewRouterWithService(cfg, logger, service)
	super := bindHTTPFixtureAdmin(t, service, cfg)
	password := secret()
	organization, err := service.CreateAdminOrganization(super, app.AdminOrganizationInput{Name: "机构 HTTP 回归学校", Code: "ORG_CONSOLE_TEST", AdminUsername: "org_http_owner", AdminPassword: password, QuotaPoints: 1000, StorageQuotaMB: 100})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.OrgLogin(app.OrgLoginInput{OrganizationCode: organization.Code, Username: "org_http_owner", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.VerifyOrgToken(session.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token string, body any, expected int) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Request-ID", "org-console-http-test")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != expected {
			t.Fatalf("%s %s 预期状态 %d，实际 %d；%s", method, path, expected, w.Code, w.Body.String())
		}
		var envelope struct {
			Code      int    `json:"code"`
			RequestID string `json:"requestId"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.RequestID != "org-console-http-test" || expected >= 400 && envelope.Code == 0 {
			t.Fatal("响应错误码或 requestId 不完整")
		}
		return w
	}
	decode := func(response *httptest.ResponseRecorder, target any) {
		t.Helper()
		var envelope struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(envelope.Data, target); err != nil {
			t.Fatal(err)
		}
	}
	teacherPassword := secret()
	teacherPhone := "1" + strings.Repeat("0", 9) + "6"
	teacher, err := service.CreateOrgMember(actor, app.CreateOrgMemberInput{Role: identity.RoleTeacher, Name: "HTTP 测试教师", Phone: teacherPhone, Password: teacherPassword, Title: "测试职务"})
	if err != nil {
		t.Fatal(err)
	}
	course, err := service.UpsertOrgCourse(actor, "", app.OrgCourseInput{Title: "HTTP 课程", Status: "published", Lessons: []education.Lesson{{Title: "课时", Content: "测试正文"}}})
	if err != nil {
		t.Fatal(err)
	}
	class, err := service.CreateOrgClass(actor, app.CreateClassInput{Name: "HTTP 班级", TeacherID: teacher.User.ID, CourseIDs: []string{course.ID}})
	if err != nil {
		t.Fatal(err)
	}
	memberInput := app.CreateOrgMemberInput{Role: identity.RoleStudent, Name: "HTTP 测试学生", Phone: "1" + strings.Repeat("0", 9) + "7", Password: secret(), ClassIDs: []string{class.ID}, RequestKey: "http-member-request"}
	created := request(http.MethodPost, "/api/org/v1/members", session.AccessToken, memberInput, http.StatusCreated)
	var student app.OrgMemberView
	decode(created, &student)
	replayed := request(http.MethodPost, "/api/org/v1/members", session.AccessToken, memberInput, http.StatusCreated)
	var duplicate app.OrgMemberView
	decode(replayed, &duplicate)
	if student.Member.ID == "" || student.Member.ID != duplicate.Member.ID {
		t.Fatal("HTTP 重放创建了不同成员")
	}
	memberReceipt := request(http.MethodGet, "/api/org/v1/operations/"+memberInput.RequestKey, session.AccessToken, nil, http.StatusOK)
	var receipt orgadmin.Operation
	decode(memberReceipt, &receipt)
	if receipt.ResourceID != student.Member.ID || receipt.Kind != "member.create" || strings.Contains(memberReceipt.Body.String(), memberInput.Password) || memberReceipt.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("请求结果或响应私有边界错误")
	}
	request(http.MethodPost, "/api/org/v1/members/import", session.AccessToken, []app.CreateOrgMemberInput{}, http.StatusBadRequest)
	invalid := memberInput
	invalid.Password, invalid.Phone, invalid.RequestKey = "", "1"+strings.Repeat("0", 9)+"8", "http-invalid-member"
	request(http.MethodPost, "/api/org/v1/members", session.AccessToken, invalid, http.StatusBadRequest)
	teacherSession, err := service.OrgLogin(app.OrgLoginInput{OrganizationCode: organization.Code, Username: teacherPhone, Password: teacherPassword})
	if err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, "/api/org/v1/members/import", teacherSession.AccessToken, []app.CreateOrgMemberInput{memberInput}, http.StatusForbidden)
	request(http.MethodGet, "/api/org/v1/audit", teacherSession.AccessToken, nil, http.StatusForbidden)
	request(http.MethodGet, "/api/org/v1/operations/"+memberInput.RequestKey, teacherSession.AccessToken, nil, http.StatusNotFound)
	work, err := service.CreateWork(student.User.ID, content.CreateWorkInput{Type: content.WorkTypeBook, Title: "HTTP 私有星页", Ratio: "1:1"})
	if err != nil {
		t.Fatal(err)
	}
	preview := request(http.MethodGet, "/api/org/v1/works/"+work.Work.ID+"/preview", teacherSession.AccessToken, nil, http.StatusOK)
	var workPreview app.WorkDetail
	decode(preview, &workPreview)
	if workPreview.Work.ID != work.Work.ID || workPreview.Document == nil || preview.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("机构预览没有返回真实结构化草稿")
	}
	request(http.MethodGet, "/api/org/v1/works/missing/preview", teacherSession.AccessToken, nil, http.StatusNotFound)
	allocation := app.OrgAllocatePointsInput{UserID: student.User.ID, Points: 15, Reason: "HTTP 奖励", RequestKey: "http-quota-request"}
	var allocationResult billing.OrgQuotaCommandResult
	decode(request(http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, allocation, http.StatusOK), &allocationResult)
	var replayResult billing.OrgQuotaCommandResult
	decode(request(http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, allocation, http.StatusOK), &replayResult)
	if allocationResult.Receipt.RequestKey != allocation.RequestKey || allocationResult.Receipt.MemberBalanceAfter == nil || *allocationResult.Receipt.MemberBalanceAfter != 15 || !reflect.DeepEqual(replayResult.Receipt, allocationResult.Receipt) {
		t.Fatal("积分分配没有返回冻结的强类型回执")
	}
	allocation.Points++
	request(http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, allocation, http.StatusConflict)
	var quotaReceipt billing.OrgQuotaCommandReceipt
	decode(request(http.MethodGet, "/api/org/v1/quota/commands/http-quota-request", session.AccessToken, nil, http.StatusOK), &quotaReceipt)
	if quotaReceipt.Points != 15 || quotaReceipt.UserID != student.User.ID || !reflect.DeepEqual(quotaReceipt, allocationResult.Receipt) {
		t.Fatal("积分操作无法核对")
	}
	assignment, err := service.CreateOrgAssignment(actor, app.CreateAssignmentInput{ClassID: class.ID, CourseID: course.ID, Title: "HTTP 作业"})
	if err != nil {
		t.Fatal(err)
	}
	submission, err := service.SubmitAssignment(student.User.ID, assignment.ID, app.StudentSubmissionInput{WorkID: work.Work.ID})
	if err != nil {
		t.Fatal(err)
	}
	reviewPath := "/api/org/v1/submissions/" + submission.ID + "/review"
	request(http.MethodPost, reviewPath, teacherSession.AccessToken, map[string]any{"feedback": "缺评分"}, http.StatusBadRequest)
	request(http.MethodPost, reviewPath, teacherSession.AccessToken, map[string]any{"score": nil, "feedback": "缺评分"}, http.StatusBadRequest)
	request(http.MethodPost, reviewPath, teacherSession.AccessToken, map[string]any{"score": 0, "feedback": "零分仍为合法评分", "expectedSubmittedAt": submission.SubmittedAt.Format(time.RFC3339Nano), "expectedReviewedAt": ""}, http.StatusOK)
	request(http.MethodPost, reviewPath, teacherSession.AccessToken, map[string]any{"score": 5, "feedback": "过期点评", "expectedSubmittedAt": submission.SubmittedAt.Format(time.RFC3339Nano), "expectedReviewedAt": ""}, http.StatusConflict)
	settings := app.UpdateOrgSettingsInput{Name: "修改后测试机构", BrandColor: "#123456", ExpectedUpdatedAt: &organization.UpdatedAt}
	request(http.MethodPatch, "/api/org/v1/settings", session.AccessToken, settings, http.StatusOK)
	request(http.MethodPatch, "/api/org/v1/settings", session.AccessToken, settings, http.StatusConflict)
}
