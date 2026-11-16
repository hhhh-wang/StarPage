package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/video"
)

func TestPostgresHTTPCreativeCommandsCurrentSourceOriginalAndPrivateFiles(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "4")
	other := editorCommandHTTPAuthor(t, fixture, "5")
	nickname := "HTTP视频当前SQL作者"
	if _, err := connection.Exec(ctx, `UPDATE users SET nickname=$2 WHERE id=$1`, author.User.ID, nickname); err != nil {
		t.Fatal(err)
	}
	createVideo := map[string]any{"title": "HTTP专用原视频", "theme": "原故事与真实协议", "ratio": "9:16", "agreementAccepted": true, "requestKey": "http-creative-video-create"}
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	created := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/videos", author.AccessToken, createVideo, http.StatusCreated))
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if created.Video == nil || created.Video.AgreementAcceptedAt == nil || created.Video.Shots == nil || created.Work.OwnerName != nickname || created.Work.OwnerID != author.User.ID || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("HTTP专用视频没有原子提交真实作者/协议/空镜头")
	}
	coverURL, err := url.Parse(created.Work.CoverURL)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Base(coverURL.Path)
	coverID := strings.TrimSuffix(filename, ".svg")
	coverPath := "/api/v1/media/artworks/" + filename
	cover := fixture.request(t, http.MethodGet, coverPath, author.AccessToken, nil, http.StatusOK)
	digest := sha256.Sum256(cover.Body.Bytes())
	var owner, hash, status string
	var size int64
	if err := connection.QueryRow(ctx, `SELECT owner_id,sha256,status,size_bytes FROM generated_file_intents WHERE resource_id=$1 AND kind='artwork'`, coverID).Scan(&owner, &hash, &status, &size); err != nil || owner != author.User.ID || hash != hex.EncodeToString(digest[:]) || status != "committed" || size != int64(cover.Body.Len()) || !bytes.Contains(cover.Body.Bytes(), []byte(`<svg xmlns="http://www.w3.org/2000/svg"`)) || cover.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("HTTP视频封面不是实际受保护SVG或hash/归属不一致", err)
	}
	fixture.request(t, http.MethodGet, coverPath, other.AccessToken, nil, http.StatusNotFound)
	fixture.request(t, http.MethodGet, coverURL.Path, "", nil, http.StatusNotFound)
	videoPath := "/api/v1/works/" + created.Work.ID + "/video"
	shots := []video.Shot{{ID: "http-creative-first-shot", Title: "第一镜", Duration: 3.123456789, TransitionDuration: .8}, {ID: "http-creative-second-shot", Title: "第二镜", Duration: 4, TransitionDuration: .2}}
	patched := cmsHTTPData[video.Project](t, fixture.request(t, http.MethodPatch, videoPath, author.AccessToken, map[string]any{"script": "原HTTP脚本", "shots": shots, "requestKey": "http-creative-video-patch", "expectedUpdatedAt": created.Video.UpdatedAt}, http.StatusOK))
	if patched.Shots[0].Duration != shots[0].Duration || !patched.CreatedAt.Equal(created.Video.CreatedAt) || patched.AgreementVersion != created.Video.AgreementVersion {
		t.Fatal("HTTP视频保存丢失镜头精度或原协议时间")
	}
	wrong := patched.UpdatedAt.Add(time.Nanosecond)
	before := contentHTTPEvidence(t, connection)
	fixture.request(t, http.MethodPatch, videoPath, author.AccessToken, map[string]any{"requestKey": "http-creative-video-old-nano", "expectedUpdatedAt": wrong}, http.StatusConflict)
	if !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("旧纳秒版本冲突仍产生HTTP内容提交")
	}
	replayed := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/videos", author.AccessToken, createVideo, http.StatusCreated))
	if !reflect.DeepEqual(created, replayed) || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("HTTP原视频请求被当前项目替换或又生成文件")
	}
	original := cmsHTTPData[content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/v1/content-commands/http-creative-video-create", author.AccessToken, nil, http.StatusOK))
	if original.Video == nil || original.Video.Script != "" || original.Video.WorkID != created.Work.ID {
		t.Fatal("HTTP原回执没有保留创建时的项目")
	}
	themes := cmsHTTPData[[]cards.Theme](t, fixture.request(t, http.MethodGet, "/api/v1/catalog/card-themes", author.AccessToken, nil, http.StatusOK))
	if len(themes) == 0 {
		t.Fatal("没有当前可建卡组的主题")
	}
	set := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/cards", author.AccessToken, map[string]any{"themeId": themes[0].ID, "name": "HTTP原卡组", "cardCount": 6, "mode": "custom", "requestKey": "http-creative-set-create"}, http.StatusCreated))
	if set.CardSet == nil || len(set.CardSet.Cards) != 6 || set.Work.PageCount != 6 || set.CardSet.Cards[0].ImageURL != "" {
		t.Fatal("HTTP卡组没有完整原卡面或错误生成每卡图像")
	}
	setPath := "/api/v1/cards/" + set.Work.ID
	setChanged := cmsHTTPData[cards.Project](t, fixture.request(t, http.MethodPatch, setPath, author.AccessToken, map[string]any{"name": "HTTP套组已保存", "requestKey": "http-creative-set-patch", "expectedUpdatedAt": set.CardSet.Set.UpdatedAt}, http.StatusOK))
	if setChanged.Set.Name != "HTTP套组已保存" {
		t.Fatal("HTTP套组修改没有提交")
	}
	card := setChanged.Cards[0]
	changed := cmsHTTPData[cards.Card](t, fixture.request(t, http.MethodPatch, setPath+"/cards/"+card.ID, author.AccessToken, map[string]any{"name": "HTTP卡牌新名称", "skillName": "原字段技能", "requestKey": "http-creative-card-patch", "expectedUpdatedAt": card.UpdatedAt}, http.StatusOK))
	if changed.Name != "HTTP卡牌新名称" || changed.SkillName != "原字段技能" || !changed.CreatedAt.Equal(card.CreatedAt) || changed.ImageURL != "" {
		t.Fatal("HTTP卡面保存改写了原时间/空图或丢失字段")
	}
	addBody := map[string]any{"requestKey": "http-creative-card-add"}
	added := cmsHTTPData[cards.Card](t, fixture.request(t, http.MethodPost, setPath+"/cards", author.AccessToken, addBody, http.StatusCreated))
	if added.Index != 7 || added.ImageURL != "" {
		t.Fatal("HTTP新增卡牌没有真实空图卡面")
	}
	fixture.request(t, http.MethodDelete, setPath+"/cards/"+setChanged.Cards[1].ID, author.AccessToken, map[string]any{"requestKey": "http-creative-card-delete", "expectedUpdatedAt": setChanged.Cards[1].UpdatedAt}, http.StatusOK)
	current := cmsHTTPData[cards.Project](t, fixture.request(t, http.MethodGet, setPath, author.AccessToken, nil, http.StatusOK))
	if current.Set.CardCount != 6 || len(current.Cards) != 6 || current.Cards[0].ID != changed.ID {
		t.Fatal("HTTP删除返回成功但SQL卡组并未精确删除")
	}
	for index, card := range current.Cards {
		if card.Index != index+1 {
			t.Fatal("HTTP删除后卡牌序号不连续")
		}
	}
	before = contentHTTPEvidence(t, connection)
	addReplay := cmsHTTPData[cards.Card](t, fixture.request(t, http.MethodPost, setPath+"/cards", author.AccessToken, addBody, http.StatusCreated))
	if !reflect.DeepEqual(added, addReplay) || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("HTTP原新增请求重复添加卡牌或改写原卡面结果")
	}
	foreign := cmsHTTPData[*content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/v1/content-commands/http-creative-set-create", other.AccessToken, nil, http.StatusOK))
	if foreign != nil {
		t.Fatal("HTTP原卡组回执跨作者泄露")
	}
	replica := adminMFAHTTPReplica(t, cfg)
	actual := cmsHTTPData[cards.Project](t, replica.request(t, http.MethodGet, setPath, author.AccessToken, nil, http.StatusOK))
	if !reflect.DeepEqual(actual, current) {
		t.Fatal("另一HTTP实例读取了旧卡面缓存")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_creative_http_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated creative HTTP rollback'; END $$; CREATE TRIGGER fail_creative_http_receipt BEFORE INSERT ON content_command_receipts FOR EACH ROW EXECUTE FUNCTION fail_creative_http_receipt()`); err != nil {
		t.Fatal(err)
	}
	before = contentHTTPEvidence(t, connection)
	fixture.request(t, http.MethodDelete, setPath+"/cards/"+changed.ID, author.AccessToken, map[string]any{"requestKey": "http-creative-delete-failed"}, http.StatusServiceUnavailable)
	if !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("HTTP失败删除留下部分卡面、回执或额外aggregate提交")
	}
}

func TestPostgresHTTPCreativeGlobalThemeFilesHistoryAndPermissions(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	admins := configurationHTTPAdmins(t, fixture, "operator", "finance")
	author := editorCommandHTTPAuthor(t, fixture, "6")
	input := map[string]any{"id": "ignored-client-theme-id", "name": "HTTP平台原创主题", "prompt": "真实全局提示", "enabled": true, "requestKey": "http-creative-theme-create"}
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	theme := cmsHTTPData[cards.Theme](t, fixture.request(t, http.MethodPost, "/api/admin/v1/card-themes", admins["operator"].AccessToken, input, http.StatusOK))
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if theme.ID == "ignored-client-theme-id" || theme.Version != 1 || theme.CoverURL == "" || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("HTTP平台主题信任客户端身份或没有唯一真实事务")
	}
	location, err := url.Parse(theme.CoverURL)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Base(location.Path)
	id := strings.TrimSuffix(filename, ".svg")
	public := fixture.request(t, http.MethodGet, location.Path, "", nil, http.StatusOK)
	digest := sha256.Sum256(public.Body.Bytes())
	var ownerNull bool
	var owner, status, hash string
	var size int64
	if err := connection.QueryRow(ctx, `SELECT c.owner_id IS NULL,i.owner_id,i.status,i.sha256,i.size_bytes FROM content_command_receipts c JOIN generated_file_intents i ON i.resource_id=$2 WHERE c.request_key=$1`, "http-creative-theme-create", id).Scan(&ownerNull, &owner, &status, &hash, &size); err != nil || !ownerNull || owner != "" || status != "committed" || hash != hex.EncodeToString(digest[:]) || size != int64(public.Body.Len()) || !bytes.Contains(public.Body.Bytes(), []byte(`<svg xmlns="http://www.w3.org/2000/svg"`)) {
		t.Fatal("HTTP全局主题文件、hash或NULL用户归属不准确", err)
	}
	pending := editorCommandHTTPUpload(t, fixture, author)
	before := contentHTTPEvidence(t, connection)
	fixture.request(t, http.MethodPost, "/api/admin/v1/card-themes", admins["operator"].AccessToken, map[string]any{"name": "待审素材主题", "prompt": "不能绕审核", "coverUrl": pending.URL, "enabled": true, "requestKey": "http-creative-pending-cover"}, http.StatusConflict)
	if !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("主题维护把上传待审素材直接设为公开")
	}
	fixture.request(t, http.MethodPost, "/api/admin/v1/card-themes", admins["finance"].AccessToken, input, http.StatusForbidden)
	updated := cmsHTTPData[cards.Theme](t, fixture.request(t, http.MethodPatch, "/api/admin/v1/card-themes/"+theme.ID, admins["operator"].AccessToken, map[string]any{"name": theme.Name, "prompt": theme.Prompt, "coverUrl": theme.CoverURL, "enabled": false, "expectedUpdatedAt": theme.UpdatedAt, "requestKey": "http-creative-theme-disable"}, http.StatusOK))
	if updated.Version != 2 || !updated.CreatedAt.Equal(theme.CreatedAt) {
		t.Fatal("HTTP主题停用没有保留原创建时间和版本")
	}
	fixture.request(t, http.MethodGet, location.Path, "", nil, http.StatusNotFound)
	fixture.request(t, http.MethodGet, "/api/admin/v1/media/artworks/"+filename, admins["operator"].AccessToken, nil, http.StatusOK)
	versions := cmsHTTPData[[]cards.ThemeVersion](t, fixture.request(t, http.MethodGet, "/api/admin/v1/card-themes/"+theme.ID+"/versions", admins["operator"].AccessToken, nil, http.StatusOK))
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].Snapshot.CoverURL != theme.CoverURL {
		t.Fatal("HTTP主题原历史不完整")
	}
	fixture.request(t, http.MethodDelete, "/api/admin/v1/card-themes/"+theme.ID, admins["operator"].AccessToken, map[string]any{"requestKey": "http-creative-theme-delete", "expectedUpdatedAt": updated.UpdatedAt}, http.StatusOK)
	var history int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM card_theme_versions WHERE theme_id=$1`, theme.ID).Scan(&history); err != nil || history != 2 {
		t.Fatal("HTTP删除主题清掉了不可变历史", err)
	}
	before = contentHTTPEvidence(t, connection)
	original := cmsHTTPData[content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/admin/v1/content-commands/http-creative-theme-create", admins["operator"].AccessToken, nil, http.StatusOK))
	if original.ThemeID != theme.ID || original.CardTheme == nil || !original.CardTheme.Enabled || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("原主题回执无法只读恢复创建结果")
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='auditor' WHERE id=$1`, admins["operator"].Admin.ID); err != nil {
		t.Fatal(err)
	}
	fixture.request(t, http.MethodGet, "/api/admin/v1/content-commands/http-creative-theme-create", admins["operator"].AccessToken, nil, http.StatusUnauthorized)
}
