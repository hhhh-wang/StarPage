package database

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAccountActivityFixture(t *testing.T) (*StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	store, connection, body := openDirectoryFixture(t)
	at := time.Date(2026, 2, 3, 4, 5, 6, 123456000, time.UTC)
	ledger := body["ledger"].([]*billing.LedgerEntry)
	for i := range 204 {
		ledger = append(ledger, &billing.LedgerEntry{ID: fmt.Sprintf("activity-grant-%03d", i), UserID: "owner", Type: billing.LedgerGrant, Amount: 1, BalanceAfter: int64(71 + i), HeldAfter: 20, Scene: "隔离追加顺序", CreatedAt: at.Add(time.Duration(203-i) * time.Nanosecond)})
	}
	ledger = append(ledger, &billing.LedgerEntry{ID: "activity-foreign-grant", UserID: "foreign", Type: billing.LedgerGrant, Amount: 1, BalanceAfter: 1, CreatedAt: at})
	body["ledger"] = ledger
	accounts := body["accounts"].(map[string]*billing.Account)
	accounts["owner"].Balance += 204
	accounts["owner"].LifetimeEarned += 204
	accounts["foreign"] = &billing.Account{UserID: "foreign", Balance: 1, LifetimeEarned: 1, UpdatedAt: at}
	older, newer := at.Add(100*time.Nanosecond), at.Add(900*time.Nanosecond)
	body["invites"] = map[string]*billing.Invite{"z-invite-original": {ID: "z-invite-original", Code: "IDENTITY-INVITE", InviterID: "owner", InviteeID: "student", Status: "accepted", Reward: 50, CreatedAt: older, AcceptedAt: &older, ReviewedAt: &newer, ReviewedBy: "原审核员", Risk: "low"}, "a-invite-current": {ID: "a-invite-current", Code: "IDENTITY-INVITE", InviterID: "owner", InviteeID: "foreign", Status: "blocked", Reward: 500, CreatedAt: newer, Risk: "medium"}, "foreign-invite": {ID: "foreign-invite", Code: "OTHER-INVITE", InviterID: "teacher", Status: "blocked", Reward: 50, CreatedAt: older, Risk: "low"}}
	body["pricing"] = map[string]billing.PricingRule{"text": {Capability: "text", Name: "隔离计价", Points: 20, MemberPoints: 10, Unit: "次", Version: 2, UpdatedAt: newer}}
	body["pricingVersions"] = []*billing.PricingVersion{{ID: "a-price-current", Capability: "text", Version: 2, Points: 20, MemberPoints: 10, CreatedAt: newer, CreatedBy: "原价格操作员", ModelPrices: map[string]billing.PriceVariant{"original-model": {Points: 23, MemberPoints: 11}}}, {ID: "z-price-original", Capability: "text", Version: 1, Points: 10, MemberPoints: 5, CreatedAt: older, CreatedBy: "原价格操作员"}}
	if err := store.Save(context.Background(), 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	return store, connection, body
}

func TestAccountActivityLedgerPaginationAppendOrderAndCurrentInvites(t *testing.T) {
	store, connection, body := openAccountActivityFixture(t)
	ctx := context.Background()
	admin := identity.Actor{AdminID: "admin", Role: "auditor", TokenID: "admin-session-access"}
	user := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	rows, err := store.LoadUserLedger(ctx, user, "grant")
	if err != nil || len(rows) != 100 || rows[0].ID != "activity-grant-203" || rows[99].ID != "activity-grant-104" || !rows[0].CreatedAt.Equal(body["ledger"].([]*billing.LedgerEntry)[206].CreatedAt) {
		t.Fatal("用户账本没有先按作者/类型筛选，或没有保留追加顺序及原精度", rows, err)
	}
	seen := map[string]bool{}
	for page := 1; page <= 5; page++ {
		result, err := store.LoadAdminLedger(ctx, admin, "owner", page)
		if err != nil || result.Total != 207 || result.Page != page || result.PageSize != 50 || result.Account.Balance != 274 {
			t.Fatal("平台账本分页、总数或账户不来自同次读取", result, err)
		}
		for _, row := range result.Items {
			if row.UserID != "owner" || seen[row.ID] {
				t.Fatal("账本分页混入他人或重复记录", row.ID)
			}
			seen[row.ID] = true
		}
	}
	if len(seen) != 207 {
		t.Fatal("账本完整分页遗漏了原流水", len(seen))
	}
	last, err := store.LoadAdminLedger(ctx, admin, "owner", int(^uint(0)>>1))
	if err != nil || last.Page != 5 || len(last.Items) != 7 {
		t.Fatal("超大页码没有安全限制到实际末页", last, err)
	}
	if rows, err := store.LoadUserLedger(ctx, identity.Actor{UserID: "teacher"}, "all"); err != nil || len(rows) != 0 {
		t.Fatal("没有积分账户的有效用户无法读取空账本", rows, err)
	}
	if _, err := store.LoadAdminLedger(ctx, admin, "teacher", 1); err == nil {
		t.Fatal("平台账本凭空创建了缺失账户")
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM point_accounts WHERE user_id='teacher'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("只读账本创建了积分账户", count, err)
	}
	summary, err := store.LoadInviteSummary(ctx, user)
	if err != nil || summary.Total != 2 || summary.Earned != 50 || summary.Code != "IDENTITY-INVITE" || summary.Invitees[0].ID != "a-invite-current" || !summary.Invitees[0].CreatedAt.Equal(body["invites"].(map[string]*billing.Invite)["a-invite-current"].CreatedAt) {
		t.Fatal("邀请摘要、原时间或奖励来源错误", summary, err)
	}
	prices, err := store.LoadPricingVersions(ctx, admin)
	if err != nil || len(prices) != 2 || prices[0].ID != "a-price-current" || !prices[0].CreatedAt.Equal(body["pricingVersions"].([]*billing.PricingVersion)[0].CreatedAt) || prices[0].ModelPrices["original-model"].Points != 23 {
		t.Fatal("价格历史排序、原精度或模型价格丢失", prices, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE users SET invite_code='CURRENT-INVITE' WHERE id='owner'; UPDATE invites SET status='frozen' WHERE id='a-invite-current'`); err != nil {
		t.Fatal(err)
	}
	summary, err = store.LoadInviteSummary(ctx, user)
	if err != nil || summary.Code != "CURRENT-INVITE" || summary.Invitees[0].Status != "frozen" {
		t.Fatal("邀请读取仍使用旧快照", summary, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadUserLedger(ctx, user, "all"); err == nil {
		t.Fatal("撤销会话仍可读取账本")
	}
}

func TestAccountActivityReadOnlyNonSuperuserAndMigrationRoundTrip(t *testing.T) {
	store, connection, body := openAccountActivityFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_activity"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("account activity role cleanup failed")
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
	admin := identity.Actor{AdminID: "admin", TokenID: "admin-session-access"}
	if result, err := limited.LoadAdminLedger(ctx, admin, "owner", 1); err != nil || result.Total != 207 {
		t.Fatal("真实 RLS 下管理员账本不完整", result, err)
	}
	if result, err := limited.LoadAdminInvites(ctx, admin, "all"); err != nil || len(result) != 3 {
		t.Fatal("真实 RLS 下管理员邀请不完整", result, err)
	}
	if result, err := limited.LoadPricingVersions(ctx, admin); err != nil || len(result) != 2 {
		t.Fatal("真实 RLS 下价格历史不完整", result, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','billing',true)`); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"point_accounts", "point_ledger", "invites", "pricing_versions"} {
		if result, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()); err != nil || result.RowsAffected() != 0 {
			t.Fatal("平台只读账务策略允许删除记录", table, err)
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	pool.Close()
	source, err := os.ReadFile("../../../db/migrations/000062_account_activity_read.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(source), "-- +goose Down")
	if len(parts) != 2 {
		t.Fatal("账务迁移缺少降级段")
	}
	if _, err := connection.Exec(ctx, parts[1]); err != nil {
		t.Fatal("有完整兼容快照的账务时间不能安全降级", err)
	}
	up, err := ParseUp(string(source))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("账务原时间重新回填失败", err)
	}
	prices, err := store.LoadPricingVersions(ctx, admin)
	if err != nil || !prices[0].CreatedAt.Equal(body["pricingVersions"].([]*billing.PricingVersion)[0].CreatedAt) {
		t.Fatal("价格历史迁移往返丢失原时间", prices, err)
	}
	if _, err := connection.Exec(ctx, `SELECT set_config('app.repository_projection','1',false); UPDATE pricing_versions SET points=points+1 WHERE id='a-price-current'`); err == nil {
		t.Fatal("内部元数据回填通道可以改写原价格历史")
	}
}
