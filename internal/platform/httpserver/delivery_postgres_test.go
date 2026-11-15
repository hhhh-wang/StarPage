package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/print"
)

func TestPostgresHTTPDeliveryOriginalCertificateOrderAndFailedCommit(t *testing.T) {
	_, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	cfg.NotarySigningKey = postgresHTTPSecret(t)
	service, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	first := &cmsHTTPFixture{service: service, handler: NewRouterWithService(cfg, commitTestLogger(), service)}
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "7", Password: postgresHTTPSecret(t), Nickname: "原订单路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	other := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "8", Password: postgresHTTPSecret(t), Nickname: "另一订单路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	var root identity.Actor
	for _, value := range service.AdminAccounts() {
		if value.Admin.Role == "super_admin" {
			root = identity.Actor{AdminID: value.Admin.ID, Role: value.Admin.Role}
			break
		}
	}
	password := postgresHTTPSecret(t)
	release, err := service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"reviewer", "finance"} {
		if _, err = service.CreateAdminAccount(root, app.AdminAccountInput{Username: "http-delivery-" + role, DisplayName: "隔离交付管理员", Role: role, Password: password, Reason: "真实交付路由验证"}); err != nil {
			break
		}
	}
	if err == nil {
		err = service.Persist(ctx)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	reviewer := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: "http-delivery-reviewer", Password: password}, http.StatusOK))
	finance := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: "http-delivery-finance", Password: password}, http.StatusOK))
	work := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, content.CreateWorkInput{Type: "book", Title: "原发布版交付路由", Ratio: "4:3"}, http.StatusCreated)).Work
	path := "/api/v1/works/" + work.ID
	document := cmsHTTPData[editor.Document](t, first.request(t, http.MethodGet, path+"/editor", author.AccessToken, nil, http.StatusOK))
	source := document.Pages[0]
	document.Pages = make([]editor.Page, 6)
	for index := range document.Pages {
		page := source
		page.ID, page.Index = idgen.New("http-delivery-page"), index
		page.Objects = []editor.CanvasObject{{ID: idgen.New("http-delivery-text"), Type: "text", Width: 400, Height: 100, Visible: true, Props: map[string]any{"text": "原交付正文", "fontFamily": "KaiTi"}}}
		document.Pages[index] = page
	}
	first.request(t, http.MethodPut, path+"/editor", author.AccessToken, document, http.StatusOK)
	publication := cmsHTTPData[app.PublishResult](t, first.request(t, http.MethodPost, path+"/publish", author.AccessToken, nil, http.StatusAccepted))
	first.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", reviewer.AccessToken, app.ApproveReviewInput{Note: "原交付快照审核"}, http.StatusOK)
	first.request(t, http.MethodPost, path+"/notary", other.AccessToken, nil, http.StatusForbidden)
	record := cmsHTTPData[notary.Record](t, first.request(t, http.MethodPost, path+"/notary", author.AccessToken, nil, http.StatusCreated))
	repeated := cmsHTTPData[notary.Record](t, first.request(t, http.MethodPost, path+"/notary", author.AccessToken, nil, http.StatusCreated))
	if record.ID != repeated.ID || record.Signature != repeated.Signature {
		t.Fatal("同一原发布版签发了第二张证书")
	}
	verified := cmsHTTPData[notary.Verification](t, first.request(t, http.MethodGet, "/api/public/v1/notary/"+record.CertificateNo, "", nil, http.StatusOK))
	if !verified.Valid || !verified.PublicationReadable {
		t.Fatal("新证书不能在真实匿名路由验真")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_certificate_artifact() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated certificate artifact failure'; END $$;CREATE TRIGGER fail_certificate_artifact BEFORE INSERT ON export_artifacts FOR EACH ROW EXECUTE FUNCTION fail_certificate_artifact()`); err != nil {
		t.Fatal(err)
	}
	failed := first.request(t, http.MethodPost, path+"/notary/certificate", author.AccessToken, nil, http.StatusServiceUnavailable)
	if !strings.Contains(failed.Body.String(), "1504") || strings.Contains(failed.Body.String(), "isolated certificate") || strings.Contains(failed.Body.String(), "数字存证.json") {
		t.Fatal("证书产物提交失败没有关闭成功元信息")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_certificate_artifact ON export_artifacts`); err != nil {
		t.Fatal(err)
	}
	artifact := cmsHTTPData[media.Artifact](t, first.request(t, http.MethodGet, path+"/notary/certificate", author.AccessToken, nil, http.StatusCreated))
	first.request(t, http.MethodGet, "/api/v1/artifacts/"+artifact.ID+"/download", other.AccessToken, nil, http.StatusNotFound)
	downloadRequest := httptest.NewRequest(http.MethodGet, "/api/v1/artifacts/"+artifact.ID+"/download", nil)
	downloadRequest.Header.Set("Authorization", "Bearer "+author.AccessToken)
	download := httptest.NewRecorder()
	first.handler.ServeHTTP(download, downloadRequest)
	if download.Code != http.StatusOK || !strings.Contains(download.Body.String(), record.Signature) || !strings.Contains(download.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("旧 GET 入口返回时证书文件尚未提交")
	}
	if latest := cmsHTTPData[media.Artifact](t, first.request(t, http.MethodPost, path+"/notary/certificate", author.AccessToken, nil, http.StatusCreated)); latest.ID != artifact.ID {
		t.Fatal("证书产物重复请求未复用")
	}
	address := cmsHTTPData[print.Address](t, first.request(t, http.MethodPost, "/api/v1/me/addresses", author.AccessToken, print.AddressInput{Recipient: "隔离收货人", Phone: "1" + strings.Repeat("0", 10), Province: "隔离省", City: "隔离市", District: "隔离区", Detail: "原交付地址"}, http.StatusCreated))
	quote := cmsHTTPData[print.Quote](t, first.request(t, http.MethodPost, path+"/print/quote", author.AccessToken, print.QuoteInput{ProductID: "print-soft-a4", Copies: 1}, http.StatusOK))
	input := print.CreateOrderInput{WorkID: work.ID, ProductID: quote.ProductID, AddressID: address.ID, Copies: 1, RequestKey: "http-original-print-request"}
	order := cmsHTTPData[print.Order](t, first.request(t, http.MethodPost, "/api/v1/print/orders", author.AccessToken, input, http.StatusCreated))
	if order.Status != "pending_payment" || order.AmountCents != quote.TotalCents || order.PublicationID != record.PublicationID {
		t.Fatal("实体下单未保留原发布版或擅自标记付款")
	}
	if replay := cmsHTTPData[print.Order](t, first.request(t, http.MethodPost, "/api/v1/print/orders", author.AccessToken, input, http.StatusCreated)); replay.ID != order.ID {
		t.Fatal("相同请求键的实体订单重复创建")
	}
	input.Copies = 2
	first.request(t, http.MethodPost, "/api/v1/print/orders", author.AccessToken, input, http.StatusConflict)
	first.request(t, http.MethodGet, "/api/v1/print/orders/"+order.ID, other.AccessToken, nil, http.StatusNotFound)
	first.request(t, http.MethodGet, "/api/admin/v1/print/orders", reviewer.AccessToken, nil, http.StatusForbidden)
	first.request(t, http.MethodGet, "/api/admin/v1/print/orders", finance.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodPost, "/api/admin/v1/print/orders/"+order.ID+"/production", finance.AccessToken, nil, http.StatusConflict)
	first.request(t, http.MethodDelete, "/api/v1/me/addresses/"+address.ID, author.AccessToken, nil, http.StatusOK)
	if history := cmsHTTPData[print.Order](t, first.request(t, http.MethodGet, "/api/v1/print/orders/"+order.ID, author.AccessToken, nil, http.StatusOK)); history.AddressText != order.AddressText {
		t.Fatal("地址删除改变了已提交收货历史")
	}
	first.request(t, http.MethodPost, "/api/v1/billing/orders/"+order.BillingOrderID+"/pay", author.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodDelete, "/api/v1/print/orders/"+order.ID, author.AccessToken, nil, http.StatusConflict)
	first.request(t, http.MethodPost, "/api/admin/v1/print/orders/"+order.ID+"/production", finance.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodPost, "/api/admin/v1/print/orders/"+order.ID+"/ship", finance.AccessToken, app.PrintShipInput{TrackingCompany: "隔离物流", TrackingNo: "isolated-http-tracking"}, http.StatusOK)
	first.request(t, http.MethodPost, "/api/admin/v1/print/orders/"+order.ID+"/complete", finance.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodPost, path+"/unpublish", author.AccessToken, nil, http.StatusOK)
	verified = cmsHTTPData[notary.Verification](t, first.request(t, http.MethodGet, "/api/public/v1/notary/"+record.CertificateNo, "", nil, http.StatusOK))
	if !verified.Valid || verified.PublicationReadable {
		t.Fatal("作品下架后的原证书无法独立验真")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE print_orders RENAME TO print_orders_unavailable`); err != nil {
		t.Fatal(err)
	}
	failed = first.request(t, http.MethodGet, "/api/v1/print/orders", author.AccessToken, nil, http.StatusServiceUnavailable)
	for _, fragment := range []string{"SELECT", "print_orders_unavailable", "postgres", "password"} {
		if strings.Contains(failed.Body.String(), fragment) {
			t.Fatal("交付读取失败泄露内部存储信息")
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE print_orders_unavailable RENAME TO print_orders`); err != nil {
		t.Fatal(err)
	}
}
