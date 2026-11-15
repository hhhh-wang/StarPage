package httpserver

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
)

func editorCommandHTTPAuthor(t *testing.T, fixture *cmsHTTPFixture, suffix string) app.AuthSession {
	t.Helper()
	return cmsHTTPData[app.AuthSession](t, fixture.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + suffix, Password: postgresHTTPSecret(t), Nickname: "直接保存路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
}

func editorCommandHTTPWork(t *testing.T, fixture *cmsHTTPFixture, author app.AuthSession) string {
	t.Helper()
	work := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, content.CreateWorkInput{Type: content.WorkTypeBook, Title: "直接保存事务星页", Ratio: "4:3"}, http.StatusCreated))
	return "/api/v1/works/" + work.Work.ID + "/editor"
}

func editorCommandHTTPRevision(t *testing.T, connection *pgx.Conn) int64 {
	t.Helper()
	var revision int64
	if err := connection.QueryRow(context.Background(), `SELECT state_revision FROM application_state`).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	return revision
}

func TestPostgresHTTPEditorCommandOnlyCommitsTargetAndReturnsOriginalReplay(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "2")
	path := editorCommandHTTPWork(t, fixture, author)
	input := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	input.Meta.Title = "HTTP 命令已保存的星页"
	input.Pages[0].Objects = append(input.Pages[0].Objects, editor.CanvasObject{ID: "direct-command-author-text", Type: "text", Width: 400, Height: 100, Visible: true, Props: map[string]any{"text": "保留作者正文 0123456789", "fontFamily": "KaiTi"}})
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_editor_unrelated_identity() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'editor command touched unrelated identity'; END $$; CREATE TRIGGER reject_editor_unrelated_identity BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION reject_editor_unrelated_identity()`); err != nil {
		t.Fatal(err)
	}
	before := editorCommandHTTPRevision(t, connection)
	result := cmsHTTPData[editor.SaveResult](t, fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusOK))
	if result.Revision != input.Revision+1 || editorCommandHTTPRevision(t, connection) != before+1 {
		t.Fatal("HTTP 直接保存在中间件再次重放了全站快照")
	}
	current := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	if current.Meta.Title != input.Meta.Title || current.Pages[0].Objects[len(current.Pages[0].Objects)-1].Props["fontFamily"] != "KaiTi" {
		t.Fatal("HTTP 保存后的查询丢失了原作者字体或真实内容")
	}
	current.Meta.Title = "HTTP 之后的另一保存"
	fixture.request(t, http.MethodPut, path, author.AccessToken, current, http.StatusOK)
	before = editorCommandHTTPRevision(t, connection)
	replay := cmsHTTPData[editor.SaveResult](t, fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusOK))
	if replay.Revision != result.Revision || !replay.UpdatedAt.Equal(result.UpdatedAt) || editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 原输入重放没有返回原回执或产生了额外快照提交")
	}
	input.Meta.Title = "未合并的旧输入"
	fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusConflict)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 保存冲突仍重放了整站快照")
	}
}

func editorCommandHTTPUpload(t *testing.T, fixture *cmsHTTPFixture, author app.AuthSession) *media.Asset {
	t.Helper()
	var body bytes.Buffer
	if err := png.Encode(&body, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	release, err := fixture.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := fixture.service.UploadAsset(author.User.ID, "命令保存素材.png", "image/png", body.Bytes())
	if err == nil {
		err = fixture.service.Persist(ctx)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	return asset
}

func TestPostgresHTTPEditorCommandPrivateMediaAndReferenceFailureAreAtomic(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "2")
	other := editorCommandHTTPAuthor(t, fixture, "3")
	path := editorCommandHTTPWork(t, fixture, author)
	ownAsset := editorCommandHTTPUpload(t, fixture, author)
	foreignAsset := editorCommandHTTPUpload(t, fixture, other)
	input := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	before := editorCommandHTTPRevision(t, connection)
	input.Pages[0].Background = foreignAsset.URL
	fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusForbidden)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 私有素材拒绝仍提交了候选或全站快照")
	}
	fixture.request(t, http.MethodGet, "/api/v1/media/assets/"+foreignAsset.ID+"/content", author.AccessToken, nil, http.StatusNotFound)
	input.Pages[0].Background = ownAsset.URL
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_editor_media_reference() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated editor media reference failure'; END $$; CREATE TRIGGER reject_editor_media_reference BEFORE INSERT ON media_access_references FOR EACH ROW EXECUTE FUNCTION reject_editor_media_reference()`); err != nil {
		t.Fatal(err)
	}
	fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusServiceUnavailable)
	actual := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	if actual.Revision != input.Revision || actual.Pages[0].Background == ownAsset.URL || editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 媒体引用失败泄露了部分文档或历史")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_editor_media_reference ON media_access_references`); err != nil {
		t.Fatal(err)
	}
	fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusOK)
	actual = cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	if actual.Revision != input.Revision+1 || actual.Pages[0].Background != ownAsset.URL {
		t.Fatal("HTTP 明确失败后不能显式重新保存")
	}
}

func TestPostgresHTTPEditorCommandCurrentMembershipAndRevokedSession(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "2")
	path := editorCommandHTTPWork(t, fixture, author)
	input := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	input.Meta.Title = "当前会员额度文档"
	for len(input.Pages) < 13 {
		input.Pages = append(input.Pages, editor.Page{Ratio: "4:3", Objects: []editor.CanvasObject{}})
	}
	fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusBadRequest)
	if _, err := connection.Exec(ctx, `INSERT INTO plans(id,name,level) VALUES('editor-command-current-plan','直接保存当前会员',3)`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO subscriptions(id,user_id,plan_id,status,starts_at,expires_at,is_current) VALUES('editor-command-current-subscription',$1,'editor-command-current-plan','active',clock_timestamp(),clock_timestamp()+interval '1 day',true)`, author.User.ID); err != nil {
		t.Fatal(err)
	}
	result := cmsHTTPData[editor.SaveResult](t, fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusOK))
	if result.Revision != input.Revision+1 {
		t.Fatal("HTTP 命令未读取当前 SQL 会员权益")
	}
	if _, err := connection.Exec(ctx, `UPDATE subscriptions SET status='expired' WHERE id='editor-command-current-subscription'`); err != nil {
		t.Fatal(err)
	}
	next := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	next.Meta.Title = "会员过期后的新输入"
	fixture.request(t, http.MethodPut, path, author.AccessToken, next, http.StatusBadRequest)
	replay := cmsHTTPData[editor.SaveResult](t, fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusOK))
	if replay.Revision != result.Revision || !replay.UpdatedAt.Equal(result.UpdatedAt) {
		t.Fatal("HTTP 权益变化后不能查询原成功回执")
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE user_id=$1 AND principal_kind='user'`, author.User.ID); err != nil {
		t.Fatal(err)
	}
	fixture.request(t, http.MethodPut, path, author.AccessToken, input, http.StatusUnauthorized)
}
