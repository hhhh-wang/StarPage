package httpserver

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresHTTPCommunityPublishReviewInteractionsAndFailedRead(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "7", Password: postgresHTTPSecret(t), Nickname: "社区路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	viewer := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "8", Password: postgresHTTPSecret(t), Nickname: "社区路由读者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	work := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, content.CreateWorkInput{Type: "book", Title: "社区真实路由星页", Ratio: "4:3"}, http.StatusCreated)).Work
	path := "/api/v1/works/" + work.ID
	document := cmsHTTPData[editor.Document](t, first.request(t, http.MethodGet, path+"/editor", author.AccessToken, nil, http.StatusOK))
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "http-community-text", Type: "text", Width: 400, Height: 100, Visible: true, Props: map[string]any{"text": "原公开正文 0123456789", "fontFamily": "KaiTi"}}}
	first.request(t, http.MethodPut, path+"/editor", author.AccessToken, document, http.StatusOK)
	publication := cmsHTTPData[app.PublishResult](t, first.request(t, http.MethodPost, path+"/publish", author.AccessToken, nil, http.StatusAccepted))
	publicPath := "/api/public/v1/community/publications/" + publication.Publication.ID
	first.request(t, http.MethodGet, publicPath, "", nil, http.StatusNotFound)
	first.request(t, http.MethodGet, "/api/admin/v1/publications/"+publication.Publication.ID, author.AccessToken, nil, http.StatusUnauthorized)
	var root identity.Actor
	for _, value := range first.service.AdminAccounts() {
		if value.Admin.Role == "super_admin" {
			root = identity.Actor{AdminID: value.Admin.ID, Role: value.Admin.Role}
			break
		}
	}
	password := postgresHTTPSecret(t)
	release, err := first.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	account, err := first.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "http-community-operator", DisplayName: "隔离社区运营员", Role: "operator", Password: password, Reason: "真实社区路由验证"})
	if err == nil {
		err = first.service.Persist(ctx)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	operator := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password}, http.StatusOK))
	first.request(t, http.MethodGet, "/api/admin/v1/publications/"+publication.Publication.ID, operator.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", operator.AccessToken, app.ApproveReviewInput{Note: "运营员不能审批"}, http.StatusForbidden)
	release, err = first.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reviewerAccount, err := first.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "http-community-reviewer", DisplayName: "隔离社区审核员", Role: "reviewer", Password: password, Reason: "真实社区审批验证"})
	if err == nil {
		err = first.service.Persist(ctx)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	reviewer := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: reviewerAccount.Username, Password: password}, http.StatusOK))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	first.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", reviewer.AccessToken, app.ApproveReviewInput{Note: "原快照审核通过"}, http.StatusOK)
	detail := cmsHTTPData[app.PublicationDetail](t, replica.request(t, http.MethodGet, publicPath, viewer.AccessToken, nil, http.StatusOK))
	if detail.Publication.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || detail.Publication.Pages[0].Objects[0].Props["text"] != "原公开正文 0123456789" {
		t.Fatal("真实公共路由未读取原文档和作者字体")
	}
	list := cmsHTTPData[app.PublicationList](t, replica.request(t, http.MethodGet, "/api/public/v1/community/publications?q=社区真实路由&page=999999999&pageSize=1", "", nil, http.StatusOK))
	if list.Total != 1 || list.Page != 1 || list.Items[0].ID != publication.Publication.ID {
		t.Fatal("真实列表总数、检索或末页处理错误", list)
	}
	interaction := "/api/v1/community/publications/" + publication.Publication.ID
	replica.request(t, http.MethodPost, interaction+"/like", viewer.AccessToken, nil, http.StatusOK)
	replica.request(t, http.MethodPost, interaction+"/favorite", viewer.AccessToken, nil, http.StatusOK)
	replica.request(t, http.MethodPost, interaction+"/comments", viewer.AccessToken, app.CommentInput{Content: "原文和字体清晰可读"}, http.StatusCreated)
	progressPath := "/api/v1/me/reading-progress/" + publication.Publication.ID
	replica.request(t, http.MethodPut, progressPath, viewer.AccessToken, map[string]any{"pageId": detail.Publication.Pages[0].ID, "pageIndex": 0}, http.StatusOK)
	current := cmsHTTPData[app.PublicationDetail](t, first.request(t, http.MethodGet, publicPath, viewer.AccessToken, nil, http.StatusOK))
	if !current.Liked || !current.Favorited || current.Publication.LikeCount != 1 || len(current.Comments) != 1 {
		t.Fatal("真实公共详情未恢复其他实例的互动")
	}
	first.request(t, http.MethodGet, progressPath, author.AccessToken, nil, http.StatusNotFound)
	first.request(t, http.MethodGet, progressPath, viewer.AccessToken, nil, http.StatusOK)
	if _, err := connection.Exec(ctx, `ALTER TABLE publications RENAME TO publications_unavailable`); err != nil {
		t.Fatal(err)
	}
	failed := first.request(t, http.MethodGet, "/api/public/v1/community/publications", "", nil, http.StatusServiceUnavailable)
	for _, fragment := range []string{"SELECT", "publications_unavailable", "postgres", "password"} {
		if strings.Contains(failed.Body.String(), fragment) {
			t.Fatal("读取失败泄露了内部存储信息")
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE publications_unavailable RENAME TO publications`); err != nil {
		t.Fatal(err)
	}
	first.request(t, http.MethodPost, path+"/unpublish", author.AccessToken, nil, http.StatusOK)
	replica.request(t, http.MethodGet, publicPath, "", nil, http.StatusNotFound)
	replica.request(t, http.MethodPost, publicPath+"/view", "", nil, http.StatusNotFound)
	if favorites := cmsHTTPData[[]community.PublicationCard](t, replica.request(t, http.MethodGet, "/api/v1/community/favorites", viewer.AccessToken, nil, http.StatusOK)); len(favorites) != 0 {
		t.Fatal("收藏仍公开已下架内容")
	}
}
