package app

import (
	"context"
	"testing"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/video"
)

func TestPostgresCreativeReadsCommittedVideoAndCardsWithoutMixingReplicaCache(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	var videoWork, cardWork *WorkDetail
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		var err error
		videoWork, err = s.CreateVideoProjectContext(ctx, identity.Actor{UserID: session.User.ID}, video.CreateProjectInput{Title: "事务视频", Theme: "记录花园里的四季", Ratio: "16:9", AgreementAccepted: true}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	themes, err := s.CardThemesContext(ctx)
	if err != nil || len(themes) == 0 {
		t.Fatal("主题关系仓储未初始化", err)
	}
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		var err error
		cardWork, err = s.CreateCardSetContext(ctx, identity.Actor{UserID: session.User.ID}, cards.CreateSetInput{ThemeID: themes[0].ID, Name: "事务卡牌", CardCount: 6, Mode: "preset"}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, s.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	script := "关系仓储中的新视频脚本"
	shots := []video.Shot{{ID: "app-creative-first", Index: 1, Title: "春天", Duration: 3.123456789, Transition: "fade", TransitionDuration: 0.8}, {ID: "app-creative-second", Index: 2, Title: "秋天", Duration: 4.5, Transition: "none", TransitionDuration: 0.2}}
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		_, err := s.PatchVideoProjectContext(ctx, identity.Actor{UserID: session.User.ID}, videoWork.Work.ID, video.PatchProjectInput{Script: &script, Shots: &shots}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	cardID := cardWork.CardSet.Cards[0].ID
	cardName := "关系仓储中的新卡名"
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		_, err := s.PatchCardContext(ctx, identity.Actor{UserID: session.User.ID}, cardWork.Work.ID, cardID, cards.PatchCardInput{Name: &cardName}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	replica.mu.Lock()
	replica.videos[videoWork.Work.ID].Script = "旧实例污染的视频正文"
	replica.cardsByID[cardID].Name = "旧实例污染的卡面"
	replica.mu.Unlock()
	videoDetail, err := replica.GetWorkContext(ctx, session.User.ID, videoWork.Work.ID)
	if err != nil || videoDetail.Video == nil || videoDetail.Video.Script != script || len(videoDetail.Video.Shots) != 2 || videoDetail.Video.Shots[0].Duration != shots[0].Duration {
		t.Fatal("作品详情把 SQL 资料与旧视频缓存混用", err)
	}
	cardDetail, err := replica.GetWorkContext(ctx, session.User.ID, cardWork.Work.ID)
	if err != nil || cardDetail.CardSet == nil || cardDetail.CardSet.Cards[0].Name != cardName {
		t.Fatal("作品详情把 SQL 资料与旧卡面缓存混用", err)
	}
	if project, err := replica.GetCardSetContext(ctx, session.User.ID, cardWork.Work.ID); err != nil || project.Cards[0].Name != cardName {
		t.Fatal("卡牌专用读取未使用同一已提交来源", err)
	}
	var publication *PublishResult
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		var err error
		publication, err = s.PublishWorkContext(ctx, identity.Actor{UserID: session.User.ID}, cardWork.Work.ID, community.PublicationOptions{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		_, err := s.ReviewPublicationContext(ctx, identityRepositorySuperActor(t, s), publication.Review.ID, true, ApproveReviewInput{Note: "卡牌原快照审核验证"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	public, err := replica.GetPublicationContext(ctx, "", publication.Publication.ID)
	if err != nil || public.Publication.Kind != "card" {
		t.Fatal("新卡牌发布快照未从已提交仓储读取", err)
	}
	for _, page := range public.Publication.Pages {
		for _, object := range page.Objects {
			if object.Type == "text" && object.Props["fontFamily"] != "Microsoft YaHei" {
				t.Fatal("新建卡牌快照未使用平台默认微软雅黑")
			}
		}
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_app_creative_card() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated creative commit failure'; END $$;CREATE TRIGGER fail_app_creative_card BEFORE UPDATE ON cards FOR EACH ROW EXECUTE FUNCTION fail_app_creative_card()`); err != nil {
		t.Fatal(err)
	}
	unconfirmed := "不会先确认的卡名"
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		_, err := s.PatchCardContext(ctx, identity.Actor{UserID: session.User.ID}, cardWork.Work.ID, cardID, cards.PatchCardInput{Name: &unconfirmed}, "")
		return err
	}); err == nil {
		t.Fatal("创作提交故障未传播")
	}
	if project, err := replica.GetCardSetContext(ctx, session.User.ID, cardWork.Work.ID); err != nil || project.Cards[0].Name != cardName {
		t.Fatal("提交失败仍确认了候选卡面", err)
	}
}
