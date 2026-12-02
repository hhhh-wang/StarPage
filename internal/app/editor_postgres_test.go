package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func postgresServiceFixture(t *testing.T) (*Service, config.Config, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("STARPAGE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("STARPAGE_TEST_DATABASE_URL not set; PostgreSQL service integration not executed")
	}
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("PostgreSQL test connection unavailable")
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	schema := "starpage_test_app_" + hex.EncodeToString(random)
	quoted := pgx.Identifier{schema}.Sanitize()
	runner, err := database.Open(ctx, url, schema)
	if err != nil {
		t.Fatal("isolated migration connection unavailable")
	}
	if _, err := runner.ApplyDirectory(ctx, "../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	runner.Close(ctx)
	if _, err := connection.Exec(ctx, "SET search_path TO "+quoted+",public"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer connection.Close(ctx)
		if !strings.HasPrefix(schema, "starpage_test_app_") {
			t.Error("unsafe schema cleanup")
			return
		}
		if _, err := connection.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("isolated app schema cleanup failed")
		}
	})
	cfg := config.Config{Environment: "test", DatabaseURL: url, DatabaseSchema: schema, UploadDir: t.TempDir(), ExternalWorker: true, SessionSecret: orgTestSecret(t), AdminSessionSecret: orgTestSecret(t), OrgSessionSecret: orgTestSecret(t), AdminMFAEncryptionKey: orgTestSecret(t), AdminTwoFactorCode: orgTestSecret(t)[:6]}
	service, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal("isolated application repository startup failed", err)
	}
	t.Cleanup(service.Close)
	preparePostgresAdminMFAFixture(t, service)
	return service, cfg, connection
}

func TestPostgresEditorServiceCommittedRollbackReadsAndReplicaConflict(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	var owner, workID string
	for id, work := range service.works {
		if service.documents[id] != nil && work.DeletedAt == nil {
			owner, workID = work.OwnerID, id
			break
		}
	}
	if owner == "" {
		t.Fatal("seed document fixture missing")
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal("second application startup failed", err)
	}
	t.Cleanup(replica.Close)
	input, err := service.GetDocument(owner, workID)
	if err != nil {
		t.Fatal(err)
	}
	original := copyValue(*input)
	input.Meta.Title = "事务保存后的星页"
	result, err := service.SaveDocument(owner, workID, *input)
	if err != nil || result.Revision != original.Revision+1 {
		t.Fatal("direct transaction save failed", err)
	}
	actual, err := replica.GetDocument(owner, workID)
	if err != nil || actual.Meta.Title != input.Meta.Title {
		t.Fatal("replica did not read committed SQL document", err)
	}
	duplicate, err := service.SaveDocument(owner, workID, *input)
	if err != nil || duplicate.Revision != result.Revision {
		t.Fatal("save receipt did not prevent duplicate version", err)
	}
	stale := copyValue(original)
	stale.Meta.Title = "不应覆盖另一个实例"
	if _, err := replica.SaveDocument(owner, workID, stale); err == nil {
		t.Fatal("stale replica overwrote committed document")
	}
	if replica.documents[workID].Revision != original.Revision {
		t.Fatal("failed replica advanced candidate cache")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_history_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.label='自动保存' THEN RAISE EXCEPTION 'test history failure'; END IF; RETURN NEW; END $$;
	CREATE TRIGGER fail_history_insert BEFORE INSERT ON editor_revisions FOR EACH ROW EXECUTE FUNCTION fail_history_insert()`); err != nil {
		t.Fatal(err)
	}
	before := copyValue(*service.documents[workID])
	candidate := copyValue(before)
	candidate.Meta.Title = "应回滚的星页"
	if _, err := service.SaveDocument(owner, workID, candidate); err == nil {
		t.Fatal("injected database failure accepted")
	}
	if service.documents[workID].Meta.Title != before.Meta.Title || service.documents[workID].Revision != before.Revision {
		t.Fatal("service cache advanced after transaction rollback")
	}
	committed, err := service.GetDocument(owner, workID)
	if err != nil || committed.Meta.Title != before.Meta.Title {
		t.Fatal("failed transaction leaked candidate content")
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER fail_history_insert ON editor_revisions"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveDocument(owner, workID, candidate); err != nil {
		t.Fatal("confirmed rollback did not permit explicit retry", err)
	}
	versions, err := service.ListVersions(owner, workID)
	if err != nil || len(versions) == 0 {
		t.Fatal("committed history unavailable", err)
	}
	version, err := service.GetVersion(owner, workID, versions[0].ID)
	if err != nil || version.Document.Meta.Title != candidate.Meta.Title {
		t.Fatal("historical document not read from repository", err)
	}
	var currentRevision int64
	if err := connection.QueryRow(ctx, "SELECT revision FROM editor_documents WHERE work_id=$1", workID).Scan(&currentRevision); err != nil || currentRevision != before.Revision+1 {
		t.Fatal("normalized document version inconsistent")
	}
}

func TestPostgresReplicaRefreshAllowsCurrentVersionSave(t *testing.T) {
	service, cfg, _ := postgresServiceFixture(t)
	ctx := context.Background()
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	var owner, workID string
	for id, work := range service.works {
		if service.documents[id] != nil && work.DeletedAt == nil {
			owner, workID = work.OwnerID, id
			break
		}
	}
	input, err := service.GetDocument(owner, workID)
	if err != nil {
		t.Fatal(err)
	}
	input.Meta.Title = "第一实例的已保存内容"
	if _, err := service.SaveDocument(owner, workID, *input); err != nil {
		t.Fatal(err)
	}
	if err := replica.EnsureWriteState(ctx); err == nil {
		t.Fatal("旧实例没有拒绝过期状态")
	}
	if err := replica.RefreshCommittedState(ctx); err != nil {
		t.Fatal("旧实例无法刷新已提交状态", err)
	}
	current, err := replica.GetDocument(owner, workID)
	if err != nil || replica.documents[workID].Revision != current.Revision || replica.works[workID].Title != input.Meta.Title {
		t.Fatal("SQL 文档与应用缓存没有一起刷新", err)
	}
	current.Meta.Title = "刷新后由第二实例继续保存"
	if _, err := replica.SaveDocument(owner, workID, *current); err != nil {
		t.Fatal("刷新后仍被旧状态锁住", err)
	}
}

func TestPostgresKnownRollbackRestoresGenericMutationCache(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	var owner string
	for _, work := range service.works {
		if work.DeletedAt == nil {
			owner = work.OwnerID
			break
		}
	}
	before := service.users[owner].Nickname
	candidateNickname := "待回滚的昵称"
	retryNickname := "显式重新保存的昵称"
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_test_profile() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN IF NEW.nickname='待回滚的昵称' THEN RAISE EXCEPTION 'test profile rollback'; END IF; RETURN NEW; END $$;
	CREATE TRIGGER reject_test_profile BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION reject_test_profile()`); err != nil {
		t.Fatal(err)
	}
	release, err := service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateProfile(owner, PatchMeInput{Nickname: &candidateNickname}); err != nil {
		release()
		t.Fatal(err)
	}
	service.MarkDirty()
	if err := service.Persist(ctx); err == nil {
		release()
		t.Fatal("数据库失败未上报")
	}
	release()
	if !service.pendingKnownRollback || service.users[owner].Nickname != "待回滚的昵称" {
		t.Fatal("没有保留待恢复的回滚状态")
	}
	if err := service.EnsureWriteState(ctx); err == nil {
		t.Fatal("回滚后未恢复缓存就再次写入")
	}
	if err := service.RefreshCommittedState(ctx); err != nil {
		t.Fatal(err)
	}
	if service.pendingKnownRollback || service.dirty || service.users[owner].Nickname != before {
		t.Fatal("已回滚事务的候选资料仍可见")
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_test_profile ON users"); err != nil {
		t.Fatal(err)
	}
	if err := service.runStateStep(ctx, func() error {
		_, err := service.UpdateProfile(owner, PatchMeInput{Nickname: &retryNickname})
		service.MarkDirty()
		return err
	}); err != nil {
		t.Fatal("核对回滚后不能重新保存", err)
	}
	var actual string
	if err := connection.QueryRow(ctx, "SELECT nickname FROM users WHERE id=$1", owner).Scan(&actual); err != nil || actual != "显式重新保存的昵称" {
		t.Fatal("重试没有保存真实用户关系表", err)
	}
}

func TestPostgresLegacySnapshotInitializesDocumentRepositoryWithoutChangingAuthorContent(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	service.mu.RLock()
	state, _, _ := service.snapshotLocked()
	state = copyValue(state)
	service.mu.RUnlock()
	state.UserSecurity = nil
	var owner, workID string
findText:
	for id, document := range state.Documents {
		for _, page := range document.Pages {
			for _, object := range page.Objects {
				if object.Type != "text" {
					continue
				}
				owner, workID = state.Works[id].OwnerID, id
				object.Props["fontFamily"] = "KaiTi"
				object.Props["text"] = "旧作者保存的原始文字"
				break findText
			}
		}
	}
	if workID == "" {
		t.Fatal("legacy document fixture missing")
	}
	expected := copyValue(*state.Documents[workID])
	payload, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	service.Close()
	var schema string
	if err := connection.QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_app_") {
		t.Fatal("unsafe legacy fixture schema")
	}
	resetTx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resetTx.Exec(ctx, `ALTER TABLE point_ledger DISABLE TRIGGER USER;
ALTER TABLE point_ledger_order_state DISABLE TRIGGER USER;
TRUNCATE point_ledger,point_ledger_order_state,generation_jobs,works,series,users,organizations CASCADE;
INSERT INTO point_ledger_order_state(singleton,position,count,pending_count) VALUES(true,0,0,0);
ALTER TABLE point_ledger_order_state ENABLE TRIGGER USER;
ALTER TABLE point_ledger ENABLE TRIGGER USER;
DELETE FROM application_state_commits`); err != nil {
		_ = resetTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := resetTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, "UPDATE application_state SET payload=$1::jsonb,state_revision=0,editor_projection_version=0,content_projection_version=0,media_projection_version=0,generation_projection_version=0,identity_projection_version=0,commerce_projection_version=0,cms_projection_version=0,education_projection_version=0,operations_projection_version=0,timestamp_projection_version=0", string(payload)); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal("legacy snapshot repository startup failed", err)
	}
	t.Cleanup(restored.Close)
	actual, err := restored.GetDocument(owner, workID)
	if err != nil || !reflect.DeepEqual(expected, *actual) {
		t.Fatal("旧快照回填改变了作者字体、正文、版本或时间", err)
	}
	var marker int
	if err := connection.QueryRow(ctx, "SELECT editor_projection_version FROM application_state").Scan(&marker); err != nil || marker != 1 {
		t.Fatal("旧格式没有完成一次性文档仓储回填", err)
	}
}
