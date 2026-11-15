package database

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSchoolLibraryAndAdminJobsUseNonSuperuserReadOnlyTransactions(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_school_jobs"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("school jobs role cleanup failed")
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
	owner := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	if state, err := limited.LoadOrgWorkState(ctx, owner, "student-work"); err != nil || state.Document == nil || state.Book == nil {
		t.Fatal("真实机构 RLS 无法读取当前原稿", err)
	}
	if _, err := limited.LoadOrgWorkState(ctx, owner, "second-work"); err == nil {
		t.Fatal("机构 RLS 返回其他租户原稿")
	}
	if quota, err := limited.LoadOrgQuota(ctx, owner); err != nil || len(quota.Allocations) != 2 || quota.Allocations[0].UserID != "student" {
		t.Fatal("机构 RLS 配额没有限制到实际成员", quota, err)
	}
	if page, err := limited.LoadAdminJobPage(ctx, identity.Actor{AdminID: "admin", TokenID: "admin-session-access"}, ai.AdministrationJobQuery{Page: 1}); err != nil || page.Total != 2 {
		t.Fatal("平台任务 RLS 遗漏授权任务", page, err)
	}
	if err := limited.readSchool(ctx, owner, "quota.read", func(tx pgx.Tx, _ identity.Organization, _ identity.OrgAdmin, _ *identity.OrgMember) error {
		_, err := tx.Exec(ctx, `DELETE FROM org_featured_works`)
		return err
	}); err == nil {
		t.Fatal("机构只读仓储事务允许业务删除")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','jobs',true)`); err != nil {
		t.Fatal(err)
	}
	if result, err := tx.Exec(ctx, `DELETE FROM generation_jobs`); err != nil || result.RowsAffected() != 0 {
		t.Fatal("平台任务读取策略允许删除历史", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("../../../db/migrations/000060_school_library_jobs.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(body), "-- +goose Down")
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
