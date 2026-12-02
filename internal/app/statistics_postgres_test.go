package app

import (
	"context"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresStatisticsReadsLatestFinanceWithoutCacheFallback(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	initial, err := s.AdminDashboardContext(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, s.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	// 固定旧实例缓存，避免后台定时刷新提前消除本测试的旧快照。
	releaseReplica, err := replica.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseReplica()
	var work *WorkDetail
	var order *billing.Order
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		work, err = s.CreateWorkContext(mutation, identity.Actor{UserID: session.User.ID}, content.CreateWorkInput{Type: "book", Title: "统计新关系作品", Ratio: "4:3"}, "")
		if err != nil {
			return err
		}
		order, err = s.CreateOrder(session.User.ID, CreateOrderInput{Kind: "points", ProductID: "points_300", IdempotencyKey: "statistics-order"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.PayOrder(session.User.ID, order.ID); return err }); err != nil {
		t.Fatal(err)
	}
	replica.mu.RLock()
	cacheUpdated := replica.works[work.Work.ID] != nil || replica.orders[order.ID] != nil
	replica.mu.RUnlock()
	if cacheUpdated {
		t.Fatal("夹具没有保留新作品和订单之前的缓存")
	}
	current, err := replica.AdminDashboardContext(ctx, actor)
	if err != nil || current["works"] != initial["works"].(int64)+1 || current["revenueCents"] != initial["revenueCents"].(int64)+order.AmountCents {
		t.Fatal("统计没有读取另一实例已提交作品或付款", current, err)
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE generation_jobs RENAME TO statistics_jobs_unavailable`); err != nil {
		t.Fatal(err)
	}
	_, err = replica.AdminDashboardContext(ctx, actor)
	requireOrgError(t, err, http.StatusServiceUnavailable)
	if strings.Contains(err.Error(), "statistics_jobs_unavailable") || strings.Contains(err.Error(), "SELECT") {
		t.Fatal("读取故障暴露数据库内容")
	}
	if _, err := replica.RuntimeMetricsContext(ctx); err == nil {
		t.Fatal("运行指标故障继续返回旧内存计数")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE statistics_jobs_unavailable RENAME TO generation_jobs`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='operator' WHERE id=$1`, actor.AdminID); err != nil {
		t.Fatal(err)
	}
	current, err = replica.AdminDashboardContext(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := current["revenueCents"]; exists {
		t.Fatal("伪造原角色放大了当前财务权限")
	}
	_, err = replica.AdminAnalyticsContext(ctx, actor)
	requireOrgError(t, err, http.StatusForbidden)
}

func TestPostgresStatisticsLearningExportsCommitBeforeReturningCSV(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	root := identityRepositorySuperActor(t, s)
	var organization *identity.Organization
	if err := s.runStateStep(ctx, func() error {
		var err error
		organization, err = s.CreateAdminOrganization(root, AdminOrganizationInput{Name: "=统计隔离学校", Code: "STATS_EXPORT", AdminUsername: "stats-owner", AdminPassword: orgTestSecret(t), QuotaPoints: 1000, StorageQuotaMB: 100})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Actor{OrganizationID: organization.ID, Role: "teacher", DisplayName: "伪造显示名", RequestID: "statistics-export-request"}
	for _, admin := range s.orgAdmins {
		if admin.OrganizationID == organization.ID {
			actor.AdminID = admin.ID
			break
		}
	}
	var class *education.ClassGroup
	var student, teacher *OrgMemberView
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		teacher, err = s.CreateOrgMemberContext(mutation, actor, CreateOrgMemberInput{Role: "teacher", Name: "当前统计教师", Phone: "1" + strings.Repeat("0", 9) + "1", Password: orgTestSecret(t)})
		if err != nil {
			return err
		}
		class, err = s.CreateOrgClassContext(mutation, actor, CreateClassInput{Name: "统计当前班级", TeacherID: teacher.User.ID})
		if err != nil {
			return err
		}
		student, err = s.CreateOrgMemberContext(mutation, actor, CreateOrgMemberInput{Role: "student", Name: "=当前统计学生", Phone: "1" + strings.Repeat("0", 9) + "2", Password: orgTestSecret(t), ClassIDs: []string{class.ID}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, s.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		_, err := s.CreateWorkContext(mutation, identity.Actor{UserID: student.User.ID}, content.CreateWorkInput{Type: "book", Title: "已提交统计学生作品", Ratio: "4:3"}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	view, err := replica.OrgDashboardContext(ctx, actor)
	if err != nil || view.WorkCount != 1 || view.StudentCount != 1 || view.TeacherCount != 1 {
		t.Fatal("旧实例未使用当前机构学情关系", view, err)
	}
	teacherActor := identity.Actor{UserID: teacher.User.ID, OrganizationID: organization.ID, Role: "owner"}
	if scoped, err := replica.OrgDashboardContext(ctx, teacherActor); err != nil || scoped.Scope != "classes" || scoped.WorkCount != 1 {
		t.Fatal("班级教师未按实际负责班级读取", scoped, err)
	}
	if body, _, err := replica.OrgLearningExportContext(ctx, teacherActor); err == nil || len(body) != 0 {
		t.Fatal("教师导出了整个机构的学情")
	}
	var auditCount int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_statistics_export_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action IN ('org.learning.export','admin.learning.export') THEN RAISE EXCEPTION 'isolated statistics export commit failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_statistics_export_audit BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fail_statistics_export_audit()`); err != nil {
		t.Fatal(err)
	}
	for _, export := range []func() ([]byte, string, error){func() ([]byte, string, error) { return replica.OrgLearningExportContext(ctx, actor) }, func() ([]byte, string, error) { return replica.AdminLearningExportContext(ctx, root) }} {
		body, filename, err := export()
		requireOrgError(t, err, http.StatusServiceUnavailable)
		if len(body) != 0 || filename != "" || strings.Contains(err.Error(), "isolated statistics") {
			t.Fatal("审计提交失败仍暴露了 CSV 或内部错误")
		}
	}
	var after int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&after); err != nil || after != auditCount {
		t.Fatal("导出失败留下部分审计", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_statistics_export_audit ON audit_logs`); err != nil {
		t.Fatal(err)
	}
	body, _, err := replica.OrgLearningExportContext(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(body), "\ufeff"))).ReadAll()
	if err != nil || len(rows)-1 != view.StudentCount+view.TeacherCount || !strings.Contains(string(body), "'=当前统计学生") {
		t.Fatal("CSV 与当前概览口径或公式转义不一致", err)
	}
	var auditActor, auditRequest string
	if err := connection.QueryRow(ctx, `SELECT actor_name,request_id FROM audit_logs WHERE action='org.learning.export' ORDER BY created_at DESC LIMIT 1`).Scan(&auditActor, &auditRequest); err != nil || auditActor == actor.DisplayName || auditRequest != actor.RequestID {
		t.Fatal("导出审计未使用实际身份和原请求", err)
	}
	platform, err := replica.AdminLearningAnalyticsContext(ctx, root, "courses.read")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range platform.Rows {
		if row.OrganizationID == organization.ID {
			found = true
			if row.Students != view.StudentCount || row.Works != view.WorkCount {
				t.Fatal("平台和机构未复用同一学情口径")
			}
		}
	}
	if !found {
		t.Fatal("平台学情遗漏已提交的有效机构")
	}
}
