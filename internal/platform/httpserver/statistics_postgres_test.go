package httpserver

import (
	"context"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresHTTPStatisticsCurrentRolesTenantScopeAndFailedCSVCommit(t *testing.T) {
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
		for _, role := range []string{"operator", "finance"} {
			if _, err := first.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "http-stats-" + role, DisplayName: "统计 HTTP " + role, Role: role, Password: password, Reason: "隔离统计路由验证"}); err != nil {
				t.Fatal(err)
			}
		}
		organization, err = first.service.CreateAdminOrganization(root, app.AdminOrganizationInput{Name: "统计 HTTP 学校", Code: "HTTP_STATS", AdminUsername: "http-stats-owner", AdminPassword: password, QuotaPoints: 1000, StorageQuotaMB: 100})
		if err != nil {
			t.Fatal(err)
		}
		if err := first.service.Persist(ctx); err != nil {
			t.Fatal(err)
		}
	}()
	operator := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: "http-stats-operator", Password: password}, http.StatusOK))
	finance := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: "http-stats-finance", Password: password}, http.StatusOK))
	owner := cmsHTTPData[app.OrgSession](t, first.request(t, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{OrganizationCode: organization.Code, Username: "http-stats-owner", Password: password}, http.StatusOK))
	class := cmsHTTPData[education.ClassGroup](t, first.request(t, http.MethodPost, "/api/org/v1/classes", owner.AccessToken, app.CreateClassInput{Name: "统计当前 HTTP 班级"}, http.StatusCreated))
	teacher := cmsHTTPData[app.OrgMemberView](t, first.request(t, http.MethodPost, "/api/org/v1/members", owner.AccessToken, app.CreateOrgMemberInput{Role: "teacher", Name: "HTTP 统计教师", Phone: "1" + strings.Repeat("0", 9) + "3", Password: password, ClassIDs: []string{class.ID}}, http.StatusCreated))
	first.request(t, http.MethodPost, "/api/org/v1/members", owner.AccessToken, app.CreateOrgMemberInput{Role: "student", Name: "=HTTP 统计学生", Phone: "1" + strings.Repeat("0", 9) + "4", Password: password, ClassIDs: []string{class.ID}}, http.StatusCreated)
	teacherSession := cmsHTTPData[app.OrgSession](t, first.request(t, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{OrganizationCode: organization.Code, Username: teacher.User.Phone, Password: password}, http.StatusOK))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	data := cmsHTTPData[map[string]any](t, replica.request(t, http.MethodGet, "/api/admin/v1/dashboard", operator.AccessToken, nil, http.StatusOK))
	if _, exists := data["revenueCents"]; exists {
		t.Fatal("运营员概览暴露财务汇总")
	}
	financeData := cmsHTTPData[map[string]any](t, replica.request(t, http.MethodGet, "/api/admin/v1/dashboard", finance.AccessToken, nil, http.StatusOK))
	if _, exists := financeData["revenueCents"]; !exists {
		t.Fatal("财务角色遗漏其授权汇总")
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/analytics", operator.AccessToken, nil, http.StatusForbidden)
	report := cmsHTTPData[admin.AnalyticsReport](t, replica.request(t, http.MethodGet, "/api/admin/v1/analytics", finance.AccessToken, nil, http.StatusOK))
	if len(report.Cohorts) != 14 || report.Cohorts[13].D1Ready || report.Cohorts[13].D7Ready {
		t.Fatal("真实分析路由缺少观察期字段或补造未完成留存")
	}
	view := cmsHTTPData[app.OrgDashboard](t, replica.request(t, http.MethodGet, "/api/org/v1/dashboard?organizationId=foreign-stats-tenant", owner.AccessToken, nil, http.StatusOK))
	if view.Organization.ID != organization.ID || view.StudentCount != 1 || view.TeacherCount != 1 || view.ClassCount != 1 {
		t.Fatal("机构概览允许查询参数切换租户或丢失有效成员")
	}
	teacherView := cmsHTTPData[app.OrgDashboard](t, replica.request(t, http.MethodGet, "/api/org/v1/dashboard", teacherSession.AccessToken, nil, http.StatusOK))
	if teacherView.Scope != "classes" || teacherView.StudentCount != 1 || teacherView.ClassCount != 1 {
		t.Fatal("真实教师路由未按负责班级读取")
	}
	replica.request(t, http.MethodGet, "/api/org/v1/learning/export", teacherSession.AccessToken, nil, http.StatusForbidden)
	replica.request(t, http.MethodGet, "/api/admin/v1/learning-analytics", finance.AccessToken, nil, http.StatusForbidden)
	learning := cmsHTTPData[app.AdminLearningAnalytics](t, replica.request(t, http.MethodGet, "/api/admin/v1/learning-analytics", operator.AccessToken, nil, http.StatusOK))
	found := false
	for _, row := range learning.Rows {
		if row.OrganizationID == organization.ID {
			found = true
			if row.Students != view.StudentCount || row.Teachers != view.TeacherCount {
				t.Fatal("平台与机构真实路由统计口径不同")
			}
		}
	}
	if !found {
		t.Fatal("平台学情遗漏有效机构")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_http_statistics_export() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action IN ('org.learning.export','admin.learning.export') THEN RAISE EXCEPTION 'isolated HTTP statistics audit failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_http_statistics_export BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fail_http_statistics_export()`); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ path, token string }{{"/api/admin/v1/learning-analytics/export", operator.AccessToken}, {"/api/org/v1/learning/export", owner.AccessToken}} {
		failed := replica.request(t, http.MethodGet, item.path, item.token, nil, http.StatusServiceUnavailable)
		if !strings.Contains(failed.Header().Get("Content-Type"), "application/json") || !strings.Contains(failed.Body.String(), "1504") || strings.Contains(failed.Body.String(), "isolated HTTP") || failed.Header().Get("Content-Disposition") != "" {
			t.Fatal("导出提交失败仍暴露 CSV、下载名或内部错误")
		}
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_http_statistics_export ON audit_logs`); err != nil {
		t.Fatal(err)
	}
	csvResponse := replica.request(t, http.MethodGet, "/api/org/v1/learning/export", owner.AccessToken, nil, http.StatusOK)
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(csvResponse.Body.String(), "\ufeff"))).ReadAll()
	if err != nil || len(rows)-1 != view.StudentCount+view.TeacherCount || !strings.Contains(csvResponse.Body.String(), "'=HTTP 统计学生") || !strings.Contains(csvResponse.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("真实 CSV 与概览范围、公式转义或下载头不一致", err)
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/learning-analytics/export", operator.AccessToken, nil, http.StatusOK)
	metrics := replica.request(t, http.MethodGet, "/metrics", "", nil, http.StatusOK)
	if !strings.Contains(metrics.Body.String(), "starpage_jobs_queue_depth") || !strings.Contains(metrics.Header().Get("Content-Type"), "text/plain") {
		t.Fatal("运行指标未输出 Prometheus 聚合格式")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE generation_jobs RENAME TO http_statistics_jobs_unavailable`); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ path, token string }{{"/api/admin/v1/dashboard", finance.AccessToken}, {"/api/admin/v1/analytics", finance.AccessToken}, {"/metrics", ""}} {
		failed := replica.request(t, http.MethodGet, item.path, item.token, nil, http.StatusServiceUnavailable)
		for _, private := range []string{"SELECT", "http_statistics_jobs_unavailable", "postgres", "password", "starpage_users_total"} {
			if strings.Contains(failed.Body.String(), private) {
				t.Fatal("统计读取故障暴露内部存储或旧成功指标", item.path)
			}
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE http_statistics_jobs_unavailable RENAME TO generation_jobs`); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/dashboard", finance.AccessToken, nil, http.StatusOK)
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='operator' WHERE id=$1`, finance.Admin.ID); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/analytics", finance.AccessToken, nil, http.StatusUnauthorized)
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE org_admin_id=$1`, owner.Admin.ID); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, "/api/org/v1/dashboard", owner.AccessToken, nil, http.StatusUnauthorized)
}
