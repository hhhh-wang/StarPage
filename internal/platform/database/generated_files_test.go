package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
)

func fixtureGeneratedFile(id string) media.GeneratedFile {
	body := []byte("isolated generated file body")
	digest := sha256.Sum256(body)
	return media.GeneratedFile{StorageKey: "state/artifacts/" + id + ".bin", Kind: "artifact", ResourceID: id, OwnerID: "owner", URL: "https://file.invalid/api/v1/artifacts/" + id + "/download", Hash: hex.EncodeToString(digest[:]), Size: int64(len(body))}
}

func TestGeneratedFileOrphanLeaseReplacementFailureAndImmutableIdentity(t *testing.T) {
	first, second, connection, _, _ := openOperationsFixture(t)
	ctx := context.Background()
	file := fixtureGeneratedFile("orphan")
	if _, err := first.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE storage_key=$1`, file.StorageKey); err != nil {
		t.Fatal(err)
	}
	lease, err := first.ClaimGeneratedFileCleanup(ctx, time.Minute)
	if err != nil || lease == nil {
		t.Fatal("孤立文件没有持久认领", err)
	}
	if next, err := second.ClaimGeneratedFileCleanup(ctx, time.Minute); err != nil || next != nil {
		t.Fatal("双连接同时认领孤立文件", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET lease_expires_at=clock_timestamp()-interval '1 second' WHERE storage_key=$1`, file.StorageKey); err != nil {
		t.Fatal(err)
	}
	replacement, err := second.ClaimGeneratedFileCleanup(ctx, time.Minute)
	if err != nil || replacement == nil || replacement.LeaseKey == lease.LeaseKey {
		t.Fatal("过期清理没有新租约", err)
	}
	if err := first.FinishGeneratedFileCleanup(ctx, *lease, ""); err == nil {
		t.Fatal("旧认领确认了新清理")
	}
	if err := second.FinishGeneratedFileCleanup(ctx, *replacement, "隔离删除失败"); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE storage_key=$1`, file.StorageKey); err != nil {
		t.Fatal(err)
	}
	retry, err := first.ClaimGeneratedFileCleanup(ctx, time.Minute)
	if err != nil || retry == nil {
		t.Fatal("删除失败没有保留重试", err)
	}
	if err := first.FinishGeneratedFileCleanup(ctx, *retry, ""); err != nil {
		t.Fatal(err)
	}
	writable, err := second.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file})
	if err != nil || writable[file.StorageKey] {
		t.Fatal("已清理文件路径被重新写入", err)
	}
	wrote := false
	if err := second.WriteGeneratedFile(ctx, file, func() error { wrote = true; return nil }); err == nil || wrote {
		t.Fatal("已清理路径仍执行文件写入", err)
	}
	file.Hash = hex.EncodeToString(make([]byte, 32))
	if _, err := second.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err == nil {
		t.Fatal("相同文件路径可改写原内容")
	}
}

func TestGeneratedFileCleanupSkipsActiveWriterAndKeepsCanceledIntent(t *testing.T) {
	first, second, connection, _, _ := openOperationsFixture(t)
	ctx := context.Background()
	file := fixtureGeneratedFile("active-writer")
	if _, err := first.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE storage_key=$1`, file.StorageKey); err != nil {
		t.Fatal(err)
	}
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	entered, finished := make(chan struct{}), make(chan error, 1)
	go func() {
		finished <- first.WriteGeneratedFile(writeCtx, file, func() error {
			close(entered)
			<-writeCtx.Done()
			return writeCtx.Err()
		})
	}()
	select {
	case <-entered:
	case err := <-finished:
		t.Fatal("文件写入夹具没有取得锁", err)
	case <-writeCtx.Done():
		t.Fatal("文件写入夹具超时")
	}
	if claimed, err := second.ClaimGeneratedFileCleanup(ctx, time.Minute); err != nil || claimed != nil {
		cancel()
		<-finished
		t.Fatal("清理认领了仍在写入的文件", err)
	}
	cancel()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatal("取消文件写入没有结束", err)
	}
	if claimed, err := second.ClaimGeneratedFileCleanup(ctx, time.Minute); err != nil || claimed == nil {
		t.Fatal("写入取消后创建意图丢失，无法清理", err)
	}
}

func TestGeneratedFileReferencesIgnoreOnlyCompletedDownloadReceipt(t *testing.T) {
	file := fixtureGeneratedFile("receipt")
	for _, tc := range []struct {
		name, status string
		input, extra bool
		want         int
	}{
		{name: "download", status: "succeeded", want: 0},
		{name: "input", status: "succeeded", input: true, want: 1},
		{name: "other-output", status: "succeeded", extra: true, want: 1},
		{name: "running-output", status: "running", want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := map[string]any{}
			if tc.input {
				input["source"] = file.URL
			}
			output := map[string]any{"artifact": map[string]any{"id": file.ResourceID, "url": file.URL}}
			if tc.extra {
				output["source"] = file.URL
			}
			payload, err := json.Marshal(map[string]any{"jobsById": map[string]any{"job": map[string]any{"status": tc.status, "input": input, "output": output}}})
			if err != nil {
				t.Fatal(err)
			}
			refs, err := generatedFileReferences(payload, file)
			if err != nil || len(refs) != tc.want {
				t.Fatal("任务下载回执与实际资源引用未区分", refs, err)
			}
		})
	}
}

func TestGeneratedFileCleanupWaitsForOriginalStateCommitLock(t *testing.T) {
	first, _, connection, _, _ := openOperationsFixture(t)
	ctx := context.Background()
	file := fixtureGeneratedFile("locked-orphan")
	if _, err := first.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE storage_key=$1`, file.StorageKey); err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStateCommit(ctx, tx); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if file, err := first.ClaimGeneratedFileCleanup(bounded, time.Minute); err == nil || file != nil {
		t.Fatal("清理越过尚未结束的原提交", err)
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("清理锁等待没有响应取消", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if file, err := first.ClaimGeneratedFileCleanup(ctx, time.Minute); err != nil || file == nil {
		t.Fatal("原提交结束后无法核对孤立文件", err)
	}
}

func TestGeneratedFileCommittedArtifactAndSQLHistoryBlockCleanup(t *testing.T) {
	first, _, connection, body, _ := openOperationsFixture(t)
	ctx := context.Background()
	file := fixtureGeneratedFile("protected-artifact")
	if _, err := first.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	artifact := media.Artifact{ID: file.ResourceID, OwnerID: "owner", Name: "protected.pdf", MimeType: "application/pdf", Size: file.Size, URL: file.URL, Status: "ready", CreatedAt: now, ExpiresAt: now.Add(-time.Hour)}
	body["artifacts"] = map[string]media.Artifact{artifact.ID: artifact}
	body["artifactHashes"] = map[string]string{artifact.ID: file.Hash}
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO works(id,owner_id,type,title) VALUES('file-history-work','owner','book','原历史')`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,document,created_by) VALUES('file-history','file-history-work',1,jsonb_build_object('pages',jsonb_build_array(jsonb_build_object('audioUrl',$1::text))),'owner')`, file.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE storage_key=$1`, file.StorageKey); err != nil {
		t.Fatal(err)
	}
	if file, err := first.ClaimGeneratedFileCleanup(ctx, time.Minute); err != nil || file != nil {
		t.Fatal("只有 SQL 中的历史引用没有保护过期文件", err)
	}
}

func TestGeneratedFileCleanupProtectsArtworkOnlyInOtherOwnersSQLHistory(t *testing.T) {
	first, _, connection, _, _ := openOperationsFixture(t)
	ctx := context.Background()
	file := fixtureGeneratedFile("historical-artwork")
	file.Kind, file.OwnerID, file.StorageKey = "artwork", "", "state/artworks/historical-artwork.svg"
	file.URL = "https://file.invalid/api/public/v1/artworks/historical-artwork.svg"
	if _, err := first.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO works(id,owner_id,type,title) VALUES('foreign-file-history','foreign','book','另一位作者原历史')`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,document,created_by) VALUES('foreign-file-revision','foreign-file-history',1,jsonb_build_object('pages',jsonb_build_array(jsonb_build_object('background',$1::text))),'foreign')`, file.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE storage_key=$1`, file.StorageKey); err != nil {
		t.Fatal(err)
	}
	if file, err := first.ClaimGeneratedFileCleanup(ctx, time.Minute); err != nil || file != nil {
		t.Fatal("另一位作者仅存在 SQL 中的历史图片被认领清理", err)
	}

	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_file_worker"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("file worker role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+role); err != nil {
		t.Fatal(err)
	}
	if err := setOwnerContext(ctx, tx, "owner", ""); err != nil {
		t.Fatal(err)
	}
	if found, err := generatedFileHasHistoricalReference(ctx, tx, file); err != nil || found {
		t.Fatal("普通作者越权读取了其他作者历史", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true)`); err != nil {
		t.Fatal(err)
	}
	if found, err := generatedFileHasHistoricalReference(ctx, tx, file); err != nil || !found {
		t.Fatal("非超级用户清理进程未取得历史引用读取范围", err)
	}
	if result, err := tx.Exec(ctx, `UPDATE editor_revisions SET label='worker-overwrite' WHERE id='foreign-file-revision'`); err != nil || result.RowsAffected() != 0 {
		t.Fatal("清理进程的读取范围被扩大成历史写权限", err)
	}
}
