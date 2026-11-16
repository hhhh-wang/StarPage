package app

import (
	"context"
	"testing"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresCommunityPublishReviewReadAndDraftRemainIndependent(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	var work *WorkDetail
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		work, err = s.CreateWorkContext(mutation, identity.Actor{UserID: session.User.ID}, content.CreateWorkInput{Type: "book", Title: "关系仓储公开阅读", Ratio: "4:3"}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	document, err := s.GetDocument(session.User.ID, work.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "community-source-text", Type: "text", Width: 400, Height: 100, Visible: true, Props: map[string]any{"text": "第一版正文 0123456789", "fontFamily": "KaiTi"}}}
	if _, err := s.SaveDocument(session.User.ID, work.Work.ID, *document); err != nil {
		t.Fatal(err)
	}
	var publication *PublishResult
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		var err error
		publication, err = s.PublishWorkContext(ctx, identity.Actor{UserID: session.User.ID}, work.Work.ID, community.PublicationOptions{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, s.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if _, err := replica.GetPublicationContext(ctx, "", publication.Publication.ID); err == nil {
		t.Fatal("待审内容提前公开")
	}
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		_, err := s.ReviewPublicationContext(ctx, actor, publication.Review.ID, true, ApproveReviewInput{Note: "隔离审核验证"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if replica.publications[publication.Publication.ID].Status != "pending" {
		t.Fatal("夹具没有保留审批前的旧实例缓存")
	}
	public, err := replica.GetPublicationContext(ctx, "", publication.Publication.ID)
	if err != nil || public.Publication.Status != "published" || public.Publication.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("旧实例没有读取已批准的原文档和字体", err)
	}
	next, err := s.GetDocument(session.User.ID, work.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	next.Pages[0].Objects[0].Props["text"] = "后续草稿正文"
	if _, err := s.SaveDocument(session.User.ID, work.Work.ID, *next); err != nil {
		t.Fatal(err)
	}
	public, err = replica.GetPublicationContext(ctx, session.User.ID, publication.Publication.ID)
	if err != nil || public.Publication.Pages[0].Objects[0].Props["text"] != "第一版正文 0123456789" {
		t.Fatal("公开阅读跟随草稿发生变化", err)
	}
	if err := s.runStateStep(ctx, func() error {
		if _, err := s.ToggleFavorite(session.User.ID, publication.Publication.ID); err != nil {
			return err
		}
		if _, err := s.AddComment(session.User.ID, publication.Publication.ID, CommentInput{Content: "保留作者的原文和字体"}); err != nil {
			return err
		}
		_, err := s.SaveReadingProgress(session.User.ID, publication.Publication.ID, public.Publication.Pages[0].ID, 0)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if favorites, err := replica.FavoritePublicationsContext(ctx, session.User.ID); err != nil || len(favorites) != 1 || favorites[0].ID != publication.Publication.ID {
		t.Fatal("收藏未从另一实例恢复", favorites, err)
	}
	if progress, err := replica.ReadingProgressContext(ctx, session.User.ID, publication.Publication.ID); err != nil || progress.PageID != public.Publication.Pages[0].ID {
		t.Fatal("阅读位置未从另一实例恢复", progress, err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_publication_count() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated publication counter failure'; END $$;CREATE TRIGGER fail_publication_count BEFORE UPDATE ON publications FOR EACH ROW EXECUTE FUNCTION fail_publication_count()`); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.ToggleLike(session.User.ID, publication.Publication.ID); return err }); err == nil {
		t.Fatal("互动提交故障未传播")
	}
	public, err = replica.GetPublicationContext(ctx, session.User.ID, publication.Publication.ID)
	if err != nil || public.Liked || public.Publication.LikeCount != 0 {
		t.Fatal("发布计数回滚但互动已经被确认", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_publication_count ON publications`); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.ToggleLike(session.User.ID, publication.Publication.ID); return err }); err != nil {
		t.Fatal(err)
	}
	public, err = replica.GetPublicationContext(ctx, session.User.ID, publication.Publication.ID)
	if err != nil || !public.Liked || public.Publication.LikeCount != 1 || len(public.Comments) != 1 {
		t.Fatal("恢复后的互动没有单次提交", public, err)
	}
	if err := s.runStateStep(ctx, func() error { return s.RecordView(publication.Publication.ID) }); err != nil {
		t.Fatal(err)
	}
	public, err = replica.GetPublicationContext(ctx, "", publication.Publication.ID)
	if err != nil || public.Publication.ViewCount != 1 {
		t.Fatal("阅读计数没有持久化", err)
	}
	if err := s.UnpublishWork(session.User.ID, work.Work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := replica.GetPublicationContext(ctx, "", publication.Publication.ID); err == nil {
		t.Fatal("已下架内容继续公开")
	}
	if _, err := replica.ListPublicationsContext(ctx, "", community.PublicationFilter{Query: "关系仓储公开阅读"}); err != nil {
		t.Fatal("下架后公开查询失效", err)
	}
}
