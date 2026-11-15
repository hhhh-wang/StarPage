package httpserver

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/video"
)

func TestPostgresHTTPCreativeOwnedReadsMutationRollbackAndUnavailableStorage(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "4", Password: postgresHTTPSecret(t), Nickname: "创作路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	other := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "5", Password: postgresHTTPSecret(t), Nickname: "另一创作路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	videoWork := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/videos", author.AccessToken, video.CreateProjectInput{Title: "真实路由视频", Theme: "花园中的四季", Ratio: "16:9", AgreementAccepted: true}, http.StatusCreated))
	themes := cmsHTTPData[[]cards.Theme](t, first.request(t, http.MethodGet, "/api/v1/catalog/card-themes", author.AccessToken, nil, http.StatusOK))
	if len(themes) == 0 {
		t.Fatal("真实目录没有返回已提交主题")
	}
	cardWork := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/cards", author.AccessToken, cards.CreateSetInput{ThemeID: themes[0].ID, Name: "真实路由卡牌", CardCount: 6, Mode: "preset"}, http.StatusCreated))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	videoPath := "/api/v1/works/" + videoWork.Work.ID + "/video"
	cardPath := "/api/v1/cards/" + cardWork.Work.ID
	first.request(t, http.MethodGet, videoPath, other.AccessToken, nil, http.StatusForbidden)
	first.request(t, http.MethodGet, cardPath, other.AccessToken, nil, http.StatusForbidden)
	script := "完整真实路由脚本"
	first.request(t, http.MethodPatch, videoPath, author.AccessToken, video.PatchProjectInput{Script: &script}, http.StatusOK)
	project := cmsHTTPData[video.Project](t, replica.request(t, http.MethodGet, videoPath, author.AccessToken, nil, http.StatusOK))
	if project.Script != script {
		t.Fatal("旧实例视频路由未返回已提交正文")
	}
	cardID := cardWork.CardSet.Cards[0].ID
	cardName := "已提交的真实卡名"
	first.request(t, http.MethodPatch, cardPath+"/cards/"+cardID, author.AccessToken, cards.PatchCardInput{Name: &cardName}, http.StatusOK)
	cardProject := cmsHTTPData[cards.Project](t, replica.request(t, http.MethodGet, cardPath, author.AccessToken, nil, http.StatusOK))
	if cardProject.Cards[0].Name != cardName {
		t.Fatal("旧实例卡牌路由未返回已提交卡面")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_http_creative_card() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated HTTP creative failure'; END $$;CREATE TRIGGER fail_http_creative_card BEFORE UPDATE ON cards FOR EACH ROW EXECUTE FUNCTION fail_http_creative_card()`); err != nil {
		t.Fatal(err)
	}
	failedName := "失败候选卡名"
	first.request(t, http.MethodPatch, cardPath+"/cards/"+cardID, author.AccessToken, cards.PatchCardInput{Name: &failedName}, http.StatusServiceUnavailable)
	cardProject = cmsHTTPData[cards.Project](t, replica.request(t, http.MethodGet, cardPath, author.AccessToken, nil, http.StatusOK))
	if cardProject.Cards[0].Name != cardName {
		t.Fatal("写入 503 后公开确认了未提交卡面")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_http_creative_card ON cards;ALTER TABLE video_projects RENAME TO video_projects_unavailable`); err != nil {
		t.Fatal(err)
	}
	failed := replica.request(t, http.MethodGet, videoPath, author.AccessToken, nil, http.StatusServiceUnavailable)
	for _, fragment := range []string{"SELECT", "video_projects_unavailable", "postgres", "password"} {
		if strings.Contains(failed.Body.String(), fragment) {
			t.Fatal("创作读取故障泄露了存储内部信息")
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE video_projects_unavailable RENAME TO video_projects`); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, videoPath, author.AccessToken, nil, http.StatusOK)
}
