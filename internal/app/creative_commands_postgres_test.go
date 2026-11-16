package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/video"
)

func queueCreativeSourceFixture(t *testing.T, service *Service, owner string, input ai.CreateJobInput) (*ai.Job, *database.WorkerTask) {
	t.Helper()
	ctx := context.Background()
	var job *ai.Job
	if err := service.runStateStep(ctx, func() error {
		var err error
		job, err = service.CreateJob(owner, input)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	service.mu.RLock()
	store, ok := service.stateStore.(*database.StateStore)
	service.mu.RUnlock()
	if !ok {
		t.Fatal("创作来源夹具需要真实任务仓储")
	}
	lease, err := store.ClaimWorkerTask(ctx, "creative-source-test", time.Minute)
	if err != nil || lease == nil || lease.ID != job.ID {
		t.Fatal("创作来源夹具没有取得原任务租约", err)
	}
	return job, lease
}

func awaitCreativeSourceRun(t *testing.T, run *runningGeneration) generationRunResult {
	t.Helper()
	select {
	case result := <-run.done:
		run.awaited = true
		return result
	case <-time.After(20 * time.Second):
		t.Fatal("创作来源任务未在隔离测试等待窗口内结束")
		return generationRunResult{}
	}
}

func TestPostgresCreativeCommandsFreshSeedHasCompleteCardSource(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	var workID, ownerID string
	var count, actual int
	if err := connection.QueryRow(ctx, `SELECT s.work_id,s.owner_id,s.card_count,(SELECT count(*) FROM cards c WHERE c.set_id=s.id AND c.owner_id=s.owner_id) FROM card_sets s JOIN works w ON w.id=s.work_id JOIN users u ON u.id=s.owner_id WHERE w.type='card' AND s.name='山海异兽录 · 星火套组'`).Scan(&workID, &ownerID, &count, &actual); err != nil || count != 12 || actual != 12 {
		t.Fatal("首次启动丢失示例卡组或卡牌原结构", err)
	}
	project, err := service.GetCardSetContext(ctx, ownerID, workID)
	if err != nil || project.Set.WorkID != workID || project.Set.OwnerID != ownerID || len(project.Cards) != 12 || project.Theme.ID != "cth-shanhai" {
		t.Fatal("初始示例卡组没有真实来源或归属", err)
	}
	for index, card := range project.Cards {
		if card.Index != index+1 || card.SetID != workID || card.OwnerID != ownerID || card.ImageURL != "" || card.CreatedAt.IsZero() {
			t.Fatal("初始卡牌序号、归属、空图或原时间不准确")
		}
	}
	var source []byte
	if err := connection.QueryRow(ctx, `SELECT source_timestamps FROM card_sets WHERE id=$1`, workID).Scan(&source); err != nil {
		t.Fatal(err)
	}
	var metadata struct {
		SchemaVersion int                  `json:"schemaVersion"`
		Values        map[string]time.Time `json:"values"`
	}
	if json.Unmarshal(source, &metadata) != nil || metadata.SchemaVersion != 1 || !metadata.Values["created_at"].Equal(project.Set.CreatedAt) || !metadata.Values["updated_at"].Equal(project.Set.UpdatedAt) {
		t.Fatal("初始示例没有保留精确来源时间")
	}
}

func TestPostgresCreativeCommandsProtectedFileCurrentSourceAndNoAggregate(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	actor := contentPostgresActor(t, service)
	currentName := "视频卡组当前SQL作者"
	if _, err := connection.Exec(ctx, `UPDATE users SET nickname=$2 WHERE id=$1`, actor.UserID, currentName); err != nil {
		t.Fatal(err)
	}
	counter := contentPostgresCountingStore(t, service)
	beforeRevision, beforeCommits := contentPostgresCommitCounts(t, connection)
	input := video.CreateProjectInput{Title: "真实应用视频", Theme: "保护原文件和协议", Ratio: "9:16", AgreementAccepted: true}
	var created *WorkDetail
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		created, err = service.CreateVideoProjectContext(mutation, actor, input, "app-creative-protected-video")
		return err
	}); err != nil || created.Video == nil || created.Work.OwnerName != currentName || created.Video.OwnerID != actor.UserID || created.Video.AgreementAcceptedAt == nil {
		t.Fatal("实际应用没有按当前SQL作者提交完整视频", err)
	}
	afterRevision, afterCommits := contentPostgresCommitCounts(t, connection)
	if afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 || counter.saves != 0 {
		t.Fatal("专用视频命令之后额外保存了全站快照")
	}
	location, err := url.Parse(created.Work.CoverURL)
	if err != nil {
		t.Fatal(err)
	}
	artworkID := strings.TrimSuffix(filepath.Base(location.Path), ".svg")
	asset, body, err := service.ArtworkContext(ctx, media.AccessPrincipal{Kind: media.AccessUser, Actor: actor}, artworkID)
	digest := sha256.Sum256(body)
	if err != nil || !bytes.Contains(body, []byte(`<svg xmlns="http://www.w3.org/2000/svg"`)) || asset.OwnerID != actor.UserID || asset.Hash != hex.EncodeToString(digest[:]) || asset.Size != int64(len(body)) {
		t.Fatal("真实应用私有封面不是受保护的实际SVG", err)
	}
	before := contentPostgresEvidence(t, connection)
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		replay, err := service.CreateVideoProjectContext(mutation, actor, input, "app-creative-protected-video")
		if err == nil && !reflect.DeepEqual(created, replay) {
			t.Error("原视频结果被当前读取替换")
		}
		return err
	}); err != nil || !reflect.DeepEqual(before, contentPostgresEvidence(t, connection)) || counter.saves != 0 {
		t.Fatal("原视频重放创建文件、审计或额外提交", err)
	}
	replica, err := Open(ctx, cfg, service.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	script := "另一实例保存后的实际脚本"
	if _, err := replica.PatchVideoProjectContext(ctx, actor, created.Work.ID, video.PatchProjectInput{Script: &script}, "app-creative-current-video"); err != nil {
		t.Fatal(err)
	}
	project, err := service.GetVideoProjectContext(ctx, actor.UserID, created.Work.ID)
	if err != nil || project.Script != script || !project.CreatedAt.Equal(created.Video.CreatedAt) {
		t.Fatal("专用视频读取混用了旧实例项目", err)
	}
	themes, err := service.CardThemesContext(ctx)
	if err != nil || len(themes) == 0 {
		t.Fatal(err)
	}
	set, err := service.CreateCardSetContext(ctx, actor, cards.CreateSetInput{ThemeID: themes[0].ID, CardCount: 6}, "app-creative-protected-set")
	if err != nil || set.CardSet == nil || set.Work.PageCount != 6 || len(set.CardSet.Cards) != 6 {
		t.Fatal("实际应用卡组创建不完整", err)
	}
	before = contentPostgresEvidence(t, connection)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_creative_app_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated creative app rollback'; END $$; CREATE TRIGGER reject_creative_app_receipt BEFORE INSERT ON content_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_creative_app_receipt()`); err != nil {
		t.Fatal(err)
	}
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		return service.DeleteCardContext(mutation, actor, set.Work.ID, set.CardSet.Cards[0].ID, "app-creative-failed-card-delete")
	}); err == nil || counter.saves != 0 || !reflect.DeepEqual(before, contentPostgresEvidence(t, connection)) {
		t.Fatal("卡牌删除失败回退为aggregate提交或留下局部结果", err)
	}
	actual, err := replica.GetCardSetContext(ctx, actor.UserID, set.Work.ID)
	if err != nil || actual.Set.CardCount != 6 || actual.Cards[0].ID != set.CardSet.Cards[0].ID {
		t.Fatal("失败删除后SQL或副本卡组丢失原卡牌", err)
	}
}

func TestPostgresCreativeCommandsLateGenerationKeepsAuthorEdit(t *testing.T) {
	for _, target := range []string{"running_card", "running_video", "queued_video"} {
		t.Run(target, func(t *testing.T) {
			service, cfg, connection := postgresServiceFixture(t)
			ctx := context.Background()
			owner := func() string {
				service.mu.RLock()
				defer service.mu.RUnlock()
				return generationOwner(t, service)
			}()
			actor := identity.Actor{UserID: owner}
			var work *WorkDetail
			var err error
			capability, parameters := ai.CapVideo, map[string]any{"stage": "script"}
			if target == "running_card" {
				themes, err := service.CardThemesContext(ctx)
				if err != nil || len(themes) == 0 {
					t.Fatal(err)
				}
				work, err = service.CreateCardSetContext(ctx, actor, cards.CreateSetInput{ThemeID: themes[0].ID, CardCount: 6}, "app-late-card-source")
				if err == nil {
					capability, parameters = ai.CapCard, map[string]any{"cardId": work.CardSet.Cards[0].ID}
				}
			} else {
				work, err = service.CreateVideoProjectContext(ctx, actor, video.CreateProjectInput{Theme: "迟到视频原主题", AgreementAccepted: true}, "app-late-video-source")
			}
			if err != nil {
				t.Fatal(err)
			}
			replica, err := Open(ctx, cfg, service.logger)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(replica.Close)
			held, release := controlledRelease()
			entered := make(chan struct{}, 1)
			var calls atomic.Int32
			service.aiProvider = generationProviderFunc(func(ctx context.Context, input ai.GenerateRequest) (json.RawMessage, error) {
				calls.Add(1)
				entered <- struct{}{}
				if target == "queued_video" {
					return json.RawMessage(`{"text":"旧排队任务脚本"}`), nil
				}
				select {
				case <-held:
					return json.RawMessage(`{"text":"迟到供应商脚本","images":["https://creative.invalid/late.png"]}`), nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			})
			originalInput := ai.CreateJobInput{RequestKey: "app-creative-source-original-" + target, WorkID: work.Work.ID, Capability: capability, Prompt: "创作来源绑定回归", Parameters: parameters}
			job, lease := queueCreativeSourceFixture(t, service, owner, originalInput)
			var run *runningGeneration
			if target != "queued_video" {
				run = beginGeneration(t, service, job.ID, lease.WorkerID, release)
				awaitRunningProvider(t, entered, run)
			}
			savedText := "作者已经保存的新内容"
			mutation, cancel := context.WithTimeout(ctx, 3*time.Second)
			if target == "running_card" {
				_, err = replica.PatchCardContext(mutation, actor, work.Work.ID, work.CardSet.Cards[0].ID, cards.PatchCardInput{Name: &savedText}, "app-creative-edit-running-card")
			} else {
				_, err = replica.PatchVideoProjectContext(mutation, actor, work.Work.ID, video.PatchProjectInput{Script: &savedText}, "app-creative-edit-video-source")
			}
			cancel()
			if err != nil {
				release()
				t.Fatal("等待供应商时SQL作者保存被阻塞", err)
			}
			if target == "queued_video" {
				run = beginGeneration(t, service, job.ID, lease.WorkerID, release)
			} else {
				release()
			}
			result := awaitCreativeSourceRun(t, run)
			if result.err != nil || result.job == nil || result.job.Status != ai.JobFailed || target == "queued_video" && calls.Load() != 0 {
				t.Fatal("已改变来源的旧任务没有失败或仍进入供应商", result.err)
			}
			if target == "running_card" {
				actual, err := replica.GetCardSetContext(ctx, owner, work.Work.ID)
				if err != nil || actual.Cards[0].Name != savedText || actual.Cards[0].ImageURL != "" {
					t.Fatal("迟到卡面生成覆盖了实际SQL作者修改", err)
				}
			} else {
				actual, err := replica.GetVideoProjectContext(ctx, owner, work.Work.ID)
				if err != nil || actual.Script != savedText {
					t.Fatal("旧视频任务覆盖了实际SQL作者脚本", err)
				}
			}
			view, err := service.stateStore.(*database.StateStore).LoadAccountLedger(ctx, owner)
			if err != nil || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 1 || countJobLedger(view.Ledger, job.ID, billing.LedgerSettle) != 0 {
				t.Fatal("创作来源冲突没有恰好退回原预扣", err)
			}
			if target == "queued_video" {
				beforeRevision, beforeCommits := contentPostgresCommitCounts(t, connection)
				replayed, err := service.CreateJob(owner, originalInput)
				afterRevision, afterCommits := contentPostgresCommitCounts(t, connection)
				if err != nil || replayed.ID != job.ID || replayed.CreativeSourceStamp != job.CreativeSourceStamp || replayed.Status != ai.JobFailed || beforeRevision != afterRevision || beforeCommits != afterCommits {
					t.Fatal("原请求没有只读返回原来源和失败结果", err)
				}
				admin := identityRepositorySuperActor(t, service)
				estimate, err := service.AdminRetryEstimate(admin, job.ID)
				if err != nil {
					t.Fatal(err)
				}
				var retried *ai.Job
				if err := service.runStateStep(ctx, func() error {
					var err error
					retried, err = service.RetryAdminJob(admin, job.ID, AdminRetryInput{RequestKey: "app-creative-source-retry", ExpectedCost: &estimate.Cost, Reason: "按已确认新来源重试"})
					return err
				}); err != nil || retried.ID == job.ID || retried.RetryOf != job.ID || retried.CreativeSourceStamp == "" || retried.CreativeSourceStamp == job.CreativeSourceStamp {
					t.Fatal("新重试没有捕获当前来源或沿用了旧排队绑定", err)
				}
			}
		})
	}
}
