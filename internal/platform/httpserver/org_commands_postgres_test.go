package httpserver

import (
	"context"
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
)

func TestPostgresHTTPOrgCommandReceiptsPrivateFailuresAndRollback(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	organization, session := institutionMemberHTTPOrganization(t, fixture)
	_, foreignSession := institutionMemberHTTPOrganization(t, fixture)
	healthRequest := httptest.NewRequest(http.MethodGet, "/api/org/v1/healthz", nil)
	health := httptest.NewRecorder()
	fixture.handler.ServeHTTP(health, healthRequest)
	if health.Code != http.StatusOK {
		t.Fatalf("机构健康检查状态 %d", health.Code)
	}
	if !responseCacheHeaders(health) {
		t.Fatal("机构健康检查缺少私有无缓存边界")
	}

	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{
		OrganizationCode: organization.Code, Username: "missing-user", Password: postgresHTTPSecret(t),
	}, http.StatusUnauthorized, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/auth/refresh", "", map[string]string{
		"refreshToken": postgresHTTPSecret(t),
	}, http.StatusUnauthorized, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/dashboard", postgresHTTPSecret(t), nil, http.StatusUnauthorized, postgresHTTPSecret(t))

	teacherPhone, teacherPassword := "10000000301", postgresHTTPSecret(t)
	teacher := cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members", session.AccessToken, app.CreateOrgMemberInput{
		Role: identity.RoleTeacher, Name: "命令HTTP教师", Phone: teacherPhone, Password: teacherPassword, RequestKey: postgresHTTPSecret(t),
	}, http.StatusCreated, postgresHTTPSecret(t)))
	if teacher.User.ID == "" || teacher.Member.OrganizationID != organization.ID {
		t.Fatal("组织命令 HTTP 教师没有落在当前机构")
	}
	orgActor, err := fixture.service.VerifyOrgToken(session.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	quotaClass, err := fixture.service.CreateOrgClass(orgActor, app.CreateClassInput{Name: "命令 HTTP 积分班", TeacherID: teacher.User.ID})
	if err != nil {
		t.Fatal(err)
	}
	student := cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members", session.AccessToken, app.CreateOrgMemberInput{
		Role: identity.RoleStudent, Name: "命令HTTP学生", Phone: "10000000302", Password: postgresHTTPSecret(t), ClassIDs: []string{quotaClass.ID}, RequestKey: postgresHTTPSecret(t),
	}, http.StatusCreated, postgresHTTPSecret(t)))
	teacherSession := cmsHTTPData[app.OrgSession](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{
		OrganizationCode: organization.Code, Username: teacherPhone, Password: teacherPassword,
	}, http.StatusOK, postgresHTTPSecret(t)))
	createdWork, err := fixture.service.CreateWork(student.User.ID, content.CreateWorkInput{
		Type: content.WorkTypeBook, Title: "命令HTTP校内作品", Ratio: "4:3",
	})
	if err != nil {
		t.Fatal(err)
	}
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/courses", session.AccessToken, education.InstitutionCourseInput{
		Title: "缺少请求标识的课程", Status: "draft", Lessons: []education.Lesson{{Title: "第一课", Content: "正文"}},
	}, http.StatusBadRequest, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/templates", session.AccessToken, education.InstitutionTemplateInput{
		Title: "缺少请求标识的模板", Type: "activity", Content: "正文", Status: "draft",
	}, http.StatusBadRequest, postgresHTTPSecret(t))
	templateInput := education.InstitutionTemplateInput{
		Title: "命令HTTP模板", Type: "activity", Content: "模板正文", Status: "draft", RequestKey: postgresHTTPSecret(t),
	}
	template := cmsHTTPData[education.OrgTemplate](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/templates", session.AccessToken, templateInput, http.StatusOK, postgresHTTPSecret(t)))
	missingTemplateVersion := institutionMemberHTTPRequest(t, fixture, http.MethodPatch, "/api/org/v1/templates/"+template.ID, session.AccessToken, map[string]any{
		"title": template.Title, "type": template.Type, "content": template.Content, "status": template.Status,
		"requestKey": postgresHTTPSecret(t),
	}, http.StatusBadRequest, postgresHTTPSecret(t))
	if !strings.Contains(missingTemplateVersion.Body.String(), "expectedUpdatedAt") {
		t.Fatal("模板更新缺少原版本没有被拒绝")
	}

	courseKey := postgresHTTPSecret(t)
	courseInput := education.InstitutionCourseInput{
		Title: "命令HTTP课程", Summary: "原课程说明", Grade: "三年级", Category: "阅读", Level: "基础", Status: "draft",
		Lessons: []education.Lesson{{Title: "第一课", Content: "课程正文"}}, RequestKey: courseKey,
	}
	course := cmsHTTPData[education.Course](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/courses", session.AccessToken, courseInput, http.StatusOK, postgresHTTPSecret(t)))
	typo := institutionMemberHTTPRequest(t, fixture, http.MethodPatch, "/api/org/v1/courses/"+course.ID, session.AccessToken, map[string]any{
		"title": course.Title, "requestKey": postgresHTTPSecret(t),
		"expectedUpdateAt": course.UpdatedAt.Format(time.RFC3339Nano),
	}, http.StatusBadRequest, postgresHTTPSecret(t))
	if !strings.Contains(typo.Body.String(), "未知字段") {
		t.Fatal("课程更新拼错版本字段没有被严格解码器拒绝")
	}
	missingCourseVersion := institutionMemberHTTPRequest(t, fixture, http.MethodPatch, "/api/org/v1/courses/"+course.ID, session.AccessToken, map[string]any{
		"title": course.Title, "requestKey": postgresHTTPSecret(t),
	}, http.StatusBadRequest, postgresHTTPSecret(t))
	if !strings.Contains(missingCourseVersion.Body.String(), "expectedUpdatedAt") {
		t.Fatal("课程更新缺少原版本没有被拒绝")
	}
	curriculum := cmsHTTPData[education.CurriculumCommandResult](t, institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/curriculum-commands/"+courseKey, session.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t)))
	if curriculum.Kind != education.InstitutionCourseCreate || curriculum.Course == nil || curriculum.Course.ID != course.ID {
		t.Fatal("课程恢复端点没有返回强类型冻结结果")
	}
	changedCourse := courseInput
	changedCourse.Title = "同键异输入课程"
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/courses", session.AccessToken, changedCourse, http.StatusConflict, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/curriculum-commands/"+postgresHTTPSecret(t), session.AccessToken, nil, http.StatusNotFound, postgresHTTPSecret(t))

	exhibitionKey := postgresHTTPSecret(t)
	startAt := time.Now().UTC().Add(time.Hour)
	exhibitionInput := education.InstitutionExhibitionInput{
		Title: "命令HTTP展映", Description: "原展映说明", WorkIDs: []string{createdWork.Work.ID},
		StartAt: startAt, EndAt: startAt.Add(7 * 24 * time.Hour), Status: "draft", RequestKey: exhibitionKey,
	}
	zeroDate := exhibitionInput
	zeroDate.RequestKey = postgresHTTPSecret(t)
	zeroDate.StartAt, zeroDate.EndAt = time.Time{}, time.Time{}
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/exhibitions", session.AccessToken, zeroDate, http.StatusBadRequest, postgresHTTPSecret(t))
	duplicateWork := exhibitionInput
	duplicateWork.RequestKey = postgresHTTPSecret(t)
	duplicateWork.WorkIDs = []string{createdWork.Work.ID, createdWork.Work.ID}
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/exhibitions", session.AccessToken, duplicateWork, http.StatusBadRequest, postgresHTTPSecret(t))
	exhibition := cmsHTTPData[education.OrgExhibition](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/exhibitions", session.AccessToken, exhibitionInput, http.StatusOK, postgresHTTPSecret(t)))
	missingExhibitionVersion := institutionMemberHTTPRequest(t, fixture, http.MethodPatch, "/api/org/v1/exhibitions/"+exhibition.ID, session.AccessToken, map[string]any{
		"title": exhibition.Title, "workIds": exhibition.WorkIDs, "startAt": exhibition.StartAt, "endAt": exhibition.EndAt,
		"requestKey": postgresHTTPSecret(t),
	}, http.StatusBadRequest, postgresHTTPSecret(t))
	if !strings.Contains(missingExhibitionVersion.Body.String(), "expectedUpdatedAt") {
		t.Fatal("展映更新缺少原版本没有被拒绝")
	}
	institutionMemberHTTPRequest(t, fixture, http.MethodDelete, "/api/org/v1/exhibitions/"+exhibition.ID, session.AccessToken, education.InstitutionExhibitionDeleteInput{}, http.StatusBadRequest, postgresHTTPSecret(t))
	exhibitionReplay := cmsHTTPData[education.InstitutionExhibitionCommandResult](t, institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/exhibition-commands/"+exhibitionKey, session.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t)))
	if exhibition.ID == "" || exhibitionReplay.Exhibition == nil || exhibitionReplay.Exhibition.ID != exhibition.ID || exhibitionReplay.ExhibitionID != exhibition.ID || exhibitionReplay.OrganizationID != organization.ID {
		t.Fatalf("展映恢复端点没有返回强类型冻结结果: create=%#v replay=%#v", exhibition, exhibitionReplay)
	}
	institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/exhibition-commands/"+exhibitionKey, teacherSession.AccessToken, nil, http.StatusForbidden, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/exhibition-commands/"+exhibitionKey, foreignSession.AccessToken, nil, http.StatusNotFound, postgresHTTPSecret(t))
	changedExhibition := exhibitionInput
	changedExhibition.Title = "同键异输入展映"
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/exhibitions", session.AccessToken, changedExhibition, http.StatusConflict, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/exhibition-commands/"+postgresHTTPSecret(t), session.AccessToken, nil, http.StatusNotFound, postgresHTTPSecret(t))

	if _, err := connection.Exec(ctx, `UPDATE organizations SET quota_points=1000,used_points=0 WHERE id=$1`, organization.ID); err != nil {
		t.Fatal(err)
	}
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, billing.OrgAllocatePointsInput{
		UserID: teacher.User.ID, Points: 5, Reason: "教师余额边界", RequestKey: postgresHTTPSecret(t),
	}, http.StatusOK, postgresHTTPSecret(t))
	insufficient := institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", teacherSession.AccessToken, billing.OrgAllocatePointsInput{
		UserID: student.User.ID, Points: 6, Reason: "超过教师余额", RequestKey: postgresHTTPSecret(t),
	}, http.StatusPaymentRequired, postgresHTTPSecret(t))
	if !strings.Contains(insufficient.Body.String(), "2001") {
		t.Fatal("教师余额不足没有返回稳定业务错误码")
	}
	quotaKey := postgresHTTPSecret(t)
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, billing.OrgAllocatePointsInput{
		UserID: student.User.ID, Points: 1, Reason: "缺少请求标识",
	}, http.StatusBadRequest, postgresHTTPSecret(t))
	quotaInput := billing.OrgAllocatePointsInput{UserID: student.User.ID, Points: 30, Reason: "命令HTTP奖励", RequestKey: quotaKey}
	quota := cmsHTTPData[billing.OrgQuotaCommandResult](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, quotaInput, http.StatusOK, postgresHTTPSecret(t)))
	quotaReceipt := cmsHTTPData[billing.OrgQuotaCommandReceipt](t, institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/quota/commands/"+quotaKey, session.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t)))
	if quota.Receipt.RequestKey != quotaKey || quota.Receipt.MemberBalanceAfter == nil || *quota.Receipt.MemberBalanceAfter != 30 || !reflect.DeepEqual(quotaReceipt, quota.Receipt) {
		t.Fatal("积分恢复端点没有返回冻结强类型回执")
	}
	changedQuota := quotaInput
	changedQuota.Points++
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, changedQuota, http.StatusConflict, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/quota/commands/"+postgresHTTPSecret(t), session.AccessToken, nil, http.StatusNotFound, postgresHTTPSecret(t))

	teacherQuotaInput := billing.OrgAllocatePointsInput{UserID: student.User.ID, Points: 2, Reason: "教师生命周期恢复", RequestKey: postgresHTTPSecret(t)}
	teacherQuota := cmsHTTPData[billing.OrgQuotaCommandResult](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", teacherSession.AccessToken, teacherQuotaInput, http.StatusOK, postgresHTTPSecret(t)))
	if _, err := connection.Exec(ctx, `UPDATE classes SET teacher_id=NULL WHERE id=$1`, quotaClass.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `DELETE FROM org_member_classes WHERE organization_id=$1 AND member_id=$2 AND class_id=$3`, organization.ID, teacher.Member.ID, quotaClass.ID); err != nil {
		t.Fatal(err)
	}
	teacherSession = cmsHTTPData[app.OrgSession](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{
		OrganizationCode: organization.Code, Username: teacherPhone, Password: teacherPassword,
	}, http.StatusOK, postgresHTTPSecret(t)))
	if _, err := connection.Exec(ctx, `UPDATE users SET status='disabled' WHERE id=$1`, student.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id=$1 AND organization_id=$2`, student.Member.ID, organization.ID); err != nil {
		t.Fatal(err)
	}
	beforeReplay := institutionMemberHTTPCommitEvidence(t, connection)
	teacherReplayResponse := institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", teacherSession.AccessToken, teacherQuotaInput, http.StatusOK, postgresHTTPSecret(t))
	teacherReplay := cmsHTTPData[billing.OrgQuotaCommandResult](t, teacherReplayResponse)
	teacherRecovered := cmsHTTPData[billing.OrgQuotaCommandReceipt](t, institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/quota/commands/"+teacherQuotaInput.RequestKey, teacherSession.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t)))
	if !reflect.DeepEqual(teacherQuota.Receipt, teacherReplay.Receipt) || !reflect.DeepEqual(teacherQuota.Receipt, teacherRecovered) || !responseCacheHeaders(teacherReplayResponse) {
		t.Fatal("教师失去班级或目标停用后无法取得原冻结积分回执")
	}
	adminReplayResponse := institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", session.AccessToken, quotaInput, http.StatusOK, postgresHTTPSecret(t))
	adminReplay := cmsHTTPData[billing.OrgQuotaCommandResult](t, adminReplayResponse)
	adminRecovered := cmsHTTPData[billing.OrgQuotaCommandReceipt](t, institutionMemberHTTPRequest(t, fixture, http.MethodGet, "/api/org/v1/quota/commands/"+quotaInput.RequestKey, session.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t)))
	if !reflect.DeepEqual(quota.Receipt, adminReplay.Receipt) || !reflect.DeepEqual(quota.Receipt, adminRecovered) || !responseCacheHeaders(adminReplayResponse) {
		t.Fatal("管理员原积分回执没有在目标停用后保持冻结")
	}
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/quota/allocate", teacherSession.AccessToken, billing.OrgAllocatePointsInput{
		UserID: student.User.ID, Points: 1, Reason: "失效目标的新请求", RequestKey: postgresHTTPSecret(t),
	}, http.StatusForbidden, postgresHTTPSecret(t))
	if institutionMemberHTTPCommitEvidence(t, connection) != beforeReplay {
		t.Fatal("目标停用后的原回执恢复或新请求拒绝产生了额外写入")
	}

	failureKey := postgresHTTPSecret(t)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_org_http_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated organization receipt failure'; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE TRIGGER reject_org_http_receipt BEFORE INSERT ON org_operation_requests FOR EACH ROW WHEN (NEW.request_key='`+failureKey+`') EXECUTE FUNCTION reject_org_http_receipt()`); err != nil {
		t.Fatal(err)
	}
	var courseRows int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM courses WHERE organization_id=$1`, organization.ID).Scan(&courseRows); err != nil {
		t.Fatal(err)
	}
	before := institutionMemberHTTPCommitEvidence(t, connection)
	failedInput := education.InstitutionCourseInput{
		Title: "不能部分写入的课程", Status: "draft",
		Lessons: []education.Lesson{{Title: "第一课", Content: "必须回滚"}}, RequestKey: failureKey,
	}
	failed := institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/courses", session.AccessToken, failedInput, http.StatusServiceUnavailable, postgresHTTPSecret(t))
	var afterRows int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM courses WHERE organization_id=$1`, organization.ID).Scan(&afterRows); err != nil {
		t.Fatal(err)
	}
	if afterRows != courseRows || institutionMemberHTTPCommitEvidence(t, connection) != before {
		t.Fatal("命令回执故障提交了部分课程、审计或兼容状态")
	}
	if !responseCacheHeaders(failed) {
		t.Fatal("503 命令回执响应没有保持私有无缓存边界")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_org_http_receipt ON org_operation_requests`); err != nil {
		t.Fatal(err)
	}
	refreshed := cmsHTTPData[app.OrgSession](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/auth/refresh", "", map[string]string{
		"refreshToken": session.RefreshToken,
	}, http.StatusOK, postgresHTTPSecret(t)))
	if refreshed.AccessToken == "" || refreshed.RefreshToken == "" {
		t.Fatal("机构刷新成功响应缺少新会话")
	}
}

func responseCacheHeaders(response interface {
	Header() http.Header
}) bool {
	return response.Header().Get("Cache-Control") == "private, no-store" && response.Header().Get("Pragma") == "no-cache"
}
