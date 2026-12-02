package database

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func institutionCommandRows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"courses", "lessons", "org_templates", "org_exhibitions", "classes", "class_courses", "org_members", "org_member_classes", "class_members", "users", "sessions", "point_accounts", "point_ledger", "assignments", "submissions", "course_lesson_progress", "org_featured_works", "organizations", "org_operation_requests", "audit_logs", "user_notifications", "application_state", "application_state_commits"} {
		var body string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&body); err != nil {
			t.Fatal(err)
		}
		result[table] = body
	}
	return result
}

func TestInstitutionCommandClassCurrentTenantOrderAndOriginalReplay(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", Role: "teacher", DisplayName: "过期名称", TokenID: "org-session-access"}
	input := education.InstitutionClassInput{Name: "SQL班级", Grade: "四年级", TeacherID: "teacher", CourseIDs: []string{"public-course", "private-course"}, RequestKey: "original-class-command"}
	if _, err := connection.Exec(ctx, `UPDATE users SET nickname='SQL当前教师' WHERE id='teacher'`); err != nil {
		t.Fatal(err)
	}
	class, err := store.CreateInstitutionClass(ctx, actor, input)
	if err != nil || class.TeacherName != "SQL当前教师" || !reflect.DeepEqual(class.CourseIDs, input.CourseIDs) {
		t.Fatal("班级未核对当前SQL教师或保留课程顺序", err)
	}
	before := institutionCommandRows(t, connection)
	replayed, err := store.CreateInstitutionClass(ctx, actor, input)
	if err != nil || !projectionEqual(class, replayed) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("班级原请求重复创建或审计", err)
	}
	changed := input
	changed.Name = "另一个班级"
	_, err = store.CreateInstitutionClass(ctx, actor, changed)
	requireCommandBusinessError(t, err, 409)
	other := input
	other.RequestKey = "invalid-teacher-command"
	other.TeacherID = "foreign"
	_, err = store.CreateInstitutionClass(ctx, actor, other)
	requireCommandBusinessError(t, err, 400)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("失败班级留下部分写入")
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal("直接班级补丁不能继续兼容提交", err)
	}
	state, err := store.LoadInstitution(ctx, actor, "classes.read")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, value := range state.Classes {
		if value.ID == class.ID {
			found = true
			if !reflect.DeepEqual(value.CourseIDs, input.CourseIDs) {
				t.Fatal("读取丢失原课程顺序")
			}
		}
	}
	if !found {
		t.Fatal("直接创建班级没有进入当前读取")
	}
}

func TestInstitutionCommandClassRollbackEveryStepAndSessionRevocation(t *testing.T) {
	for _, table := range []string{"classes", "class_courses", "org_operation_requests", "audit_logs", "application_state", "application_state_commits"} {
		t.Run(table, func(t *testing.T) {
			store, connection, _ := openDirectoryFixture(t)
			ctx := context.Background()
			before := institutionCommandRows(t, connection)
			if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_institution_step() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated institution write failure'; END $$;CREATE TRIGGER fail_institution_step BEFORE INSERT OR UPDATE ON `+pgx.Identifier{table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION fail_institution_step()`); err != nil {
				t.Fatal(err)
			}
			_, err := store.CreateInstitutionClass(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}, education.InstitutionClassInput{Name: "不能部分创建", CourseIDs: []string{"public-course"}, RequestKey: "rollback-class-command"})
			if err == nil || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
				t.Fatal("机构命令失败留下部分记录", err)
			}
		})
	}
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='org-session'`); err != nil {
		t.Fatal(err)
	}
	_, err := store.CreateInstitutionClass(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}, education.InstitutionClassInput{Name: "已退出不能创建"})
	requireCommandBusinessError(t, err, 401)
}

func TestInstitutionCommandAssignmentTeacherScopeAndOriginalDueTime(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access", Role: "owner"}
	input := education.InstitutionAssignmentInput{ClassID: "class-a", CourseID: "private-course", Title: "原默认期限作业", RequestKey: "teacher-assignment-command"}
	created, err := store.CreateInstitutionAssignment(ctx, teacher, input)
	if err != nil || created.TotalCount != 1 || !created.DueAt.After(created.CreatedAt) {
		t.Fatal("教师班级作业或有效人数不正确", err)
	}
	before := institutionCommandRows(t, connection)
	duplicate, err := store.CreateInstitutionAssignment(ctx, teacher, input)
	if err != nil || !projectionEqual(created, duplicate) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("原默认期限作业重复提交", err)
	}
	input.RequestKey = "foreign-class-assignment"
	input.ClassID, input.CourseID = "class-b", ""
	_, err = store.CreateInstitutionAssignment(ctx, teacher, input)
	requireCommandBusinessError(t, err, 403)
	input.RequestKey = "cross-operation-key"
	admin := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a"}
	if _, err := store.CreateInstitutionClass(ctx, admin, education.InstitutionClassInput{Name: "同键班级", RequestKey: input.RequestKey}); err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateInstitutionAssignment(ctx, admin, input)
	requireCommandBusinessError(t, err, 409)
}

func TestInstitutionCommandReviewFrozenZeroAndCurrentSQLConflict(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access"}
	current, err := store.LoadInstitution(ctx, actor, "classes.read")
	if err != nil || len(current.Submissions) == 0 {
		t.Fatal(err)
	}
	submitted := current.Submissions[0]
	input := education.InstitutionReviewInput{Score: 0, Feedback: "零分原点评", ExpectedSubmittedAt: &submitted.SubmittedAt, RequestKey: "original-review-command"}
	value, err := store.ReviewInstitutionSubmission(ctx, actor, submitted.ID, input)
	if err != nil || value.Score != 0 || value.Feedback != input.Feedback || value.ReviewedAt == nil {
		t.Fatal("真实点评零分或通知提交失败", err)
	}
	before := institutionCommandRows(t, connection)
	if _, err := connection.Exec(ctx, `UPDATE submissions SET content='学生后续内容',submitted_at=clock_timestamp(),status='submitted' WHERE id='submission-a'`); err != nil {
		t.Fatal(err)
	}
	original, err := store.ReviewInstitutionSubmission(ctx, actor, submitted.ID, input)
	if err != nil || !projectionEqual(original, value) {
		t.Fatal("原点评不再冻结或覆盖新提交", err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM user_notifications WHERE title='作业已点评'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("重放点评重复通知", err)
	}
	if before["org_operation_requests"] != institutionCommandRows(t, connection)["org_operation_requests"] {
		t.Fatal("原点评回执被改写")
	}
	input.RequestKey = "new-stale-review-command"
	_, err = store.ReviewInstitutionSubmission(ctx, actor, submitted.ID, input)
	requireCommandBusinessError(t, err, 409)
}

func TestInstitutionCommandFeaturedDeleteSettingsAndNonSuperuserRLS(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_institution"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS;GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`;GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`;DROP ROLE `+role)
		if err != nil {
			t.Error(err)
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET search_path TO `+pgx.Identifier{schema}.Sanitize()+`,public;SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	limited := &StateStore{pool: pool}
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	value, err := limited.SetInstitutionFeaturedWork(ctx, actor, "student-work", education.InstitutionFeaturedInput{Note: "当前学生作品", Sort: 0, RequestKey: "original-featured-set"}, true)
	if err != nil || value.WorkID != "student-work" {
		t.Fatal("真实RLS推荐失败", err)
	}
	removed, err := limited.SetInstitutionFeaturedWork(ctx, actor, "student-work", education.InstitutionFeaturedInput{RequestKey: "original-featured-remove"}, false)
	if err != nil || removed.WorkID != value.WorkID {
		t.Fatal("真实RLS取消推荐失败", err)
	}
	before := institutionCommandRows(t, connection)
	if _, err := limited.SetInstitutionFeaturedWork(ctx, actor, "student-work", education.InstitutionFeaturedInput{RequestKey: "original-featured-remove"}, false); err != nil || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("取消原请求重复执行", err)
	}
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil || store.Save(ctx, 1, payload) != nil {
		t.Fatal("删除精确补丁不能继续兼容提交", err)
	}
	settings, err := limited.UpdateInstitutionSettings(ctx, actor, education.InstitutionSettingsInput{Name: "当前机构名称", BrandColor: "#123456", RequestKey: "original-settings-command"})
	if err != nil || settings.Name != "当前机构名称" {
		t.Fatal("真实RLS精确设置UPDATE失败", err)
	}
	_, err = limited.CreateInstitutionClass(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-b", TokenID: "org-session-access"}, education.InstitutionClassInput{Name: "跨租户班级"})
	requireCommandBusinessError(t, err, 403)
}

func TestInstitutionCommandLessonAndSubmissionCurrentUserAndNoDuplicateWrite(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	student := identity.Actor{UserID: "student"}
	value, err := store.SetLessonCompletion(ctx, student, "private-course", "private-one", true)
	if err != nil || value.CompletedLessons != 2 {
		t.Fatal("原学习记录或完成状态不正确", err)
	}
	before := institutionCommandRows(t, connection)
	if _, err := store.SetLessonCompletion(ctx, student, "private-course", "private-one", true); err != nil || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("相同完成状态重复写入", err)
	}
	if _, err := store.SetLessonCompletion(ctx, student, "private-course", "private-one", false); err != nil {
		t.Fatal(err)
	}
	_, err = store.SetLessonCompletion(ctx, identity.Actor{UserID: "foreign"}, "private-course", "private-one", true)
	requireCommandBusinessError(t, err, 404)
	current, err := loadSubmissionForTest(t, connection)
	if err != nil {
		t.Fatal(err)
	}
	prior := current.SubmittedAt.Format(time.RFC3339Nano)
	input := education.SubmissionInput{Content: "SQL学生下一版原文", ExpectedSubmittedAt: &prior}
	submitted, err := store.SubmitInstitutionAssignment(ctx, student, "assignment-a", input)
	if err != nil || submitted.Status != "submitted" || submitted.Content != input.Content || submitted.ReviewedAt != nil {
		t.Fatal("学生提交没有按当前SQL原版本保存", err)
	}
	before = institutionCommandRows(t, connection)
	if _, err := store.SubmitInstitutionAssignment(ctx, student, "assignment-a", input); err != nil || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("同内容提交改变原结果", err)
	}
	input.Content = "过期提交"
	_, err = store.SubmitInstitutionAssignment(ctx, student, "assignment-a", input)
	requireCommandBusinessError(t, err, 409)
}

func loadSubmissionForTest(t *testing.T, connection *pgx.Conn) (*education.AssignmentSubmission, error) {
	t.Helper()
	var body []byte
	if err := connection.QueryRow(context.Background(), `SELECT to_jsonb(s) FROM submissions s WHERE id='submission-a'`).Scan(&body); err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.AssignmentSubmission](body, educationSubmissionRenames)
	return &value, err
}

func TestInstitutionCommandMigrationDowngradePreservesOriginalResults(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	if _, err := store.CreateInstitutionClass(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-a"}, education.InstitutionClassInput{Name: "原证据班级", RequestKey: "original-migration-class"}); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000071_institution_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err == nil {
		t.Fatal("已初始化机构命令和原结果仍允许有损降级")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(institutionCommandRows(t, connection))
	if len(encoded) == 0 {
		t.Fatal("原证据未保留")
	}
}

func TestInstitutionCommandLostCommitReplyDoesNotRecreateClass(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, false)
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	input := education.InstitutionClassInput{Name: "提交回复丢失的班级", RequestKey: "lost-original-class"}
	armed.Store(true)
	_, err := fault.CreateInstitutionClass(ctx, actor, input)
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) {
		t.Fatal("原机构提交回复丢失没有保留未知状态", err)
	}
	if _, err := store.CreateInstitutionClass(ctx, actor, education.InstitutionClassInput{Name: "后续正常班级", RequestKey: "later-class-command"}); err != nil {
		t.Fatal(err)
	}
	outcome, err := fault.ResolvePendingCommit(ctx)
	if err != nil || !outcome.Known || !outcome.Committed {
		t.Fatal("原机构事务不能通过准确提交证据恢复", err)
	}
	if _, _, err := fault.Load(ctx); err != nil {
		t.Fatal(err)
	}
	before := institutionCommandRows(t, connection)
	if _, err := fault.CreateInstitutionClass(ctx, actor, input); err != nil || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("机构原提交恢复后重复创建班级或审计", err)
	}
}

func TestInstitutionCommandEducationFailuresRollbackAndRevokedUser(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	for _, table := range []string{"submissions", "user_notifications", "audit_logs", "org_operation_requests", "application_state", "application_state_commits"} {
		t.Run(table, func(t *testing.T) {
			before := institutionCommandRows(t, connection)
			if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_institution_review() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated education command failure'; END $$;CREATE TRIGGER fail_institution_review BEFORE INSERT OR UPDATE ON `+pgx.Identifier{table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION fail_institution_review()`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_, err := connection.Exec(ctx, `DROP TRIGGER fail_institution_review ON `+pgx.Identifier{table}.Sanitize()+`;DROP FUNCTION fail_institution_review()`)
				if err != nil {
					t.Error(err)
				}
			})
			_, err := store.ReviewInstitutionSubmission(ctx, identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access"}, "submission-a", education.InstitutionReviewInput{Score: 0, Feedback: "不能部分点评", RequestKey: "rollback-original-review"})
			if err == nil || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
				t.Fatal("点评失败留下部分正文、通知、审计或回执", err)
			}
		})
	}
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	_, err := store.SetLessonCompletion(ctx, actor, "public-course", "public-one", true)
	requireCommandBusinessError(t, err, 401)
}
