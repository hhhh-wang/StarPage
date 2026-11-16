package httpserver

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
)

func TestPostgresHTTPSchoolLibraryTeacherScopeQuotaAndAdminJobs(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	root := identity.Actor{}
	for _, account := range first.service.AdminAccounts() {
		if account.Admin.Role == "super_admin" {
			root.AdminID = account.Admin.ID
			break
		}
	}
	password := postgresHTTPSecret(t)
	var organization *identity.Organization
	func() {
		release, err := first.service.BeginStateMutation(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		if _, err := first.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "school-jobs-operator", DisplayName: "隔离任务操作员", Role: "operator", Password: password, Reason: "真实任务读取验证"}); err != nil {
			t.Fatal(err)
		}
		organization, err = first.service.CreateAdminOrganization(root, app.AdminOrganizationInput{Name: "机构作品隔离学校", Code: "SCHOOL_JOBS", AdminUsername: "school-jobs-owner", AdminPassword: password, QuotaPoints: 1000, StorageQuotaMB: 100})
		if err != nil {
			t.Fatal(err)
		}
		if err := first.service.Persist(ctx); err != nil {
			t.Fatal(err)
		}
	}()
	operator := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: "school-jobs-operator", Password: password}, http.StatusOK))
	owner := cmsHTTPData[app.OrgSession](t, first.request(t, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{OrganizationCode: organization.Code, Username: "school-jobs-owner", Password: password}, http.StatusOK))
	teacher := cmsHTTPData[app.OrgMemberView](t, first.request(t, http.MethodPost, "/api/org/v1/members", owner.AccessToken, app.CreateOrgMemberInput{Role: "teacher", Name: "仅任课关系教师", Phone: "1" + strings.Repeat("0", 9) + "6", Password: password}, http.StatusCreated))
	class := cmsHTTPData[education.ClassGroup](t, first.request(t, http.MethodPost, "/api/org/v1/classes", owner.AccessToken, app.CreateClassInput{Name: "任课关系班级", TeacherID: teacher.User.ID}, http.StatusCreated))
	otherClass := cmsHTTPData[education.ClassGroup](t, first.request(t, http.MethodPost, "/api/org/v1/classes", owner.AccessToken, app.CreateClassInput{Name: "另一班级"}, http.StatusCreated))
	student := cmsHTTPData[app.OrgMemberView](t, first.request(t, http.MethodPost, "/api/org/v1/members", owner.AccessToken, app.CreateOrgMemberInput{Role: "student", Name: "机构作品学生", Phone: "1" + strings.Repeat("0", 9) + "7", Password: password, ClassIDs: []string{class.ID}}, http.StatusCreated))
	var work *app.WorkDetail
	func() {
		mutation, release, err := first.service.BeginStateMutationContext(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		work, err = first.service.CreateWorkContext(mutation, identity.Actor{UserID: student.User.ID}, content.CreateWorkInput{Type: "book", Title: "机构已提交原稿", Ratio: "4:3"}, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := first.service.Persist(ctx); err != nil {
			t.Fatal(err)
		}
	}()
	teacherSession := cmsHTTPData[app.OrgSession](t, first.request(t, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{OrganizationCode: organization.Code, Username: teacher.User.Phone, Password: password}, http.StatusOK))
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "8", Password: password, Nickname: "任务隔离作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	job := cmsHTTPData[ai.Job](t, first.request(t, http.MethodPost, "/api/v1/tools/chat/runs", author.AccessToken, map[string]any{"prompt": "真实队列读取测试"}, http.StatusAccepted))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	works := cmsHTTPData[[]content.Work](t, replica.request(t, http.MethodGet, "/api/org/v1/works?organizationId=foreign-school", teacherSession.AccessToken, nil, http.StatusOK))
	if len(works) != 1 || works[0].ID != work.Work.ID {
		t.Fatal("TeacherID 任课教师真实目录遗漏作品或切换到其他机构")
	}
	previewPath := "/api/org/v1/works/" + work.Work.ID + "/preview"
	preview := cmsHTTPData[app.WorkDetail](t, replica.request(t, http.MethodGet, previewPath, teacherSession.AccessToken, nil, http.StatusOK))
	if preview.Document == nil || preview.Book == nil {
		t.Fatal("实际教师预览未返回已提交结构化原稿")
	}
	quota := cmsHTTPData[orgadmin.Quota](t, replica.request(t, http.MethodGet, "/api/org/v1/quota", teacherSession.AccessToken, nil, http.StatusOK))
	if quota.Scope != "teacher" || len(quota.Allocations) != 1 || quota.Allocations[0].UserID != student.User.ID {
		t.Fatal("真实配额未限制到教师负责学生")
	}
	page := cmsHTTPData[app.JobList](t, replica.request(t, http.MethodGet, "/api/admin/v1/jobs?page=1&q="+job.ID, operator.AccessToken, nil, http.StatusOK))
	if page.Total != 1 || page.Items[0].ID != job.ID {
		t.Fatal("实际任务分页没有读取已提交任务")
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/jobs/"+job.ID, operator.AccessToken, nil, http.StatusOK)
	if _, err := connection.Exec(ctx, `UPDATE org_member_classes SET class_id=$1 WHERE member_id=$2`, otherClass.ID, student.Member.ID); err != nil {
		t.Fatal(err)
	}
	if works := cmsHTTPData[[]content.Work](t, replica.request(t, http.MethodGet, "/api/org/v1/works", teacherSession.AccessToken, nil, http.StatusOK)); len(works) != 0 {
		t.Fatal("真实教师目录未撤销移班作品")
	}
	replica.request(t, http.MethodGet, previewPath, teacherSession.AccessToken, nil, http.StatusNotFound)
	quota = cmsHTTPData[orgadmin.Quota](t, replica.request(t, http.MethodGet, "/api/org/v1/quota", teacherSession.AccessToken, nil, http.StatusOK))
	if len(quota.Allocations) != 0 {
		t.Fatal("真实教师配额保留了已移班学生")
	}
	for _, fault := range []struct{ table, path, token string }{{"generation_jobs", "/api/admin/v1/jobs?page=1", operator.AccessToken}, {"works", "/api/org/v1/works", owner.AccessToken}, {"point_accounts", "/api/org/v1/quota", owner.AccessToken}} {
		if _, err := connection.Exec(ctx, `ALTER TABLE `+fault.table+` RENAME TO `+fault.table+`_school_unavailable`); err != nil {
			t.Fatal(err)
		}
		failed := replica.request(t, http.MethodGet, fault.path, fault.token, nil, http.StatusServiceUnavailable)
		if strings.Contains(failed.Body.String(), "_school_unavailable") || strings.Contains(failed.Body.String(), "SELECT") || !strings.Contains(failed.Body.String(), "1507") {
			t.Fatal("真实读取故障未关闭旧成功结果或泄露内部存储")
		}
		if _, err := connection.Exec(ctx, `ALTER TABLE `+fault.table+`_school_unavailable RENAME TO `+fault.table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE org_admin_id=$1`, owner.Admin.ID); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, "/api/org/v1/works", owner.AccessToken, nil, http.StatusUnauthorized)
}
