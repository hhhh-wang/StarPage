package httpserver

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresHTTPMediaAccessUploadApprovalPublicationAndUnpublish(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "2", Password: postgresHTTPSecret(t), Nickname: "媒体路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	other := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "3", Password: postgresHTTPSecret(t), Nickname: "另一媒体路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	var root identity.Actor
	for _, account := range first.service.AdminAccounts() {
		if account.Admin.Role == "super_admin" {
			root = identity.Actor{AdminID: account.Admin.ID, Role: account.Admin.Role}
			break
		}
	}
	bitmap := image.NewRGBA(image.Rect(0, 0, 16, 16))
	bitmap.Set(0, 0, color.RGBA{R: 200, A: 255})
	var imageBody bytes.Buffer
	if err := png.Encode(&imageBody, bitmap); err != nil {
		t.Fatal(err)
	}
	release, err := first.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := first.service.UploadAsset(author.User.ID, "隔离媒体.png", "image/png", imageBody.Bytes())
	if err == nil {
		err = first.service.Persist(ctx)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	publicPath := "/api/public/v1/assets/" + asset.ID + "/content"
	privatePath := "/api/v1/media/assets/" + asset.ID + "/content"
	first.request(t, http.MethodGet, publicPath, "", nil, http.StatusNotFound)
	first.request(t, http.MethodGet, privatePath, "", nil, http.StatusUnauthorized)
	first.request(t, http.MethodGet, privatePath, other.AccessToken, nil, http.StatusNotFound)
	response := first.request(t, http.MethodGet, privatePath, author.AccessToken, nil, http.StatusOK)
	if !bytes.Equal(response.Body.Bytes(), imageBody.Bytes()) || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("私有素材读取内容或缓存策略错误")
	}
	first.request(t, http.MethodHead, privatePath, author.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodGet, "/api/v1/media/assets/"+asset.ID+"/thumb", author.AccessToken, nil, http.StatusOK)
	var moderationID string
	for _, item := range first.service.ModerationItems("pending") {
		if item.AssetID == asset.ID {
			moderationID = item.ID
			break
		}
	}
	release, err = first.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = first.service.ApproveModeration(root, moderationID, app.ApproveModerationInput{Note: "隔离图片审核"})
	if err == nil {
		err = first.service.Persist(ctx)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	var assetStatus, accessStatus, moderationStatus, moderationReason string
	var reviewed bool
	if err := connection.QueryRow(ctx, `SELECT a.status,r.status,m.status,m.reason,m.reviewed_at IS NOT NULL
 FROM assets a JOIN media_access_resources r ON r.kind='asset' AND r.id=a.id
 JOIN asset_moderation_items m ON m.asset_id=a.id AND m.id=$2 WHERE a.id=$1`, asset.ID, moderationID).Scan(&assetStatus, &accessStatus, &moderationStatus, &moderationReason, &reviewed); err != nil || assetStatus != "ready" || accessStatus != "ready" || moderationStatus != "approved" || moderationReason != "隔离图片审核" || !reviewed {
		t.Fatal("素材审核没有提交真实ready状态、原审核说明和审核时间")
	}
	first.request(t, http.MethodGet, publicPath, "", nil, http.StatusNotFound)
	work := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, content.CreateWorkInput{Type: "book", Title: "公开媒体路由验证", Ratio: "4:3"}, http.StatusCreated))
	workPath := "/api/v1/works/" + work.Work.ID
	document := cmsHTTPData[editor.Document](t, first.request(t, http.MethodGet, workPath+"/editor", author.AccessToken, nil, http.StatusOK))
	document.Pages[0].Background = asset.URL
	first.request(t, http.MethodPut, workPath+"/editor", author.AccessToken, document, http.StatusOK)
	publication := cmsHTTPData[app.PublishResult](t, first.request(t, http.MethodPost, workPath+"/publish", author.AccessToken, nil, http.StatusAccepted))
	mutationContext, release, err := first.service.BeginStateMutationContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = first.service.ReviewPublicationContext(mutationContext, root, publication.Review.ID, true, app.ApproveReviewInput{Note: "隔离发布审核"})
	if err == nil {
		err = first.service.PersistStateMutation(mutationContext)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	replica.request(t, http.MethodGet, publicPath, "", nil, http.StatusOK)
	first.request(t, http.MethodPost, workPath+"/unpublish", author.AccessToken, nil, http.StatusOK)
	replica.request(t, http.MethodGet, publicPath, "", nil, http.StatusNotFound)
	replica.request(t, http.MethodGet, privatePath, author.AccessToken, nil, http.StatusOK)
	if _, err := connection.Exec(ctx, `ALTER TABLE media_access_resources RENAME TO media_access_unavailable`); err != nil {
		t.Fatal(err)
	}
	failed := replica.request(t, http.MethodGet, privatePath, author.AccessToken, nil, http.StatusServiceUnavailable)
	for _, fragment := range []string{"SELECT", "media_access_unavailable", "storage_key", "postgres"} {
		if strings.Contains(failed.Body.String(), fragment) {
			t.Fatal("媒体访问故障泄露内部存储信息")
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE media_access_unavailable RENAME TO media_access_resources`); err != nil {
		t.Fatal(err)
	}
	first.request(t, http.MethodPost, "/api/v1/auth/logout", author.AccessToken, nil, http.StatusOK)
	replica.request(t, http.MethodGet, privatePath, author.AccessToken, nil, http.StatusUnauthorized)
}
