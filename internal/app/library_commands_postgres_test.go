package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func TestPostgresLibraryCommandsUseCurrentRepositoryAcrossInstancesAndRollback(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	actor := contentPostgresActor(t, service)
	counter := contentPostgresCountingStore(t, service)
	if err := service.RefreshCommittedState(ctx); err != nil {
		t.Fatal("角色命令当前缓存基线刷新失败")
	}
	beforeCharacters := copyValue(service.characters)
	beforeRevision, beforeCommits := contentPostgresCommitCounts(t, connection)
	created, err := service.CreateLibraryCharacter(actor.UserID, content.LibraryCharacterInput{Name: "无ctx入口的真实SQL角色", Style: "作者自定义画风", Prompt: "保留作者提示词", Actions: []string{"阅读"}, Expressions: []string{"微笑"}})
	if err != nil || created == nil || created.Version != 1 {
		t.Fatal("无ctx角色入口没有直接SQL执行", err)
	}
	var committedBody []byte
	var committed struct {
		Characters map[string]*content.LibraryCharacter `json:"characters"`
	}
	if err := connection.QueryRow(ctx, `SELECT payload FROM application_state`).Scan(&committedBody); err != nil || json.Unmarshal(committedBody, &committed) != nil || committed.Characters[created.ID] == nil || !reflect.DeepEqual(committed.Characters[created.ID], created) || !reflect.DeepEqual(service.characters[created.ID], committed.Characters[created.ID]) {
		t.Fatal("角色结果没有来自真实提交，或缓存并非从已提交快照刷新")
	}
	for id, original := range beforeCharacters {
		if !reflect.DeepEqual(service.characters[id], original) {
			t.Fatal("角色直接命令改写了其他缓存角色")
		}
	}
	afterRevision, afterCommits := contentPostgresCommitCounts(t, connection)
	if afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 || counter.saves != 0 {
		t.Fatal("公开旧角色入口另外保存了全站快照")
	}
	location, err := url.Parse(created.ImageURL)
	if err != nil {
		t.Fatal("角色形象地址无效")
	}
	filename := filepath.Base(location.Path)
	image, err := os.ReadFile(filepath.Join(cfg.UploadDir, "state", "artworks", filename))
	if err != nil || !bytes.Contains(image, []byte("<svg")) {
		t.Fatal("角色形象未真实写入受保护文件入口")
	}
	digest := sha256.Sum256(image)
	var registered int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM generated_file_intents WHERE owner_id=$1 AND resource_url=$2 AND status='committed' AND sha256=$3 AND size_bytes=$4`, actor.UserID, created.ImageURL, hex.EncodeToString(digest[:]), int64(len(image))).Scan(&registered); err != nil || registered != 1 {
		t.Fatal("角色文件没有由准备阶段原摘要登记并在SQL命令提交时关联")
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal("角色跨实例仓储启动失败", err)
	}
	t.Cleanup(replica.Close)
	replica.cancel()
	replica.background.Wait()
	list, err := replica.CharacterLibrary(actor.UserID)
	found := false
	for _, character := range list {
		if character.ID == created.ID {
			found = reflect.DeepEqual(character, *created)
		}
	}
	if err != nil || !found {
		t.Fatal("第二实例没有读取已提交完整角色与原时间", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE library_characters SET prompt='独立SQL保存的作者提示词' WHERE id=$1`, created.ID); err != nil {
		t.Fatal(err)
	}
	copy, err := replica.DuplicateLibraryCharacterContext(ctx, actor, created.ID, "app-library-copy-original", &created.UpdatedAt)
	if err != nil || copy == nil || copy.Prompt != "独立SQL保存的作者提示词" || copy.ID == created.ID || copy.ImageURL != created.ImageURL {
		t.Fatal("跨实例副本读取了缓存或丢失真实作者内容", err)
	}
	original, err := service.ContentCommandContext(ctx, actor, "app-library-copy-original")
	if err != nil || original == nil || !reflect.DeepEqual(original.LibraryCharacter, copy) {
		t.Fatal("角色复制原结果没有跨实例冻结", err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_library_command_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated library history failure'; END $$; CREATE TRIGGER reject_library_command_history BEFORE INSERT ON library_character_versions FOR EACH ROW EXECUTE FUNCTION reject_library_command_history()`); err != nil {
		t.Fatal("角色失败回滚故障注入不可用")
	}
	before := contentPostgresEvidence(t, connection)
	failed, err := replica.UpdateLibraryCharacterContext(ctx, actor, copy.ID, content.LibraryCharacterInput{Name: "必须回滚的角色名"}, "app-library-rollback", &copy.UpdatedAt)
	var business *apperr.Error
	if failed != nil || !errors.As(err, &business) || business.Status != 503 || !reflect.DeepEqual(before, contentPostgresEvidence(t, connection)) {
		t.Fatal("角色SQL失败回退缓存或留下部分记录、审计、回执")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_library_command_history ON library_character_versions; DROP FUNCTION reject_library_command_history()`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE access_jti=$1`, actor.TokenID); err != nil {
		t.Fatal(err)
	}
	_, err = service.ContentCommandContext(ctx, actor, "app-library-copy-original")
	if !errors.As(err, &business) || business.Status != 401 {
		t.Fatal("SQL退出会话仍跨实例读取角色原结果")
	}
}

func TestPostgresLibraryCommandsAllowActualAccountDeletionWithReferencesAndActiveJobs(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	service.cancel()
	service.background.Wait()
	ctx := context.Background()
	session, password := identityRepositoryTestUser(t, service)
	claims, err := service.userTokens.Parse(session.AccessToken)
	if err != nil {
		t.Fatal("注销回归用户会话无效")
	}
	actor := identity.Actor{UserID: session.User.ID, TokenID: claims.JTI}
	character, err := service.CreateLibraryCharacterContext(ctx, actor, content.LibraryCharacterInput{Name: "注销作者角色", Prompt: "待合法注销的作者内容"}, "library-account-original")
	if err != nil {
		t.Fatal(err)
	}
	work, err := service.CreateWorkContext(ctx, actor, content.CreateWorkInput{Type: "book", Title: "注销作者星页"}, "library-account-work")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.RunContentCommandContext(ctx, actor, content.Command{Operation: "use_library_character", RequestKey: "library-account-source", CharacterID: character.ID, WorkID: work.Work.ID}); err != nil {
		t.Fatal(err)
	}
	jobID := idgen.New("library-deletion-job")
	if err := service.runStateStep(ctx, func() error {
		service.mu.Lock()
		service.jobsByID[jobID] = &ai.Job{ID: jobID, OwnerID: actor.UserID, Capability: ai.CapCharacter, Status: ai.JobQueued, Input: map[string]any{"parameters": map[string]any{"characterId": character.ID}}, CreatedAt: time.Now().UTC()}
		service.markDirtyLocked()
		service.mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal("无法预置本隔离用户真实queued生成记录", err)
	}
	var reference, active int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM book_characters WHERE source_library_id=$1),(SELECT count(*) FROM generation_jobs WHERE id=$2 AND status='queued')`, character.ID, jobID).Scan(&reference, &active); err != nil || reference != 1 || active != 1 {
		t.Fatal("注销回归没有预置真实引用和运行队列证据")
	}
	if err := service.runStateStep(ctx, func() error {
		if _, err := service.RequestAccountDeletion(actor.UserID, AccountDeletionInput{Password: password, Reason: "隔离角色库注销验证"}); err != nil {
			return err
		}
		service.mu.Lock()
		service.deletionRequests[actor.UserID].ScheduledAt = time.Now().Add(-time.Hour)
		service.markDirtyLocked()
		service.mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.runStateStep(ctx, func() error { service.processDueDeletions(); return nil }); err != nil {
		t.Fatal("真实用户注销被角色库引用或后续才cancel的任务阻断", err)
	}
	var current, history, receipts, removedJob int
	var deleted bool
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM library_characters WHERE id=$1),(SELECT count(*) FROM library_character_versions WHERE character_id=$1),(SELECT count(*) FROM content_command_receipts WHERE owner_id=$2 AND operation='create_library_character'),(SELECT count(*) FROM generation_jobs WHERE id=$3 AND deleted_at IS NOT NULL),(SELECT deleted_at IS NOT NULL FROM users WHERE id=$2)`, character.ID, actor.UserID, jobID).Scan(&current, &history, &receipts, &removedJob, &deleted); err != nil || current != 0 || history != 0 || receipts != 0 || removedJob != 1 || !deleted {
		t.Fatalf("合法注销证据不完整: current=%d history=%d receipts=%d removedJob=%d deleted=%t", current, history, receipts, removedJob, deleted)
	}
}
