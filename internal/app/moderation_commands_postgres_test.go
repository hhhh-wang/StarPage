package app

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func TestPostgresModerationCommandsShareRequestMutationAndReadCurrentReplica(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	var work *WorkDetail
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		work, err = s.CreateWorkContext(mutation, identity.Actor{UserID: session.User.ID}, content.CreateWorkInput{Type: "book", Title: "事务处置原星页"}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	publication, err := s.PublishWorkContext(ctx, identity.Actor{UserID: session.User.ID}, work.Work.ID, community.PublicationOptions{RequestKey: "app-moderation-publish"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReviewPublicationContext(ctx, actor, publication.Review.ID, true, community.ReviewInput{Note: "原公开审核"}); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, s.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	input := community.WorkModerationInput{Reason: "当前状态复核下架", RequestKey: "app-original-takedown", PublicationID: publication.Publication.ID}
	var before int64
	if err := connection.QueryRow(ctx, `SELECT state_revision FROM application_state WHERE id='default'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		_, err := s.AdminTakeDownWorkContext(ctx, actor, work.Work.ID, input)
		return err
	}); err != nil {
		t.Fatal("已有请求入口中的直接命令重入或提交失败", err)
	}
	var after int64
	if err := connection.QueryRow(ctx, `SELECT state_revision FROM application_state WHERE id='default'`).Scan(&after); err != nil || after != before+1 {
		t.Fatal("直接处置之后又重放整站快照", err)
	}
	if _, err := replica.GetPublicationContext(ctx, "", publication.Publication.ID); err == nil {
		t.Fatal("旧实例仍然公开已下架作品")
	}
	original, err := replica.ModerationCommandContext(ctx, actor, input.RequestKey)
	if err != nil || original.Work == nil || original.Work.Status != content.StatusDraft {
		t.Fatal("跨实例不能核对原下架结果", err)
	}
	if _, err := replica.AdminRestoreWorkContext(ctx, actor, work.Work.ID, community.WorkModerationInput{Note: "仅恢复原快照", RequestKey: "app-original-restore"}); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_app_moderation_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated moderation receipt failure'; END $$;CREATE TRIGGER reject_app_moderation_receipt BEFORE INSERT ON content_moderation_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_app_moderation_receipt()`); err != nil {
		t.Fatal(err)
	}
	input.RequestKey = "app-failed-takedown"
	if _, err := s.AdminTakeDownWorkContext(ctx, actor, work.Work.ID, input); err == nil {
		t.Fatal("原回执失败未传播")
	} else if business, ok := err.(*apperr.Error); !ok || business.Status != http.StatusServiceUnavailable || business.Code != 1503 {
		t.Fatal("事务失败没有返回真实503", err)
	}
	if _, err := replica.GetPublicationContext(ctx, "", publication.Publication.ID); err != nil {
		t.Fatal("事务失败留下部分下架", err)
	}
}

func TestPostgresModerationAccountDeletionClearsEditorPublicationAndPrivateReceipts(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, password := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	var work *WorkDetail
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		work, err = s.CreateWorkContext(mutation, identity.Actor{UserID: session.User.ID}, content.CreateWorkInput{Type: "book", Title: "注销清理原作品"}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	document, err := s.GetDocument(session.User.ID, work.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "deletion-original-text", Type: "text", Width: 300, Height: 100, Visible: true, Props: map[string]any{"text": "待注销作者正文", "fontFamily": "KaiTi"}}}
	if _, err := s.SaveDocument(session.User.ID, work.Work.ID, *document); err != nil {
		t.Fatal(err)
	}
	publication, err := s.PublishWorkContext(ctx, identity.Actor{UserID: session.User.ID}, work.Work.ID, community.PublicationOptions{RequestKey: "deletion-original-publish"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReviewPublicationContext(ctx, actor, publication.Review.ID, true, community.ReviewInput{Note: "注销前原审核", RequestKey: "deletion-original-review"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AdminTakeDownWorkContext(ctx, actor, work.Work.ID, community.WorkModerationInput{Reason: "注销前暂停公开", RequestKey: "deletion-original-moderation"}); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error {
		if _, err := s.RequestAccountDeletion(session.User.ID, AccountDeletionInput{Password: password, Reason: "隔离注销验证"}); err != nil {
			return err
		}
		s.mu.Lock()
		s.deletionRequests[session.User.ID].ScheduledAt = time.Now().Add(-time.Hour)
		s.markDirtyLocked()
		s.mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { s.processDueDeletions(); return nil }); err != nil {
		t.Fatal("注销被保留的原命令回执阻断", err)
	}
	for _, table := range []string{"editor_save_receipts", "editor_command_receipts", "publication_command_receipts", "content_moderation_command_receipts"} {
		var count int
		query := "SELECT count(*) FROM " + table
		if table == "content_moderation_command_receipts" {
			query += " WHERE $1=ANY(subject_ids)"
		} else {
			query += " WHERE work_id=$1"
		}
		id := work.Work.ID
		if table == "content_moderation_command_receipts" {
			id = session.User.ID
		}
		if err := connection.QueryRow(ctx, query, id).Scan(&count); err != nil || count != 0 {
			t.Fatal("注销留下原正文或个人处置回执", table, err)
		}
	}
}
