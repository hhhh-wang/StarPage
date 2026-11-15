package database

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAccountReadFixture(t *testing.T) (*StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	store, connection, body := openAccountActivityFixture(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	last := now.Add(-24 * time.Hour).Add(789 * time.Nanosecond)
	body["dailyGrants"] = map[string]time.Time{"owner": last, "teacher": now.Add(-time.Minute).Add(987 * time.Nanosecond)}
	body["deletionRequests"] = map[string]*identity.DeletionRequest{"owner": {ID: "read-deletion", UserID: "owner", Status: "pending", Reason: "原注销说明", RequestedAt: last, ScheduledAt: last.Add(7 * 24 * time.Hour)}}
	body["guardianConsents"] = map[string][]*identity.GuardianConsent{"student": {{ID: "read-consent", MinorUserID: "student", GuardianName: "隔离监护人", GuardianPhone: "1" + strings.Repeat("0", 9) + "9", Relationship: "parent", Scopes: []string{"publish", "data_processing"}, PolicyVersion: "original-policy", Status: "active", VerifiedAt: last, CreatedAt: last, ExpiresAt: now.Add(365 * 24 * time.Hour).Add(789 * time.Nanosecond)}}}
	body["activities"] = map[string]*cms.Activity{"read-activity": {ID: "read-activity", Title: "当前活动", Kind: "competition", Level: "city", Status: "published", StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour), AllowSubmissions: true}}
	body["signups"] = map[string]*cms.ActivitySignup{"read-signup": {ID: "read-signup", ActivityID: "read-activity", UserID: "owner", Name: "原报名姓名", Phone: "1" + strings.Repeat("0", 10), Status: "pending", Note: "本人报名私有说明", CreatedAt: last, UpdatedAt: last}, "foreign-read-signup": {ID: "foreign-read-signup", ActivityID: "read-activity", UserID: "foreign", Name: "其他报名人", Status: "pending", Note: "private-foreign-signup", CreatedAt: now, UpdatedAt: now}}
	body["activitySubmissions"] = map[string]*cms.ActivitySubmission{"read-submission": {ID: "read-submission", ActivityID: "read-activity", UserID: "owner", UserName: "原公开参赛名", PublicationID: "first-work-publication", WorkID: "first-work", Title: "原参赛标题", Status: "approved", Note: "private-original-submission", AverageScore: 0, JudgeCount: 1, CreatedAt: last, UpdatedAt: last, Scores: []cms.ActivityJudgeScore{{JudgeID: "admin", JudgeName: "原评委", Score: 0, Comment: "原零分点评", CreatedAt: last, UpdatedAt: last}}}}
	if err := store.Save(context.Background(), 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	return store, connection, body
}

func TestAccountReadCurrentQuotaLifecycleAndReconciliation(t *testing.T) {
	store, connection, body := openAccountReadFixture(t)
	ctx := context.Background()
	owner := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	quota, err := store.LoadFreeQuota(ctx, owner)
	if err != nil || !quota.Member || quota.CanClaim || quota.LastGrantedAt == nil || !quota.LastGrantedAt.Equal(body["dailyGrants"].(map[string]time.Time)["owner"]) {
		t.Fatal("配额没有读取当前会员或原领取时间", quota, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE subscriptions SET status='expired' WHERE user_id='owner'`); err != nil {
		t.Fatal(err)
	}
	quota, err = store.LoadFreeQuota(ctx, owner)
	if err != nil || quota.Member || !quota.CanClaim || quota.RemainingPoints != 20 {
		t.Fatal("旧实例配额仍使用旧会员状态", quota, err)
	}
	quota, err = store.LoadFreeQuota(ctx, identity.Actor{UserID: "teacher"})
	if err != nil || quota.CanClaim || quota.GrantedToday != 20 {
		t.Fatal("今日领取状态没有保留", quota, err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM point_accounts WHERE user_id='teacher'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("配额读取创建了积分账户", count, err)
	}
	deletion, err := store.LoadDeletionRequest(ctx, owner)
	if err != nil || deletion == nil || deletion.Reason != "原注销说明" || !deletion.RequestedAt.Equal(body["deletionRequests"].(map[string]*identity.DeletionRequest)["owner"].RequestedAt) {
		t.Fatal("注销读取丢失原申请或精度", deletion, err)
	}
	if value, err := store.LoadDeletionRequest(ctx, identity.Actor{UserID: "foreign"}); err != nil || value != nil {
		t.Fatal("注销申请跨用户读取", value, err)
	}
	consent, err := store.LoadGuardianConsent(ctx, identity.Actor{UserID: "student"})
	if err != nil || consent == nil || consent.PolicyVersion != "original-policy" || !consent.VerifiedAt.Equal(body["guardianConsents"].(map[string][]*identity.GuardianConsent)["student"][0].VerifiedAt) {
		t.Fatal("监护授权没有保留原版本和时间", consent, err)
	}
	if value, err := store.LoadGuardianConsent(ctx, owner); err != nil || value != nil {
		t.Fatal("监护授权跨用户读取", value, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE guardian_consents SET status='revoked' WHERE id='read-consent'`); err != nil {
		t.Fatal(err)
	}
	if value, err := store.LoadGuardianConsent(ctx, identity.Actor{UserID: "student"}); err != nil || value != nil {
		t.Fatal("已撤销监护授权仍作为有效授权", value, err)
	}
	report, err := store.LoadPointsReconciliation(ctx, identity.Actor{AdminID: "admin", TokenID: "admin-session-access"})
	if err != nil || report.Accounts != 3 || report.Discrepancies != 1 {
		t.Fatal("对账没有查询真实账户与原追加顺序", report, err)
	}
	for _, row := range report.Items {
		if row.UserID == "owner" && (!row.BalanceMatches || !row.HeldMatches || row.EntryCount != 207 || row.Settled != 10) {
			t.Fatal("真实对账丢失 held-only 结算或完整流水", row)
		}
	}
}

func TestActivityReadPrivateParticipationAndPublicZeroScore(t *testing.T) {
	store, connection, body := openAccountReadFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	rows, err := store.LoadUserActivitySignups(ctx, actor)
	if err != nil || len(rows) != 1 || rows[0].Note != "本人报名私有说明" || !rows[0].CreatedAt.Equal(body["signups"].(map[string]*cms.ActivitySignup)["read-signup"].CreatedAt) {
		t.Fatal("本人报名范围或原时间错误", rows, err)
	}
	view, err := store.LoadCompetition(ctx, identity.Actor{}, "read-activity")
	if err != nil || view.Submission != nil || len(view.Leaderboard) != 1 || view.Leaderboard[0].AverageScore != 0 || view.Leaderboard[0].JudgeCount != 1 {
		t.Fatal("公开榜单丢失零分或包含个人投稿", view, err)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "private-original-submission") || strings.Contains(string(encoded), "原零分点评") {
		t.Fatal("匿名赛事读取泄露私有投稿或逐评委点评")
	}
	view, err = store.LoadCompetition(ctx, actor, "read-activity")
	if err != nil || view.Submission == nil || view.Submission.Note != "private-original-submission" || len(view.Submission.Scores) != 1 || view.Submission.Scores[0].Score != 0 {
		t.Fatal("本人赛事没有完整投稿与零分点评", view, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE publications SET status='unpublished' WHERE id='first-work-publication'`); err != nil {
		t.Fatal(err)
	}
	view, err = store.LoadCompetition(ctx, actor, "read-activity")
	if err != nil || view.Submission == nil || len(view.Leaderboard) != 0 {
		t.Fatal("下架作品仍在榜单，或本人无法核对已提交记录", view, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadUserActivitySignups(ctx, actor); err == nil {
		t.Fatal("退出会话仍可读取私有报名")
	}
}

func TestAccountReadRLSRoundTripAndFailureRollback(t *testing.T) {
	store, connection, body := openAccountReadFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_account_read"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("account read role cleanup failed")
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET search_path TO `+pgx.Identifier{schema}.Sanitize()+`,public; SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	limited := &StateStore{pool: pool}
	owner := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	if value, err := limited.LoadDeletionRequest(ctx, owner); err != nil || value == nil {
		t.Fatal("真实 RLS 下本人注销申请不可读", value, err)
	}
	if value, err := limited.LoadCompetition(ctx, identity.Actor{}, "read-activity"); err != nil || len(value.Leaderboard) != 1 {
		t.Fatal("真实 RLS 下公开榜单不可读", value, err)
	}
	if report, err := limited.LoadPointsReconciliation(ctx, identity.Actor{AdminID: "admin", TokenID: "admin-session-access"}); err != nil || report.Accounts != 3 {
		t.Fatal("真实 RLS 下平台对账不完整", report, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, "owner", ""); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"account_deletion_requests", "guardian_consents", "daily_point_grants"} {
		if result, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()); err != nil || result.RowsAffected() != 0 {
			t.Fatal("账户读取策略允许删除记录", table, err)
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	pool.Close()
	source, err := os.ReadFile("../../../db/migrations/000065_account_read_views.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(source), "-- +goose Down")
	if len(parts) != 2 {
		t.Fatal("账户读取迁移缺少降级段")
	}
	if _, err := connection.Exec(ctx, parts[1]); err != nil {
		t.Fatal("完整兼容状态不能安全降级", err)
	}
	up, err := ParseUp(string(source))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("账户原时间重新回填失败", err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_account_read_fixture() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated account read rollback'; END $$; CREATE TRIGGER reject_account_read_fixture BEFORE UPDATE ON account_deletion_requests FOR EACH ROW EXECUTE FUNCTION reject_account_read_fixture()`); err != nil {
		t.Fatal(err)
	}
	body["dailyGrants"].(map[string]time.Time)["owner"] = time.Now().UTC().Add(-time.Minute)
	body["deletionRequests"].(map[string]*identity.DeletionRequest)["owner"].Reason = "必须回滚的新说明"
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("注销投影失败没有回滚候选领取时间")
	}
	deletion, err := store.LoadDeletionRequest(ctx, owner)
	if err != nil || deletion.Reason != "原注销说明" {
		t.Fatal("失败的账户状态候选仍可读取", deletion, err)
	}
}
