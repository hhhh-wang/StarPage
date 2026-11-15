package database

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openDirectoryFixture(t *testing.T) (*StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body := statisticsFixtureBody(t)
	works := body["works"].(map[string]*content.Work)
	books := map[string]*content.Book{}
	for id, work := range works {
		books[id] = &content.Book{WorkID: id, Step: 2, Theme: "目录原主题", Story: "private-directory-story", Synopsis: "private-directory-synopsis", UpdatedAt: work.UpdatedAt, WordTarget: 500}
	}
	body["books"] = books
	creative := creativeFixtureBody(t)
	for _, key := range []string{"videos", "cardThemes", "cardThemeVersions", "cardSets", "cardsById"} {
		body[key] = creative[key]
	}
	for id, work := range creative["works"].(map[string]*content.Work) {
		works[id] = work
	}
	at := body["users"].(map[string]*identity.User)["owner"].CreatedAt
	expires := time.Now().UTC().Add(24 * time.Hour)
	account := body["accounts"].(map[string]*billing.Account)["owner"]
	account.Lots = []billing.PointLot{{ID: "exhausted-directory-lot"}, {ID: "directory-lot", Amount: 100, Remaining: 100, ExpiresAt: &expires, CreatedAt: at}}
	body["plans"] = map[string]*billing.Plan{billing.PlanFree: {ID: billing.PlanFree, Name: "基础免费套餐", Enabled: true, Benefits: []string{"原免费权益"}}, "directory-paid-plan": {ID: "directory-paid-plan", Name: "原购买套餐", Enabled: true, Level: 1, Period: "month", Benefits: []string{"原付费权益"}}}
	body["subscriptions"] = map[string]*billing.Subscription{"owner": {ID: "directory-subscription", UserID: "owner", PlanID: "directory-paid-plan", PlanName: "原购买套餐", Status: "active", StartsAt: at, ExpiresAt: expires}}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	return store, connection, body
}

func TestDirectoryUserRowsUseActualPublicationsAndHaveNoReadSideEffects(t *testing.T) {
	store, connection, body := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "operator", TokenID: "admin-session-access"}
	rows, err := store.LoadAdminUsers(ctx, actor, "OWNER", "active")
	if err != nil || len(rows) != 1 || rows[0].WorkCount != 4 || rows[0].Published != 1 || rows[0].Plan.Name != "原购买套餐" || rows[0].Account.ExpiringSoon != 70 || len(rows[0].Account.Lots) != 1 {
		t.Fatal("用户目录归属、实际发布、会员或积分摘要错误", rows, err)
	}
	var storedLots int
	var storedSoon int64
	if err := connection.QueryRow(ctx, `SELECT jsonb_array_length(lots),expiring_soon FROM point_accounts WHERE user_id='owner'`).Scan(&storedLots, &storedSoon); err != nil || storedLots != 2 || storedSoon != 0 {
		t.Fatal("目录读取修改了已提交积分批次", err)
	}
	missingAccount, err := store.LoadAdminUser(ctx, actor, "teacher")
	if err != nil || missingAccount.Account.UserID != "teacher" || missingAccount.Account.Balance != 0 || missingAccount.Plan.ID != billing.PlanFree {
		t.Fatal("无积分账户的身份无法读取原基础套餐", missingAccount, err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM point_accounts WHERE user_id='teacher'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("只读目录创建了积分账户", err)
	}
	encoded, _ := json.Marshal(rows)
	for _, hidden := range []string{"password_hash", "auth_version", "source_timestamps", "private-directory-story", "access_jti", "refresh_jti"} {
		if strings.Contains(string(encoded), hidden) {
			t.Fatal("用户目录返回了非公开存储字段", hidden)
		}
	}
	if _, err := connection.Exec(ctx, `UPDATE users SET nickname='关系表当前用户' WHERE id='owner'`); err != nil {
		t.Fatal(err)
	}
	latest, err := store.LoadAdminUsers(ctx, actor, "关系表当前", "all")
	if err != nil || len(latest) != 1 || latest[0].User.Nickname == body["users"].(map[string]*identity.User)["owner"].Nickname {
		t.Fatal("目录搜索没有读取当前身份表", latest, err)
	}
	sessions, err := store.LoadAdminUserSessions(ctx, actor, "owner")
	if err != nil || len(sessions) != 1 || sessions[0].ID != "user-session" {
		t.Fatal("管理员不能读取真实有效的用户会话", sessions, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE users SET status='disabled' WHERE id='owner'`); err != nil {
		t.Fatal(err)
	}
	sessions, err = store.LoadAdminUserSessions(ctx, actor, "owner")
	if err != nil || len(sessions) != 0 {
		t.Fatal("授权版本失效的用户会话仍计为有效", sessions, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='admin-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadAdminUsers(ctx, actor, "", ""); err == nil {
		t.Fatal("退出管理员仍读取身份目录")
	}
}

func TestDirectoryWorkPreviewUsesCurrentRoleAndExactOriginalState(t *testing.T) {
	store, connection, body := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "auditor"}
	state, err := store.LoadAdminWorkState(ctx, actor, "first-work")
	if err != nil || state.Book.Story != "private-directory-story" || state.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || state.PublicPublicationID != "first-work-publication" || state.Publication.ID != "first-work-publication" {
		t.Fatal("具有当前预览权限的管理员未读取原文档与快照", state, err)
	}
	project, err := store.LoadAdminWorkState(ctx, actor, "video-work")
	if err != nil || !reflect.DeepEqual(project.Video, body["videos"].(map[string]*video.Project)["video-work"]) {
		t.Fatal("平台视频预览丢失原顺序、时长或纳秒", err)
	}
	series, err := store.LoadAdminSeries(ctx, actor)
	if err != nil || len(series) != 1 || series[0].Series.WorkCount != 2 || series[0].Published != 1 || series[0].Drafts != 1 {
		t.Fatal("平台系列未按实际同作者公开作品计数", series, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='auditor' WHERE id='admin'; ALTER TABLE editor_documents RENAME TO directory_documents_unavailable`); err != nil {
		t.Fatal(err)
	}
	actor.Role = "super_admin"
	state, err = store.LoadAdminWorkState(ctx, actor, "first-work")
	if err != nil || state.Book != nil || state.Document != nil || state.Video != nil || state.CardSet != nil || state.Publication == nil || len(state.Publication.Pages) != 0 || state.Publication.Summary != "" || state.PublicPublicationID == "" {
		t.Fatal("无预览角色读取了正文或失去兼容发布元信息", state, err)
	}
	if _, err := store.LoadAdminAccounts(ctx, actor); err == nil {
		t.Fatal("只读审计员读取管理员账号目录")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE directory_documents_unavailable RENAME TO editor_documents; UPDATE admin_users SET role='super_admin' WHERE id='admin'; UPDATE works SET deleted_at=clock_timestamp() WHERE id='video-work'`); err != nil {
		t.Fatal(err)
	}
	project, err = store.LoadAdminWorkState(ctx, actor, "video-work")
	if err != nil || project.Work.DeletedAt == nil || project.Video == nil || project.Video.Shots[0].ID != "shot-b" {
		t.Fatal("授权回收站预览丢失原视频", project, err)
	}
	deleted, err := store.LoadAdminWorks(ctx, actor, "原视频", "", "", true)
	if err != nil || len(deleted) != 1 || deleted[0].ID != "video-work" {
		t.Fatal("回收站筛选未读取当前 SQL 状态", deleted, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE publications SET status='unpublished' WHERE id='first-work-publication'`); err != nil {
		t.Fatal(err)
	}
	state, err = store.LoadAdminWorkState(ctx, actor, "first-work")
	if err != nil || state.PublicPublicationID != "" || state.RestorablePublicationID != "first-work-publication" {
		t.Fatal("目录继续返回下架的公开入口或丢失可恢复版本", state, err)
	}
}

func TestDirectoryRepositoriesReadOnlyNonSuperuserAndMigrationRoundTrip(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_directory"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("directory role cleanup failed")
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
	actor := identity.Actor{AdminID: "admin", TokenID: "admin-session-access"}
	if rows, err := limited.LoadAdminUsers(ctx, actor, "", ""); err != nil || len(rows) != 4 {
		t.Fatal("真实 RLS 下身份目录不完整", rows, err)
	}
	if rows, err := limited.LoadAdminAccounts(ctx, actor); err != nil || len(rows) != 1 {
		t.Fatal("真实 RLS 下管理员目录不完整", rows, err)
	}
	if rows, err := limited.LoadAdminOrganizations(ctx, actor, "courses.read"); err != nil || len(rows) != 2 {
		t.Fatal("真实 RLS 下机构目录不完整", rows, err)
	}
	for _, id := range []string{"first-work", "video-work", "card-work"} {
		if state, err := limited.LoadAdminWorkState(ctx, actor, id); err != nil || state.Work.ID != id {
			t.Fatal("真实 RLS 下作品预览或主题读取失败", id, err)
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','identity',true)`); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "point_accounts", "subscriptions", "admin_users", "sessions", "organizations", "works"} {
		if result, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()); err != nil || result.RowsAffected() != 0 {
			t.Fatal("平台目录只读策略可删除业务记录", table, err)
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','content',true)`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM editor_documents`).Scan(&count); err != nil || count != 0 {
		t.Fatal("没有预览上下文即可读取全部草稿", count, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000059_platform_directory.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	tx, err = connection.Begin(ctx)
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
}
