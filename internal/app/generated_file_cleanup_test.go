package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/media"
)

func TestPostgresUploadRollbackRegistersAndCleansOnlyKnownOrphan(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_registered_asset() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated asset rollback'; END $$;CREATE TRIGGER fail_registered_asset BEFORE INSERT ON assets FOR EACH ROW EXECUTE FUNCTION fail_registered_asset()`); err != nil {
		t.Fatal(err)
	}
	var asset *media.Asset
	if err := s.runStateStep(ctx, func() error {
		var err error
		asset, err = s.UploadAsset(session.User.ID, "fixture.txt", "text/plain", []byte("original upload body"))
		return err
	}); err == nil {
		t.Fatal("上传元信息提交故障未传播")
	}
	name := filepath.Join(s.cfg.UploadDir, "users", session.User.ID, asset.ID+".txt")
	if _, err := os.Stat(name); err != nil {
		t.Fatal("夹具没有产生已登记未提交文件", err)
	}
	unrelated := filepath.Join(s.cfg.UploadDir, "unrelated-user-file.txt")
	if err := os.WriteFile(unrelated, []byte("preserve unrelated file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_registered_asset ON assets`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE resource_id=$1`, asset.ID); err != nil {
		t.Fatal(err)
	}
	s.cleanupGeneratedFile()
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("确认回滚后的已登记文件没有清理", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatal("清理碰到了无创建记录的用户文件", err)
	}
	var status string
	if err := connection.QueryRow(ctx, `SELECT status FROM generated_file_intents WHERE resource_id=$1`, asset.ID).Scan(&status); err != nil || status != "deleted" {
		t.Fatal("文件清理结果没有持久化", err)
	}
}

func TestPostgresFileCleanupKeepsChangedBytesAndRetriesOriginalHash(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	name := filepath.Join(s.cfg.UploadDir, "users", session.User.ID, "isolated-orphan.txt")
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	body := []byte("original registered bytes")
	if err := s.writeLocalGeneratedFile(session.User.ID, "isolated-orphan", "asset", name, "https://asset.invalid/isolated-orphan", body); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("different bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.writeLocalGeneratedFile(session.User.ID, "isolated-orphan", "asset", name, "https://asset.invalid/isolated-orphan", body); err == nil {
		t.Fatal("重复写入覆盖了已经改变的文件")
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE resource_id='isolated-orphan'`); err != nil {
		t.Fatal(err)
	}
	s.cleanupGeneratedFile()
	if _, err := os.Stat(name); err != nil {
		t.Fatal("清理删除了哈希不符的文件", err)
	}
	if err := os.WriteFile(name, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE resource_id='isolated-orphan'`); err != nil {
		t.Fatal(err)
	}
	s.cleanupGeneratedFile()
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("原文件恢复后没有完成重试", err)
	}
}

func TestPostgresFileCleanupExpiresCompletedJobDownloadWithoutChangingHistory(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	now := time.Now().UTC()
	started := now.Add(-2 * time.Hour)
	artifact := media.Artifact{ID: "expired-download", OwnerID: session.User.ID, JobID: "completed-download-job", Name: "original.pdf", MimeType: "application/pdf",
		URL: s.absoluteURL("/api/v1/artifacts/expired-download/download"), Status: "ready", CreatedAt: started, ExpiresAt: now.Add(-time.Hour)}
	body := []byte("original download body")
	artifact.Size = int64(len(body))
	if err := s.runStateStep(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.artifacts[artifact.ID] = &artifactRecord{Artifact: artifact, Body: body}
		s.jobsByID[artifact.JobID] = &ai.Job{ID: artifact.JobID, OwnerID: session.User.ID, Capability: ai.CapExport, Status: ai.JobSucceeded, Progress: 100,
			Stage: "completed", Input: map[string]any{}, Output: map[string]any{"artifact": artifact, "pageCount": 2}, Discount: 100, Attempts: 1,
			CreatedAt: started, StartedAt: &started, CompletedAt: &now}
		s.markDirtyLocked()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	originalJob := copyValue(*s.jobsByID[artifact.JobID])
	name := s.stateBodyPath("artifacts", artifact.ID, ".bin")
	if _, err := connection.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()-interval '1 second' WHERE resource_id=$1`, artifact.ID); err != nil {
		t.Fatal(err)
	}
	s.cleanupGeneratedFile()
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("已完成任务的下载链接阻止了过期产物清理", err)
	}
	var status string
	if err := connection.QueryRow(ctx, `SELECT status FROM generated_file_intents WHERE resource_id=$1`, artifact.ID).Scan(&status); err != nil || status != "deleted" {
		t.Fatal("过期下载清理未确认", status, err)
	}
	if !reflect.DeepEqual(copyValue(*s.jobsByID[artifact.JobID]), originalJob) {
		t.Fatal("清理改写了原任务结果")
	}
	if err := s.runStateStep(ctx, func() error { s.MarkDirty(); return nil }); err != nil {
		t.Fatal("过期下载历史阻止了后续业务提交", err)
	}
}
