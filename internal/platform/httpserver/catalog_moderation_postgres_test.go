package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
)

func TestPostgresHTTPCatalogModerationCurrentReadsAndFailures(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	admins := configurationHTTPAdmins(t, first, "operator", "reviewer", "finance")
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "4", Password: postgresHTTPSecret(t), Nickname: "目录审核作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	tag := cmsHTTPData[admin.TagDefinition](t, first.request(t, http.MethodPost, "/api/admin/v1/tags", admins["operator"].AccessToken, app.AdminTagInput{Name: "HTTP 目录标签", Category: "隔离分类", Color: "#2D6A4F", Enabled: true, Sort: 2}, http.StatusOK))
	work := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, content.CreateWorkInput{Type: "book", Title: "目录建议星页", Ratio: "4:3", Tags: []string{tag.Name}}, http.StatusCreated))
	publication := cmsHTTPData[app.PublishResult](t, first.request(t, http.MethodPost, "/api/v1/works/"+work.Work.ID+"/publish", author.AccessToken, nil, http.StatusAccepted))
	first.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", admins["reviewer"].AccessToken, app.ApproveReviewInput{Note: "隔离目录建议审核"}, http.StatusOK)
	response := replica.request(t, http.MethodGet, "/api/admin/v1/tags", admins["operator"].AccessToken, nil, http.StatusOK)
	tags := cmsHTTPData[[]admin.TagDefinition](t, response)
	found := false
	for _, row := range tags {
		found = found || row.ID == tag.ID && row.UsageCount == 1
	}
	if !found || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("标签目录没有读取当前真实引用或禁止缓存")
	}
	suggestedPath := "/api/admin/v1/tags/" + tag.ID + "/suggested-works"
	works := cmsHTTPData[[]content.Work](t, replica.request(t, http.MethodGet, suggestedPath, admins["operator"].AccessToken, nil, http.StatusOK))
	if len(works) != 1 || works[0].ID != work.Work.ID || works[0].Status != "published" {
		t.Fatal("标签推荐没有当前可读作品")
	}
	first.request(t, http.MethodPost, "/api/v1/works/"+work.Work.ID+"/unpublish", author.AccessToken, nil, http.StatusOK)
	if works := cmsHTTPData[[]content.Work](t, replica.request(t, http.MethodGet, suggestedPath, admins["operator"].AccessToken, nil, http.StatusOK)); len(works) != 0 {
		t.Fatal("下架作品仍在标签推荐中")
	}
	var imageBody bytes.Buffer
	if err := png.Encode(&imageBody, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	release, err := first.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := first.service.UploadAsset(author.User.ID, "隔离审核图片.png", "image/png", imageBody.Bytes())
	if err == nil {
		err = first.service.Persist(ctx)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	response = replica.request(t, http.MethodGet, "/api/admin/v1/moderation?status=pending", admins["reviewer"].AccessToken, nil, http.StatusOK)
	items := cmsHTTPData[[]admin.ModerationItem](t, response)
	var itemID string
	for _, item := range items {
		if item.AssetID == asset.ID && item.OwnerID == author.User.ID {
			itemID = item.ID
		}
	}
	if itemID == "" || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("审核目录没有读到另一实例新增的真实素材")
	}
	approved := cmsHTTPData[admin.ModerationItem](t, first.request(t, http.MethodPost, "/api/admin/v1/moderation/"+itemID+"/approve", admins["reviewer"].AccessToken, app.ApproveModerationInput{Note: "隔离素材真实审核"}, http.StatusOK))
	items = cmsHTTPData[[]admin.ModerationItem](t, replica.request(t, http.MethodGet, "/api/admin/v1/moderation?status=approved", admins["reviewer"].AccessToken, nil, http.StatusOK))
	found = false
	for _, item := range items {
		found = found || item.ID == itemID && item.ReviewedAt != nil && item.ReviewedAt.Equal(*approved.ReviewedAt)
	}
	if !found {
		t.Fatal("审核结果或原审核时间没有提交到关系表")
	}
	for _, path := range []string{"/api/admin/v1/tags", suggestedPath, "/api/admin/v1/moderation"} {
		replica.request(t, http.MethodGet, path, admins["finance"].AccessToken, nil, http.StatusForbidden)
		replica.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusUnauthorized)
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE admin_tags RENAME TO catalog_http_tags_unavailable`); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/admin/v1/tags", suggestedPath} {
		failed := replica.request(t, http.MethodGet, path, admins["operator"].AccessToken, nil, http.StatusServiceUnavailable)
		var envelope struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code != 1507 || strings.Contains(failed.Body.String(), "catalog_http_tags_unavailable") {
			t.Fatal("标签查询错误回退旧缓存或暴露内部实现", path, err)
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE catalog_http_tags_unavailable RENAME TO admin_tags; ALTER TABLE asset_moderation_items RENAME TO catalog_http_moderation_unavailable`); err != nil {
		t.Fatal(err)
	}
	failed := replica.request(t, http.MethodGet, "/api/admin/v1/moderation", admins["reviewer"].AccessToken, nil, http.StatusServiceUnavailable)
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code != 1507 {
		t.Fatal("审核查询没有传播真实数据读取失败", err)
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE catalog_http_moderation_unavailable RENAME TO asset_moderation_items`); err != nil {
		t.Fatal(err)
	}
}
