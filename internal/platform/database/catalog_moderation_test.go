package database

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openCatalogModerationFixture(t *testing.T) (*StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	store, connection, body := openDirectoryFixture(t)
	at := time.Date(2026, 3, 4, 5, 6, 7, 123456789, time.UTC)
	body["tags"] = map[string]*admin.TagDefinition{"catalog-nature": {ID: "catalog-nature", Name: "自然", Category: "科学与自然", Color: "#2D6A4F", Enabled: true, Sort: 3, CreatedAt: at, UpdatedAt: at}}
	asset := media.Asset{ID: "catalog-moderation-asset", OwnerID: "owner", Name: "原审核图片", Kind: "image", MimeType: "image/png", Size: 4, URL: "/api/v1/assets/catalog-moderation-asset/content", Status: "pending", CreatedAt: at}
	body["assets"] = map[string]storedMediaAsset{asset.ID: {Asset: asset, StorageKey: "catalog-moderation.png"}}
	body["moderation"] = map[string]*admin.ModerationItem{"catalog-moderation": {ID: "catalog-moderation", AssetID: asset.ID, OwnerID: asset.OwnerID, OwnerName: "原提交者", Name: asset.Name, URL: asset.URL, Kind: asset.Kind, MimeType: asset.MimeType, Size: asset.Size, Risk: "medium", Status: "pending", Reason: "原审核原因", CreatedAt: at}}
	if err := store.Save(context.Background(), 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	return store, connection, body
}

func TestCatalogModerationCurrentReferencesReadableSuggestionsAndDeletedAssets(t *testing.T) {
	store, connection, body := openCatalogModerationFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "finance", TokenID: "admin-session-access"}
	tags, err := store.LoadTags(ctx, actor)
	if err != nil || len(tags) != 1 || tags[0].UsageCount != 3 || !tags[0].UpdatedAt.Equal(body["tags"].(map[string]*admin.TagDefinition)["catalog-nature"].UpdatedAt) {
		t.Fatal("标签目录引用数、原时间或当前数据错误", tags, err)
	}
	works, err := store.LoadTagSuggestedWorks(ctx, actor, "catalog-nature", 8)
	if err != nil || len(works) != 2 {
		t.Fatal("推荐没有依据实际可读发布快照，或把待审草稿作为公开作品", works, err)
	}
	for _, work := range works {
		if work.ID == "private-work" || work.Status != "published" {
			t.Fatal("标签推荐包含不可读作品", work.ID)
		}
	}
	items, err := store.LoadModerationItems(ctx, actor, "pending")
	if err != nil || len(items) != 1 || items[0].Size != 4 || items[0].Reason != "原审核原因" || !items[0].CreatedAt.Equal(body["moderation"].(map[string]*admin.ModerationItem)["catalog-moderation"].CreatedAt) {
		t.Fatal("素材审核目录丢失原字段或时间", items, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE publications SET status='unpublished' WHERE work_id='first-work'; UPDATE works SET deleted_at=clock_timestamp() WHERE id='second-work'; UPDATE assets SET status='deleted',deleted_at=clock_timestamp() WHERE id='catalog-moderation-asset'`); err != nil {
		t.Fatal(err)
	}
	works, err = store.LoadTagSuggestedWorks(ctx, actor, "catalog-nature", 8)
	if err != nil || len(works) != 0 {
		t.Fatal("撤回或删除作品仍在当前标签推荐中", works, err)
	}
	tags, err = store.LoadTags(ctx, actor)
	if err != nil || tags[0].UsageCount != 2 {
		t.Fatal("标签引用数量没有排除当前删除作品", tags, err)
	}
	if items, err := store.LoadModerationItems(ctx, actor, "pending"); err != nil || len(items) != 0 {
		t.Fatal("删除素材仍保留在待审批队列", items, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE asset_moderation_items SET status='approved',reason='原审核记录' WHERE id='catalog-moderation'`); err != nil {
		t.Fatal(err)
	}
	if items, err := store.LoadModerationItems(ctx, actor, "approved"); err != nil || len(items) != 1 || items[0].Reason != "原审核记录" {
		t.Fatal("删除素材丢失已确认审核历史", items, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE assets SET owner_id='foreign' WHERE id='catalog-moderation-asset'`); err != nil {
		t.Fatal(err)
	}
	if items, err := store.LoadModerationItems(ctx, actor, "all"); err != nil || len(items) != 0 {
		t.Fatal("审核目录没有核对当前素材归属", items, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='admin-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadTags(ctx, actor); err == nil {
		t.Fatal("撤销管理员仍可读取标签目录")
	}
}

func TestCatalogModerationRollbackInitialConflictAndMigrationRoundTrip(t *testing.T) {
	store, connection, body := openCatalogModerationFixture(t)
	ctx := context.Background()
	source, err := os.ReadFile("../../../db/migrations/000063_catalog_moderation_read.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(source), "-- +goose Down")
	if len(parts) != 2 {
		t.Fatal("目录迁移缺少降级段")
	}
	if _, err := connection.Exec(ctx, parts[1]); err != nil {
		t.Fatal("目录原时间不能安全降级", err)
	}
	up, err := ParseUp(string(source))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("目录往返后原数据回填失败", err)
	}
	tag := body["tags"].(map[string]*admin.TagDefinition)["catalog-nature"]
	tag.Name = "待提交自然标签"
	item := body["moderation"].(map[string]*admin.ModerationItem)["catalog-moderation"]
	item.Status = "approved"
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_catalog_moderation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated catalog rollback'; END $$; CREATE TRIGGER reject_catalog_moderation BEFORE UPDATE ON asset_moderation_items FOR EACH ROW EXECUTE FUNCTION reject_catalog_moderation()`); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Revision()
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("审核失败没有拒绝目录候选提交")
	}
	var name, status string
	var revision int64
	if err := connection.QueryRow(ctx, `SELECT t.name,m.status,s.state_revision FROM admin_tags t,asset_moderation_items m,application_state s WHERE t.id='catalog-nature' AND m.id='catalog-moderation' AND s.id='default'`).Scan(&name, &status, &revision); err != nil || name != "自然" || status != "pending" || revision != before {
		t.Fatal("审核失败保留了部分标签/审核/快照修改", name, status, revision, err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_catalog_moderation ON asset_moderation_items; UPDATE application_state SET catalog_projection_version=0 WHERE id='default'`); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("目录首次回填覆盖已有 SQL 差异")
	}
}

func TestCatalogModerationReadOnlyNonSuperuserPermissionPartition(t *testing.T) {
	store, connection, _ := openCatalogModerationFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_catalog"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("catalog role cleanup failed")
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
	if tags, err := limited.LoadTags(ctx, actor); err != nil || len(tags) != 1 || tags[0].UsageCount != 3 {
		t.Fatal("真实 RLS 下标签引用数错误", tags, err)
	}
	if works, err := limited.LoadTagSuggestedWorks(ctx, actor, "catalog-nature", 8); err != nil || len(works) != 2 {
		t.Fatal("真实 RLS 下标签推荐不完整", works, err)
	}
	if items, err := limited.LoadModerationItems(ctx, actor, "pending"); err != nil || len(items) != 1 {
		t.Fatal("真实 RLS 下审核目录不完整", items, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','catalog',true),set_config('app.catalog_permission','cms.read',true)`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM asset_moderation_items`).Scan(&count); err != nil || count != 0 {
		t.Fatal("CMS 目录范围绕过审核读取分区", count, err)
	}
	for _, table := range []string{"admin_tags", "asset_moderation_items", "works", "assets", "publications"} {
		if result, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()); err != nil || result.RowsAffected() != 0 {
			t.Fatal("目录只读策略可以删除业务记录", table, err)
		}
	}
}
