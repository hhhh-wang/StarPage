package httpserver

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
)

func TestPostgresHTTPModerationCommandsSingleCommitReplayCurrentRightsAndBatchFailure(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "4")
	path := editorCommandHTTPWork(t, fixture, author)
	workPath := path[:len(path)-len("/editor")]
	workID := workPath[strings.LastIndex(workPath, "/")+1:]
	publication := cmsHTTPData[app.PublishResult](t, fixture.request(t, http.MethodPost, workPath+"/publish", author.AccessToken, community.PublicationOptions{RequestKey: "http-moderation-publish"}, http.StatusAccepted))
	admins := configurationHTTPAdmins(t, fixture, "reviewer", "operator", "finance")
	reviewer := admins["reviewer"].AccessToken
	fixture.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", reviewer, community.ReviewInput{Note: "原公开内容审核"}, http.StatusOK)
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	adminPath := "/api/admin/v1/works/" + workID
	input := community.WorkModerationInput{Reason: "核对后暂时下架", RequestKey: "http-original-takedown", PublicationID: publication.Publication.ID}
	before := editorCommandHTTPRevision(t, connection)
	work := cmsHTTPData[content.Work](t, fixture.request(t, http.MethodPost, adminPath+"/takedown", reviewer, input, http.StatusOK))
	if work.Status != content.StatusDraft || editorCommandHTTPRevision(t, connection) != before+1 {
		t.Fatal("HTTP处置中间件没有保持单次事务提交")
	}
	before = editorCommandHTTPRevision(t, connection)
	replica.request(t, http.MethodPost, adminPath+"/takedown", reviewer, input, http.StatusOK)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("跨实例原请求重放重复下架")
	}
	resultPath := "/api/admin/v1/moderation-commands/" + input.RequestKey
	response := replica.request(t, http.MethodGet, resultPath, reviewer, nil, http.StatusOK)
	original := cmsHTTPData[community.ModerationCommandResult](t, response)
	if original.Work.ID != workID || original.Work.Status != content.StatusDraft || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("HTTP原操作查询或禁止缓存不准确")
	}
	replica.request(t, http.MethodGet, resultPath, author.AccessToken, nil, http.StatusUnauthorized)
	replica.request(t, http.MethodGet, resultPath, admins["finance"].AccessToken, nil, http.StatusForbidden)
	other := cmsHTTPData[*community.ModerationCommandResult](t, replica.request(t, http.MethodGet, resultPath, admins["operator"].AccessToken, nil, http.StatusOK))
	if other != nil {
		t.Fatal("其他管理员读取了本人的原处置结果")
	}
	fixture.request(t, http.MethodPost, adminPath+"/restore", reviewer, community.WorkModerationInput{Note: "只恢复原审核快照", RequestKey: "http-original-restore", PublicationID: publication.Publication.ID}, http.StatusOK)
	report := cmsHTTPData[community.Report](t, fixture.request(t, http.MethodPost, "/api/v1/community/reports", author.AccessToken, app.ReportInput{PublicationID: publication.Publication.ID, Reason: "需要核实", Detail: "原举报说明"}, http.StatusCreated))
	batch := community.ReportResolutionBatchInput{ReportIDs: []string{report.ID, "missing-report"}, Action: "take_down", Resolution: "举报核实后下架", RequestKey: "http-original-report-batch"}
	before = editorCommandHTTPRevision(t, connection)
	result := cmsHTTPData[community.ModerationBatchResult](t, fixture.request(t, http.MethodPost, "/api/admin/v1/reports/batch", reviewer, batch, http.StatusOK))
	if result.Succeeded != 1 || result.Failed != 1 || editorCommandHTTPRevision(t, connection) != before+1 {
		t.Fatal("举报批量成功项和原结果没有一次提交")
	}
	fixture.request(t, http.MethodGet, "/api/public/v1/community/publications/"+publication.Publication.ID, "", nil, http.StatusNotFound)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_http_moderation_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated moderation failure'; END $$;CREATE TRIGGER reject_http_moderation_receipt BEFORE INSERT ON content_moderation_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_http_moderation_receipt()`); err != nil {
		t.Fatal(err)
	}
	before = editorCommandHTTPRevision(t, connection)
	batch.RequestKey, batch.Action = "http-failed-report-batch", "reject"
	fixture.request(t, http.MethodPost, "/api/admin/v1/reports/batch", reviewer, batch, http.StatusServiceUnavailable)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP失败回执仍提交批量审计或状态")
	}
}
