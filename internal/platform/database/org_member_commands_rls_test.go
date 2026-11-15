package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func orgMemberNonSuperuserStore(t *testing.T, store *StateStore, connection *pgx.Conn) *StateStore {
	t.Helper()
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_") {
		t.Fatal("非超级用户测试必须使用隔离schema")
	}
	quoted := pgx.Identifier{schema}.Sanitize()
	role := pgx.Identifier{schema + "_member_rls"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+quoted+` TO `+role+`; GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+quoted+` TO `+role); err != nil {
		t.Fatal("无法准备隔离非超级用户角色")
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("隔离非超级用户角色清理失败")
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, connection *pgx.Conn) error {
		_, err := connection.Exec(ctx, `SET search_path TO `+quoted+`,public; SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("非超级用户成员连接失败")
	}
	t.Cleanup(pool.Close)
	return &StateStore{pool: pool}
}

func TestOrgMemberSQLNonSuperuserRLSProtectsCurrentTenantAndReceipts(t *testing.T) {
	store, _, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	limited := orgMemberNonSuperuserStore(t, store, connection)
	input := orgMemberCommandInput(t, 500)
	created, err := limited.CreateOrgMemberCommand(ctx, orgMemberCommandActor(), input)
	if err != nil || created == nil {
		t.Fatal("真实RLS拒绝合法本机构成员创建")
	}
	read, err := limited.LoadOrgMemberCommandResult(ctx, orgMemberCommandActor(), input.RequestKey)
	if err != nil || read.Member.ID != created.Member.ID {
		t.Fatal("真实RLS拒绝当前主体原成员结果")
	}
	var count int
	if err := limited.pool.QueryRow(ctx, `SELECT count(*) FROM org_operation_requests`).Scan(&count); err != nil || count != 0 {
		t.Fatal("没有机构上下文仍可读私有原回执")
	}
	_, err = limited.LoadOrgMemberCommandResult(ctx, identity.Actor{AdminID: "foreign-admin", OrganizationID: "org-b", Role: "owner", TokenID: "foreign-admin-access"}, input.RequestKey)
	orgMemberSQLStatus(t, err, 404)
	_, err = limited.SetOrgMemberStatusCommand(ctx, identity.Actor{AdminID: "foreign-admin", OrganizationID: "org-b", Role: "owner", TokenID: "foreign-admin-access"}, created.Member.ID, identity.OrgMemberStatusInput{Status: "disabled"})
	orgMemberSQLStatus(t, err, 404)
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='org-session'`); err != nil {
		t.Fatal("无法准备当前机构会话撤销")
	}
	if _, err := limited.CreateOrgMemberCommand(ctx, orgMemberCommandActor(), input); err == nil {
		t.Fatal("真实RLS命令接受已撤销的操作者会话")
	}
}

func TestOrgMemberSQLNonSuperuserRLSForeignPhoneConflictIsSafeRowFeedback(t *testing.T) {
	store, _, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	limited := orgMemberNonSuperuserStore(t, store, connection)
	actor := orgMemberCommandActor()
	var phone string
	if err := connection.QueryRow(ctx, `SELECT phone FROM users WHERE id='foreign' AND organization_id='org-b'`).Scan(&phone); err != nil {
		t.Fatal("无法准备隔离机构手机号唯一冲突")
	}
	input := orgMemberCommandInput(t, 7100)
	input.Phone, input.RequestKey = phone, identityFixturePassword(t)
	before := orgMemberCommandRowCounts(t, connection)
	result, err := limited.CreateOrgMemberCommand(ctx, actor, input)
	orgMemberSQLStatus(t, err, 409)
	var business *apperr.Error
	if !errors.As(err, &business) || result != nil {
		t.Fatal("另机构手机号冲突没有返回完整业务拒绝")
	}
	body, encodeErr := json.Marshal(business)
	if encodeErr != nil || strings.Contains(string(body), phone) || strings.Contains(string(body), "org-b") || strings.Contains(string(body), "foreign") || strings.Contains(string(body), "constraint") {
		t.Fatal("手机号唯一冲突暴露其他机构主体或存储细节")
	}
	if actual := orgMemberCommandRowCounts(t, connection); actual[0] != before[0] || actual[1] != before[1] || actual[2] != before[2] || actual[6] != before[6] || actual[7] != before[7] {
		t.Fatal("另机构手机号冲突留下部分账号、账户或回执")
	}
	batch := []identity.OrgMemberInput{orgMemberCommandInput(t, 7101), input, orgMemberCommandInput(t, 7102)}
	for i := range batch {
		batch[i].RequestKey = identityFixturePassword(t)
	}
	imported, err := limited.ImportOrgMembersCommand(ctx, actor, batch)
	if err != nil || imported == nil || len(imported.Created) != 2 || len(imported.Failed) != 1 || !strings.HasPrefix(imported.Failed[0], "第 2 行：") || !strings.Contains(imported.Failed[0], "手机号已存在") || strings.Contains(imported.Failed[0], phone) {
		t.Fatal("另机构手机号冲突使合法导入行回滚或失去安全行反馈")
	}
	var students int
	if err := connection.QueryRow(ctx, `SELECT student_count FROM classes WHERE id='class-a'`).Scan(&students); err != nil || students != 3 {
		t.Fatal("手机号冲突行影响了两行合法成员的真实人数")
	}
	err = limited.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if _, err := authorizeOrgCommand(ctx, tx, actor, "members.write", true); err != nil {
			return nil, err
		}
		profile, err := identity.PrepareOrgMemberCreation(actor.OrganizationID, "student", "not-created-member", orgMemberCommandInput(t, 7103), imported.Created[0].User.CreatedAt)
		if err != nil {
			return nil, err
		}
		hash, err := identity.HashPassword(identityFixturePassword(t))
		if err != nil {
			return nil, err
		}
		return nil, insertOrgMemberCommandUser(ctx, tx, profile.User, hash)
	})
	var storageFailure *pgconn.PgError
	if !errors.As(err, &storageFailure) || storageFailure.Code != "23505" || storageFailure.ConstraintName != "users_pkey" || errors.As(err, &business) {
		t.Fatal("其他用户唯一约束故障被掩盖成手机号业务冲突")
	}
}
