package httpserver

import (
	"context"
	"net/http"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/editor"
)

func TestPostgresHTTPPublicationCommandsReplayCurrentReviewAndWithdrawal(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	author := editorCommandHTTPAuthor(t, fixture, "2")
	path := editorCommandHTTPWork(t, fixture, author)
	workPath := path[:len(path)-len("/editor")]
	document := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	options := community.PublicationOptions{RequestKey: "http-original-publication", ExpectedRevision: &document.Revision}
	before := editorCommandHTTPRevision(t, connection)
	publication := cmsHTTPData[app.PublishResult](t, fixture.request(t, http.MethodPost, workPath+"/publish", author.AccessToken, options, http.StatusAccepted))
	if editorCommandHTTPRevision(t, connection) != before+1 {
		t.Fatal("发布HTTP中间件重复提交整站快照")
	}
	before = editorCommandHTTPRevision(t, connection)
	replay := cmsHTTPData[app.PublishResult](t, fixture.request(t, http.MethodPost, workPath+"/publish", author.AccessToken, options, http.StatusAccepted))
	if replay.Publication.ID != publication.Publication.ID || editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("原发布请求重复冻结、通知或审计")
	}
	original := cmsHTTPData[community.PublicationCommandResult](t, fixture.request(t, http.MethodGet, workPath+"/publication-commands/"+options.RequestKey, author.AccessToken, nil, http.StatusOK))
	if original.Publication.ID != publication.Publication.ID || original.Operation != "publish" {
		t.Fatal("原发布查询不准确")
	}
	sessions := configurationHTTPAdmins(t, fixture, "reviewer")
	input := community.ReviewInput{Note: "核对HTTP冻结快照", PublicationID: publication.Publication.ID, RequestKey: "http-original-review"}
	fixture.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", sessions["reviewer"].AccessToken, input, http.StatusOK)
	before = editorCommandHTTPRevision(t, connection)
	fixture.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", sessions["reviewer"].AccessToken, input, http.StatusOK)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("原审核请求重复写入通知/审计")
	}
	fixture.request(t, http.MethodGet, "/api/public/v1/community/publications/"+publication.Publication.ID, "", nil, http.StatusOK)
	fixture.request(t, http.MethodPost, workPath+"/unpublish", author.AccessToken, community.PublicationOptions{RequestKey: "http-original-withdraw"}, http.StatusOK)
	fixture.request(t, http.MethodGet, "/api/public/v1/community/publications/"+publication.Publication.ID, "", nil, http.StatusNotFound)
	fixture.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", sessions["reviewer"].AccessToken, community.ReviewInput{Note: "迟到批准"}, http.StatusConflict)
	if _, err := connection.Exec(context.Background(), `CREATE FUNCTION reject_http_publication_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated publication receipt failure';END $$;CREATE TRIGGER reject_http_publication_receipt BEFORE INSERT ON publication_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_http_publication_receipt()`); err != nil {
		t.Fatal(err)
	}
	before = editorCommandHTTPRevision(t, connection)
	fixture.request(t, http.MethodPost, workPath+"/publish", author.AccessToken, community.PublicationOptions{RequestKey: "failed-original-http-publication"}, http.StatusServiceUnavailable)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("发布回执失败仍提交部分状态")
	}
}
