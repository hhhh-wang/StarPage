package database

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
)

func mediaProjectionBody(t *testing.T, base contentProjection, assets map[string]storedMediaAsset, favorites map[string]map[string]time.Time, extras map[string]any) []byte {
	t.Helper()
	var state map[string]any
	if err := json.Unmarshal(encodeContent(t, base), &state); err != nil {
		t.Fatal(err)
	}
	state["assets"], state["assetFavorites"] = assets, favorites
	for name, value := range extras {
		state[name] = value
	}
	body, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func storedMediaFixture(t *testing.T) (contentProjection, storedMediaAsset, map[string]storedMediaAsset, map[string]map[string]time.Time) {
	t.Helper()
	base := contentProjectionFixture()
	asset := storedMediaAsset{Asset: media.Asset{ID: "asset-test", OwnerID: "owner", OwnerName: "测试作者", Name: "教学素材.png", URL: "https://assets.example.invalid/api/public/v1/assets/asset-test/content", ThumbURL: "https://assets.example.invalid/api/public/v1/assets/asset-test/thumb", MimeType: "image/png", Size: 1024, Kind: "image", Width: 100, Height: 80, Hash: strings.Repeat("a", 64), Status: "ready", CreatedAt: base.Works["work"].CreatedAt}, StorageKey: "isolated-upload/asset-test.png"}
	assets := map[string]storedMediaAsset{asset.ID: asset}
	favorites := map[string]map[string]time.Time{asset.ID: {"owner": asset.CreatedAt}}
	return base, asset, assets, favorites
}

func TestMediaRepositoryReferencesFavoritesAndDeferredCleanup(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base, asset, assets, favorites := storedMediaFixture(t)
	extra := map[string]any{"articles": map[string]any{"article-test": map[string]any{"content": `<p>教学图片</p><img src="` + asset.URL + `?width=720">`}}}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, assets, favorites, extra)); err != nil {
		t.Fatal(err)
	}
	list, err := store.LoadOwnedAssets(ctx, "owner", false)
	if err != nil || len(list) != 1 || !list[0].Favorited || list[0].StorageKey != "" || list[0].URL != asset.URL || list[0].Hash != asset.Hash {
		t.Fatal("SQL 素材列表未保留完整元数据，或泄露了私有文件位置", list, err)
	}
	references, err := store.LoadAssetReferences(ctx, "owner", asset.ID)
	if err != nil || len(references) != 1 || references[0].ResourceType != "articles" {
		t.Fatal("CMS 富文本未进入素材引用索引", references, err)
	}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, map[string]storedMediaAsset{}, nil, extra)); err == nil {
		t.Fatal("删除仍被 CMS 引用的素材成功")
	}
	extra["articles"] = map[string]any{}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, assets, favorites, extra)); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Revision()
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_cleanup_job() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test cleanup enqueue rollback'; END $$;
	CREATE TRIGGER reject_cleanup_job BEFORE INSERT ON asset_cleanup_jobs FOR EACH ROW EXECUTE FUNCTION reject_cleanup_job()`); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, map[string]storedMediaAsset{}, nil, extra)); err == nil {
		t.Fatal("清理任务入队失败没有回滚素材删除")
	}
	after, _ := store.Revision()
	list, err = store.LoadOwnedAssets(ctx, "owner", false)
	if err != nil || len(list) != 1 || after != before {
		t.Fatal("入队失败后素材、收藏或应用版本仍推进", err)
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_cleanup_job ON asset_cleanup_jobs"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, map[string]storedMediaAsset{}, nil, extra)); err != nil {
		t.Fatal(err)
	}
	list, err = store.LoadOwnedAssets(ctx, "owner", false)
	if err != nil || len(list) != 0 {
		t.Fatal("已提交删除的素材仍显示在列表", err)
	}
	job, err := store.ClaimAssetCleanup(ctx, time.Minute)
	if err != nil || job == nil || job.StorageKey != asset.StorageKey {
		t.Fatal("删除提交没有生成可恢复的文件清理任务", job, err)
	}
	if err := store.FinishAssetCleanup(ctx, *job, "isolated cleanup failure"); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := connection.QueryRow(ctx, "SELECT status FROM asset_cleanup_jobs WHERE id=$1", job.ID).Scan(&status); err != nil || status != "queued" {
		t.Fatal("文件清理失败丢弃了重试记录", err)
	}
	if _, err := connection.Exec(ctx, "UPDATE asset_cleanup_jobs SET available_at=now() WHERE id=$1", job.ID); err != nil {
		t.Fatal(err)
	}
	job, err = store.ClaimAssetCleanup(ctx, time.Minute)
	if err != nil || job.Attempts != 2 {
		t.Fatal("重试没有保留原任务和尝试次数", err)
	}
	if err := store.FinishAssetCleanup(ctx, *job, ""); err != nil {
		t.Fatal(err)
	}
	base.Documents["work"].Revision++
	base.Documents["work"].Pages[0].Objects[0].Props["src"] = asset.URL
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, map[string]storedMediaAsset{}, nil, extra)); err == nil {
		t.Fatal("已经物理清理的素材仍能进入新文档")
	}
}

func TestMediaHistoricalSQLReferenceProtectsAssetAfterCacheHistoryTruncation(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base, asset, assets, _ := storedMediaFixture(t)
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, assets, nil, nil)); err != nil {
		t.Fatal(err)
	}
	snapshot := *base.Characters["library-character"]
	snapshot.ImageURL = asset.URL
	body, _ := json.Marshal(snapshot)
	if _, err := connection.Exec(ctx, "INSERT INTO library_character_versions(id,character_id,version,label,snapshot) VALUES('older-sql-history','library-character',1,'较早版本',$1::jsonb)", string(body)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, assets, nil, nil)); err != nil {
		t.Fatal(err)
	}
	references, err := store.LoadAssetReferences(ctx, "owner", asset.ID)
	if err != nil || len(references) != 1 || references[0].ResourceID != "older-sql-history" {
		t.Fatal("仅在 SQL 中保留的历史版本未进入引用索引", references, err)
	}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, map[string]storedMediaAsset{}, nil, nil)); err == nil {
		t.Fatal("缓存已截断历史就绕过了真实历史引用")
	}
}

func TestMediaCleanupClaimAndLeaseCannotBeOverwrittenByOldWorker(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	first, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(first.Close)
	if _, _, err := first.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base, _, assets, _ := storedMediaFixture(t)
	if err := first.Save(ctx, 1, mediaProjectionBody(t, base, assets, nil, nil)); err != nil {
		t.Fatal(err)
	}
	if err := first.Save(ctx, 1, mediaProjectionBody(t, base, map[string]storedMediaAsset{}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	second, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)
	jobs := make(chan *media.CleanupJob, 2)
	errors := make(chan error, 2)
	var wait sync.WaitGroup
	for _, store := range []*StateStore{first, second} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			job, err := store.ClaimAssetCleanup(ctx, time.Minute)
			jobs <- job
			errors <- err
		}()
	}
	wait.Wait()
	close(jobs)
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	var claimed *media.CleanupJob
	count := 0
	for job := range jobs {
		if job != nil {
			claimed, count = job, count+1
		}
	}
	if count != 1 {
		t.Fatal("两个连接重复认领同一文件清理任务")
	}
	if _, err := connection.Exec(ctx, "UPDATE asset_cleanup_jobs SET lease_until=now()-interval '1 second' WHERE id=$1", claimed.ID); err != nil {
		t.Fatal(err)
	}
	replacement, err := second.ClaimAssetCleanup(ctx, time.Minute)
	if err != nil || replacement == nil || replacement.LeaseToken == claimed.LeaseToken {
		t.Fatal("过期清理任务未重新认领", err)
	}
	if err := first.FinishAssetCleanup(ctx, *claimed, ""); err == nil {
		t.Fatal("旧 Worker 改写了新租约")
	}
	if err := second.FinishAssetCleanup(ctx, *replacement, ""); err != nil {
		t.Fatal(err)
	}
}

func TestMediaOwnerRLS(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base, _, assets, favorites := storedMediaFixture(t)
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, assets, favorites, nil)); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_media"}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+role+"; GRANT SELECT ON ALL TABLES IN SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), "DROP OWNED BY "+role+"; DROP ROLE "+role); err != nil {
			t.Error("media reader role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"", "foreign-owner", "owner"} {
		if err := setOwnerContext(ctx, tx, owner, ""); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM assets").Scan(&count); err != nil || owner == "owner" && count != 1 || owner != "owner" && count != 0 {
			t.Fatal("素材表作者 RLS 失效", owner, count, err)
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestMediaMigrationDownPreservesPendingCleanup(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base, _, assets, _ := storedMediaFixture(t)
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, assets, nil, nil)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, mediaProjectionBody(t, base, map[string]storedMediaAsset{}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("../../../db/migrations/000044_media_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, strings.Split(string(body), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级丢弃了尚未完成的文件清理任务")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, "UPDATE asset_cleanup_jobs SET status='succeeded'"); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, strings.Split(string(body), "-- +goose Down")[1]); err != nil {
		t.Fatal("清理完成后迁移仍不能安全降级", err)
	}
}
