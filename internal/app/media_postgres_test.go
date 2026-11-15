package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/hhhh-wang/starpage/internal/media"
)

func TestPostgresMediaDeleteRollsBackWithoutDeletingFileThenCleansCommittedRecord(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	var owner string
	for _, user := range service.users {
		if user.Role == "user" && user.OrganizationID == "" && !user.Minor {
			owner = user.ID
			break
		}
	}
	if owner == "" {
		t.Fatal("media upload owner fixture missing")
	}
	var imageBody bytes.Buffer
	if err := png.Encode(&imageBody, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	var asset *media.Asset
	if err := service.runStateStep(ctx, func() error {
		var err error
		asset, err = service.UploadAsset(owner, "isolated-test.png", "image/png", imageBody.Bytes())
		service.MarkDirty()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	file := service.assets[asset.ID].StorageKey
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if assets, err := replica.Assets(owner); err != nil || len(assets) == 0 || assets[0].StorageKey != "" {
		t.Fatal("素材仓储读取失败或泄露了存储位置", err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_media_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test media delete rollback'; END $$;
	CREATE TRIGGER reject_media_cleanup BEFORE INSERT ON asset_cleanup_jobs FOR EACH ROW EXECUTE FUNCTION reject_media_cleanup()`); err != nil {
		t.Fatal(err)
	}
	if err := service.runStateStep(ctx, func() error { return service.DeleteAsset(owner, asset.ID) }); err == nil {
		t.Fatal("注入清理入队失败没有阻止成功")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("数据库删除回滚但文件已经删除")
	}
	if err := service.RefreshCommittedState(ctx); err != nil || service.assets[asset.ID] == nil {
		t.Fatal("回滚后不能恢复真实素材元信息", err)
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_media_cleanup ON asset_cleanup_jobs"); err != nil {
		t.Fatal(err)
	}
	if err := service.runStateStep(ctx, func() error { return service.DeleteAsset(owner, asset.ID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("成功提交前后没有给清理任务保留文件", err)
	}
	if processed, err := service.processAssetCleanup(ctx); err != nil || !processed {
		t.Fatal("已提交的清理任务不能执行", err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("清理任务完成但文件仍存在", err)
	}
	if assets, err := replica.Assets(owner); err != nil || len(assets) != 0 {
		t.Fatal("另一个实例继续显示已删除素材", err)
	}
}
