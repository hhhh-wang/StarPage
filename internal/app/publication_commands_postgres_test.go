package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type publicationModerationFunc func(context.Context, ai.ModerationRequest) (*ai.ModerationResult, error)

func (f publicationModerationFunc) Moderate(ctx context.Context, input ai.ModerationRequest) (*ai.ModerationResult, error) {
	return f(ctx, input)
}

func TestPostgresPublicationModerationWaitReleasesMutationAndFreezesSource(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	var work *WorkDetail
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		work, err = s.CreateWorkContext(mutation, identity.Actor{UserID: session.User.ID}, content.CreateWorkInput{Type: "book", Title: "冻结审核前的星页"}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	document, err := s.GetDocument(session.User.ID, work.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "original-review-text", Type: "text", Width: 300, Height: 90, Visible: true, Props: map[string]any{"text": "原发布正文", "fontFamily": "KaiTi"}}}
	if _, err := s.SaveDocument(session.User.ID, work.Work.ID, *document); err != nil {
		t.Fatal(err)
	}
	entered := make(chan ai.ModerationRequest, 1)
	held, release := controlledRelease()
	t.Cleanup(release)
	s.moderationProvider = publicationModerationFunc(func(ctx context.Context, input ai.ModerationRequest) (*ai.ModerationResult, error) {
		entered <- input
		select {
		case <-held:
			return &ai.ModerationResult{Risk: "low"}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	publication, err := s.PublishWorkContext(ctx, identity.Actor{UserID: session.User.ID, RequestID: "original-publish-trace"}, work.Work.ID, community.PublicationOptions{RequestKey: "worker-original-publication"})
	if err != nil || publication.TaskID == "" {
		t.Fatal("发布没有返回持久审核任务", err)
	}
	select {
	case <-entered:
		t.Fatal("HTTP/应用发布等待了外部审核调用")
	default:
	}
	lease, err := s.stateStore.(*database.StateStore).ClaimWorkerTask(ctx, "publication-app-test", time.Minute)
	if err != nil || lease == nil || lease.ID != publication.TaskID {
		t.Fatal(err)
	}
	done := make(chan generationRunResult, 1)
	go func() {
		job, err := s.ProcessLeasedJob(ctx, lease.ID, lease.WorkerID)
		done <- generationRunResult{job, err}
	}()
	select {
	case request := <-entered:
		if request.RequestID != "original-publish-trace" || request.JobID != publication.TaskID || !strings.Contains(request.Text, "原发布正文") {
			t.Fatal("供应商审核没有收到冻结正文和原标识")
		}
	case result := <-done:
		t.Fatal("审核在供应商调用前结束", result.err)
	case <-time.After(10 * time.Second):
		t.Fatal("持久审核任务没有开始")
	}
	latest, err := s.GetDocument(session.User.ID, work.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	latest.Pages[0].Objects[0].Props["text"] = "外部审核等待期间的新草稿"
	if _, err := s.SaveDocument(session.User.ID, work.Work.ID, *latest); err != nil {
		t.Fatal("审核等待期间文档保存被阻断", err)
	}
	release()
	result := <-done
	if result.err != nil || result.job.Status != ai.JobSucceeded {
		t.Fatal("审核终态未提交", result.err)
	}
	if _, err := s.ReviewPublicationContext(ctx, identityRepositorySuperActor(t, s), publication.Review.ID, true, community.ReviewInput{Note: "核对冻结原文档", RequestKey: "app-original-approve"}); err != nil {
		t.Fatal(err)
	}
	public, err := s.GetPublicationContext(ctx, "", publication.Publication.ID)
	if err != nil || public.Publication.Pages[0].Objects[0].Props["text"] != "原发布正文" {
		t.Fatal("公开版本跟随等待期间新草稿变化", err)
	}
	var ledgerCount int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM point_ledger WHERE ref_id=$1`, publication.TaskID).Scan(&ledgerCount); err != nil || ledgerCount != 0 {
		t.Fatal("内部审核任务错误扣取创作积分", err)
	}
}
