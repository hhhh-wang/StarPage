package database

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func statisticsFixtureBody(t *testing.T) map[string]any {
	t.Helper()
	body := communityFixtureBody(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	registered := time.Date(now.Year(), now.Month(), now.Day(), 8, 0, 0, 0, time.UTC).AddDate(0, 0, -10)
	users := body["users"].(map[string]*identity.User)
	for _, user := range users {
		user.CreatedAt = registered
		user.UpdatedAt = registered
		user.LastLoginAt = &now
	}
	body["admins"].(map[string]*identity.Admin)["admin"].Role = "super_admin"
	start := now.Add(-3 * time.Minute).Add(789 * time.Nanosecond)
	end := start.Add(2345*time.Microsecond + 67*time.Nanosecond)
	body["jobsById"] = map[string]*ai.Job{
		"observed-success": {ID: "observed-success", OwnerID: "owner", Capability: ai.CapImage, Provider: "statistics-provider", Model: "statistics-model", Status: ai.JobSucceeded, Progress: 100, Input: map[string]any{"prompt": "private-statistics-content"}, Cost: 10, OriginalCost: 10, CostMicros: 1500000, CreatedAt: start, StartedAt: &start, CompletedAt: &end, Attempts: 1},
		"pending-job":      {ID: "pending-job", OwnerID: "owner", Capability: ai.CapImage, Status: ai.JobQueued, Input: map[string]any{}, Cost: 20, OriginalCost: 20, CreatedAt: start},
	}
	body["accounts"] = map[string]*billing.Account{"owner": {UserID: "owner", Balance: 70, Held: 20, UpdatedAt: now}, "student": {UserID: "student", Balance: 123, Held: 0, UpdatedAt: now}}
	body["ledger"] = []*billing.LedgerEntry{{ID: "statistics-reserve", UserID: "owner", RefID: "observed-success", Type: billing.LedgerReserve, Amount: -10, BalanceAfter: 90, HeldAfter: 10, CreatedAt: start}, {ID: "statistics-settle", UserID: "owner", RefID: "observed-success", Type: billing.LedgerSettle, Amount: 0, BalanceAfter: 90, HeldAfter: 0, CreatedAt: end}, {ID: "statistics-pending", UserID: "owner", RefID: "pending-job", Type: billing.LedgerReserve, Amount: -20, BalanceAfter: 70, HeldAfter: 20, CreatedAt: now}}
	body["userEvents"] = []*admin.UserEvent{{ID: "observed-d1", UserID: "owner", Kind: "login", Source: "statistics", OccurredAt: registered.AddDate(0, 0, 1)}, {ID: "observed-d7", UserID: "owner", Kind: "read", Source: "statistics", OccurredAt: registered.AddDate(0, 0, 7).Add(123 * time.Nanosecond)}, {ID: "future-event", UserID: "owner", Kind: "login", Source: "statistics", OccurredAt: now.Add(time.Hour)}}
	body["audits"] = []*admin.AuditLog{{ID: "statistics-audit", ActorID: "admin", ActorType: "admin", ActorName: "隔离统计管理员", Action: "statistics.fixture", ResourceType: "statistics", ResourceID: "private-statistics-target", Summary: "隔离统计审计", Before: map[string]any{"original": "private-statistics-content"}, CreatedAt: end}}
	body["orders"] = map[string]*billing.Order{"statistics-payment": {ID: "statistics-payment", UserID: "owner", Kind: "points", ProductID: "points_300", ProductName: "隔离积分包", AmountCents: 1900, Points: 300, Status: billing.OrderPaid, PaymentMethod: "mock", PaidAt: &end, CreatedAt: start}}
	body["classes"] = map[string]*education.ClassGroup{"class-a": {ID: "class-a", OrganizationID: "org-a", Name: "当前班级", TeacherID: "teacher", CourseIDs: []string{"private-course", "public-course"}, CreatedAt: registered}, "class-b": {ID: "class-b", OrganizationID: "org-a", Name: "其他班级", CourseIDs: []string{}, CreatedAt: registered}}
	members := body["orgMembers"].(map[string]*identity.OrgMember)
	members["teacher-member"].ClassIDs = []string{"class-a"}
	members["student-member"].ClassIDs = []string{"class-a"}
	body["courses"] = map[string]*education.Course{"private-course": {ID: "private-course", SchoolID: "org-a", Title: "当前校本课程", Status: "published", CreatedAt: registered, UpdatedAt: registered, Lessons: []education.Lesson{{ID: "private-one", Title: "第一课", Sort: 1}, {ID: "private-two", Title: "第二课", Sort: 2}}}, "public-course": {ID: "public-course", Title: "公开分配课程", Status: "published", CreatedAt: registered, UpdatedAt: registered, Lessons: []education.Lesson{{ID: "public-one", Title: "公开课", Sort: 1}}}}
	body["courseLessonProgress"] = map[string]map[string]map[string]time.Time{"student": {"private-course": {"private-one": now.Add(-time.Hour).Add(345 * time.Nanosecond), "private-two": now.Add(time.Hour)}, "public-course": {"public-one": now.Add(-2 * time.Hour)}}}
	body["assignments"] = map[string]*education.Assignment{"assignment-a": {ID: "assignment-a", OrganizationID: "org-a", ClassID: "class-a", CourseID: "private-course", Title: "当前作业", Status: "active", CreatedAt: registered}}
	body["assignmentSubmissions"] = map[string]*education.AssignmentSubmission{"submission-a": {ID: "submission-a", AssignmentID: "assignment-a", OrganizationID: "org-a", ClassID: "class-a", StudentID: "student", StudentName: "隔离学生", Content: "有效提交", Status: "reviewed", SubmittedAt: now.Add(-time.Hour), ReviewedAt: &end, ReviewedBy: "原教师点评"}}
	body["works"].(map[string]*content.Work)["student-work"] = &content.Work{ID: "student-work", OwnerID: "student", OwnerName: "隔离学生", Type: "book", Title: "实际公开学生作品", Ratio: "4:3", Status: "draft", CreatedAt: registered, UpdatedAt: now}
	document := &editor.Document{SchemaVersion: 1, WorkID: "student-work", Revision: 1, Meta: editor.Meta{Title: "实际公开学生作品", Ratio: "4:3"}, UpdatedAt: now, Pages: []editor.Page{{ID: "student-page", Index: 0, Kind: "page", Ratio: "4:3", Objects: []editor.CanvasObject{}}}}
	body["documents"].(map[string]*editor.Document)[document.WorkID] = document
	body["revisions"].(map[string][]*editor.Revision)[document.WorkID] = []*editor.Revision{{ID: "student-revision", WorkID: document.WorkID, Revision: 1, Document: *document, Label: "原学生发布版", CreatedAt: now}}
	body["publications"].(map[string]*editor.Publication)["student-publication"] = &editor.Publication{ID: "student-publication", WorkID: "student-work", AuthorID: "student", Title: document.Meta.Title, Kind: "book", RevisionID: "student-revision", Revision: 1, Ratio: "4:3", Status: "published", Pages: document.Pages, CreatedAt: now, PublishedAt: &now}
	return body
}

func openStatisticsFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	writer, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(writer.Close)
	writer.EnableWorkerQueue(true)
	if _, _, err := writer.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body := statisticsFixtureBody(t)
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	if _, _, err := reader.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return writer, reader, connection, body
}

func TestStatisticsRepositoryCurrentPermissionsAndPreciseDuration(t *testing.T) {
	_, reader, connection, body := openStatisticsFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "operator", TokenID: "admin-session-access"}
	dashboard, err := reader.LoadAdminDashboard(ctx, actor)
	if err != nil || dashboard["users"] != int64(4) || dashboard["publishedWorks"] != int64(3) || dashboard["pointsSpent"] != int64(10) || dashboard["revenueCents"] != int64(1900) {
		t.Fatal("概览关系读取或公开/积分范围不一致", dashboard, err)
	}
	encoded, _ := json.Marshal(dashboard)
	if strings.Contains(string(encoded), "private-statistics-content") {
		t.Fatal("最近任务把原提示词放入统计响应")
	}
	report, err := reader.LoadAdminAnalytics(ctx, actor)
	if err != nil || report.DurationSamples != 1 || report.AverageJobMillis != 2.3 || report.Costs[0].PointsCost != 10 || report.Costs[0].DurationSamples != 1 || report.ActiveUsers7d != 1 || report.EventCount7d != 1 {
		t.Fatal("准确时间、样本、事件或成本来源错误", report, err)
	}
	job, err := reader.LoadJob(ctx, "owner", "observed-success")
	expected := body["jobsById"].(map[string]*ai.Job)["observed-success"]
	if err != nil || !job.CreatedAt.Equal(expected.CreatedAt) || !job.CompletedAt.Equal(*expected.CompletedAt) {
		t.Fatal("领域任务读取丢失原纳秒", err)
	}
	metrics, err := reader.LoadRuntimeMetrics(ctx)
	if err != nil || metrics.QueueDepth != 1 || metrics.PointsBalance != 193 || metrics.PendingReviews != 1 {
		t.Fatal("运行指标没有读取持久队列或当前账户", metrics, err)
	}
	if strings.Contains(metrics.PrometheusText(), "private-statistics-content") || strings.Contains(metrics.PrometheusText(), "owner") {
		t.Fatal("运行指标暴露身份或原正文")
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='admin-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadAdminDashboard(ctx, actor); err == nil {
		t.Fatal("撤销会话仍读取统计")
	}
	actor.TokenID = ""
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='operator' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	actor.Role = "super_admin"
	dashboard, err = reader.LoadAdminDashboard(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := dashboard["revenueCents"]; exists {
		t.Fatal("伪造角色读取了财务统计")
	}
	if _, err := reader.LoadAdminAnalytics(ctx, actor); err == nil {
		t.Fatal("非财务角色读取成本统计")
	}
}

func TestStatisticsInstitutionUsesActualMembersClassesAndCurrentPublication(t *testing.T) {
	_, reader, connection, _ := openStatisticsFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", Role: "teacher", TokenID: "org-session-access"}
	report, err := reader.LoadOrgOverview(ctx, actor, "dashboard.read")
	if err != nil || report.Overview.StudentCount != 1 || report.Overview.TeacherCount != 1 || report.Overview.WorkCount != 1 || report.Overview.Published != 1 || report.Overview.CompletionRate != 66.7 || report.Overview.LearningStudents != 1 {
		t.Fatal("机构口径未复用有效成员/原课程/公开作品", report, err)
	}
	export, err := reader.LoadOrgOverview(ctx, actor, "learning.export")
	if err != nil || export.Balances["student"] != 123 || export.Overview.CompletionRate != report.Overview.CompletionRate {
		t.Fatal("概览与导出不共用结果", export, err)
	}
	school, err := reader.LoadInstitution(ctx, actor, "submissions.review")
	if err != nil || len(school.Submissions) != 1 || school.Submissions[0].Status != "reviewed" || school.Submissions[0].ReviewedBy != "原教师点评" || export.Overview.ClassActivity[0].ReviewedAssignments != 1 {
		t.Fatal("已点评提交未从教育仓储原样往返", school, err)
	}
	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a", Role: "owner", TokenID: "teacher-session-access"}
	if scoped, err := reader.LoadOrgOverview(ctx, teacher, "dashboard.read"); err != nil || scoped.Overview.Scope != "classes" || scoped.Overview.ClassCount != 1 || scoped.Overview.StudentCount != 1 {
		t.Fatal("教师范围被伪造角色放大", scoped, err)
	}
	if _, err := reader.LoadOrgOverview(ctx, teacher, "learning.export"); err == nil {
		t.Fatal("教师取得机构学情导出权限")
	}
	platform, err := reader.LoadAdminLearning(ctx, identity.Actor{AdminID: "admin"}, "courses.read")
	if err != nil || platform.Students != 1 || platform.CompletionRate != 66.7 || platform.Published != 1 {
		t.Fatal("平台与机构学情范围不一致", platform, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_member_classes SET class_id='class-b' WHERE member_id='student-member'`); err != nil {
		t.Fatal(err)
	}
	if scoped, err := reader.LoadOrgOverview(ctx, teacher, "dashboard.read"); err != nil || scoped.Overview.StudentCount != 0 || scoped.Overview.WorkCount != 0 {
		t.Fatal("学生移班后教师仍读取原班学情", scoped, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE publications SET status='unpublished' WHERE id='student-publication'`); err != nil {
		t.Fatal(err)
	}
	if current, err := reader.LoadOrgOverview(ctx, actor, "dashboard.read"); err != nil || current.Overview.Published != 0 {
		t.Fatal("下架的学生作品继续计入公开总数", current, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id='student-member'`); err != nil {
		t.Fatal(err)
	}
	if current, err := reader.LoadOrgOverview(ctx, actor, "dashboard.read"); err != nil || current.Overview.StudentCount != 0 || current.Overview.WorkCount != 0 {
		t.Fatal("停用成员仍计入当前机构", current, err)
	}
}

func TestStatisticsTimestampFailureRollsBackAndCannotRewriteHistory(t *testing.T) {
	writer, reader, connection, body := openStatisticsFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_statistics_timestamp() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.source_timestamps IS DISTINCT FROM OLD.source_timestamps THEN RAISE EXCEPTION 'isolated statistics timestamp failure'; END IF; RETURN NEW; END $$;CREATE TRIGGER fail_statistics_timestamp BEFORE UPDATE ON generation_jobs FOR EACH ROW EXECUTE FUNCTION fail_statistics_timestamp()`); err != nil {
		t.Fatal(err)
	}
	job := body["jobsById"].(map[string]*ai.Job)["pending-job"]
	job.Status = ai.JobRunning
	start := time.Now().UTC().Add(321 * time.Nanosecond)
	job.StartedAt = &start
	job.Attempts = 1
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil || !strings.Contains(err.Error(), "isolated statistics timestamp failure") {
		t.Fatal("统计时间回填故障未传播", err)
	}
	if saved, err := reader.LoadJob(ctx, "owner", job.ID); err != nil || saved.Status != ai.JobQueued || saved.StartedAt != nil {
		t.Fatal("统计时间故障留下部分任务状态", saved, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE point_ledger SET source_timestamps='{}'::jsonb WHERE id='statistics-settle'`); err == nil {
		t.Fatal("已保留的结算历史时间可改写")
	}
	if _, err := connection.Exec(ctx, `UPDATE user_activity_events SET occurred_at=clock_timestamp() WHERE id='observed-d1'`); err == nil {
		t.Fatal("已有留存事件可被重写")
	}
}

func TestStatisticsRepositoriesUseReadOnlyNonSuperuserRLS(t *testing.T) {
	_, reader, connection, _ := openStatisticsFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_statistics"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("statistics role cleanup failed")
		}
	})
	config := reader.pool.Config()
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET search_path TO `+pgx.Identifier{schema}.Sanitize()+`,public; SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var superuser, bypass bool
	if err := pool.QueryRow(ctx, `SELECT rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user`).Scan(&superuser, &bypass); err != nil || superuser || bypass {
		t.Fatal("统计夹具仍绕过行级权限", err)
	}
	store := &StateStore{pool: pool}
	actor := identity.Actor{AdminID: "admin", TokenID: "admin-session-access"}
	dashboard, err := store.LoadAdminDashboard(ctx, actor)
	if err != nil || dashboard["publishedWorks"] != int64(3) || dashboard["pointsSpent"] != int64(10) {
		t.Fatal("平台统计在实际 RLS 下丢失授权数据", dashboard, err)
	}
	analytics, err := store.LoadAdminAnalytics(ctx, actor)
	if err != nil || analytics.DurationSamples != 1 || analytics.ActiveUsers7d != 1 {
		t.Fatal("成本与事件在实际 RLS 下丢失授权数据", analytics, err)
	}
	metrics, err := store.LoadRuntimeMetrics(ctx)
	if err != nil || metrics.QueueDepth != 1 || metrics.PointsBalance != 193 {
		t.Fatal("运行指标在实际 RLS 下丢失已提交数据", metrics, err)
	}
	orgActor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	report, err := store.LoadOrgOverview(ctx, orgActor, "learning.export")
	if err != nil || report.Overview.StudentCount != 1 || report.Overview.CompletionRate != 66.7 || report.Balances["student"] != 123 {
		t.Fatal("机构学情在实际 RLS 下丢失班级、课时或账户", report, err)
	}
	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access"}
	if report, err := store.LoadOrgOverview(ctx, teacher, "dashboard.read"); err != nil || report.Overview.StudentCount != 1 || report.Overview.Scope != "classes" {
		t.Fatal("教师 RLS 范围错误", report, err)
	}
	if _, err := store.LoadOrgOverview(ctx, teacher, "learning.export"); err == nil {
		t.Fatal("教师 RLS 取得机构导出权限")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := statisticsScope(ctx, tx, "platform", nil); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "works", "generation_jobs", "point_ledger", "user_activity_events", "audit_logs", "orders", "course_lesson_progress"} {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil || count == 0 {
			t.Fatal("平台只读统计范围缺失", table, err)
		}
		if result, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()); err != nil || result.RowsAffected() != 0 {
			t.Fatal("统计读取策略允许删除业务或历史", table, err)
		}
	}
	if err := statisticsScope(ctx, tx, "organization", []string{"student"}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil || count != 1 {
		t.Fatal("统计主体范围可读取其他租户或教师", count, err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM point_ledger`).Scan(&count); err != nil || count != 0 {
		t.Fatal("机构统计可读取平台账本", count, err)
	}
}

func TestStatisticsMigrationEmptyRoundTripAndDowngradeProtection(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	body, err := os.ReadFile("../../../db/migrations/000058_statistics_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(body), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	_, _, populated, _ := openStatisticsFixture(t)
	if _, err := populated.Exec(ctx, parts[1]); err == nil {
		t.Fatal("已有原时间被有损降级")
	}
}
