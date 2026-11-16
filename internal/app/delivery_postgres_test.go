package app

import (
	"context"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/print"
)

func publishedDeliveryWork(t *testing.T, s *Service, userID string, actor identity.Actor) (*WorkDetail, *PublishResult) {
	t.Helper()
	ctx := context.Background()
	var work *WorkDetail
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		work, err = s.CreateWorkContext(mutation, identity.Actor{UserID: userID}, content.CreateWorkInput{Type: content.WorkTypeBook, Title: "原发布版实体书", Ratio: "4:3"}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	document, err := s.GetDocument(userID, work.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	source := document.Pages[0]
	document.Pages = make([]editor.Page, 6)
	for index := range document.Pages {
		page := source
		page.ID, page.Index = idgen.New("delivery-page"), index
		page.Objects = []editor.CanvasObject{{ID: idgen.New("delivery-text"), Type: "text", Width: 400, Height: 100, Visible: true, Props: map[string]any{"text": "原印刷正文", "fontFamily": "KaiTi"}}}
		document.Pages[index] = page
	}
	if _, err := s.SaveDocument(userID, work.Work.ID, *document); err != nil {
		t.Fatal(err)
	}
	var publication *PublishResult
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		var err error
		publication, err = s.PublishWorkContext(ctx, identity.Actor{UserID: userID}, work.Work.ID, community.PublicationOptions{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStepContext(ctx, func(ctx context.Context) error {
		_, err := s.ReviewPublicationContext(ctx, actor, publication.Review.ID, true, ApproveReviewInput{Note: "隔离原发布版审核"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return work, publication
}

func TestPostgresDeliveryCertificatesAndOrderSourceSurviveNewDraftAndAddressRemoval(t *testing.T) {
	s, cfg, _ := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	work, publication := publishedDeliveryWork(t, s, session.User.ID, actor)
	key := orgTestSecret(t)
	s.mu.Lock()
	s.cfg.NotarySigningKey = key
	s.mu.Unlock()
	cfg.NotarySigningKey = key
	replica, err := Open(ctx, cfg, s.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	var record *notary.Record
	if err := s.runStateStep(ctx, func() error { var err error; record, err = s.CreateNotary(session.User.ID, work.Work.ID); return err }); err != nil {
		t.Fatal(err)
	}
	if replica.notaries[record.CertificateNo] != nil {
		t.Fatal("夹具未保留存证前的旧缓存")
	}
	if latest, err := replica.GetNotaryContext(ctx, session.User.ID, work.Work.ID); err != nil || latest.CertificateNo != record.CertificateNo || latest.Signature != record.Signature {
		t.Fatal("旧进程没读取已提交原证书", err)
	}
	if verified, err := replica.VerifyNotaryContext(ctx, record.CertificateNo); err != nil || !verified.Valid {
		t.Fatal("原签名无法通过关系仓储验真", verified, err)
	}
	artifact, err := s.DownloadNotaryCertificateContext(ctx, session.User.ID, work.Work.ID)
	if err != nil {
		t.Fatal("证书元信息没有完成提交", err)
	}
	if meta, body, err := replica.ArtifactContext(ctx, session.User.ID, artifact.ID); err != nil || meta.ID != artifact.ID || !strings.Contains(string(body), record.Signature) {
		t.Fatal("证书下载元信息已返回但关系仓储仍不可下载", err)
	}
	if repeated, err := s.DownloadNotaryCertificateContext(ctx, session.User.ID, work.Work.ID); err != nil || repeated.ID != artifact.ID {
		t.Fatal("相同证书重复点击创建了第二个有效产物", err)
	}
	var address *print.Address
	if err := s.runStateStep(ctx, func() error {
		var err error
		address, err = s.CreateAddress(session.User.ID, print.AddressInput{Recipient: "隔离收货人", Phone: "1" + strings.Repeat("0", 10), Province: "隔离省", City: "隔离市", District: "隔离区", Detail: "原收货测试地址"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	input := print.CreateOrderInput{WorkID: work.Work.ID, ProductID: "print-soft-a4", AddressID: address.ID, Copies: 2, RequestKey: "original-delivery-request"}
	var order *print.Order
	if err := s.runStateStep(ctx, func() error { var err error; order, err = s.CreatePrintOrder(session.User.ID, input); return err }); err != nil {
		t.Fatal(err)
	}
	originalID, originalAmount, originalAddress := order.ID, order.AmountCents, order.AddressText
	if values, err := replica.PrintOrdersContext(ctx, session.User.ID, input.RequestKey); err != nil || len(values) != 1 || values[0].ID != originalID || values[0].PublicationID != publication.Publication.ID || values[0].PageCount != 6 {
		t.Fatal("旧进程没有读取原订单与发布内容", err)
	}
	if err := s.runStateStep(ctx, func() error { var err error; order, err = s.CreatePrintOrder(session.User.ID, input); return err }); err != nil || order.ID != originalID {
		t.Fatal("同一购买请求产生重复订单", err)
	}
	changed := input
	changed.Copies++
	if err := s.runStateStep(ctx, func() error { _, err := s.CreatePrintOrder(session.User.ID, changed); return err }); err == nil {
		t.Fatal("同请求不同参数未返回冲突")
	}
	document, err := s.GetDocument(session.User.ID, work.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages[0].Objects[0].Props["text"] = "后续编辑正文"
	if _, err := s.SaveDocument(session.User.ID, work.Work.ID, *document); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { return s.DeleteAddress(session.User.ID, address.ID) }); err != nil {
		t.Fatal(err)
	}
	if saved, err := replica.GetPrintOrderContext(ctx, session.User.ID, originalID); err != nil || saved.AmountCents != originalAmount || saved.AddressText != originalAddress || saved.PublicationID != publication.Publication.ID {
		t.Fatal("后续草稿和地址删除改变了订单历史", err)
	}
	if verified, err := replica.VerifyNotaryContext(ctx, record.CertificateNo); err != nil || !verified.Valid {
		t.Fatal("编辑草稿改变了原证书哈希", err)
	}
	if err := s.UnpublishWork(session.User.ID, work.Work.ID); err != nil {
		t.Fatal(err)
	}
	if verified, err := replica.VerifyNotaryContext(ctx, record.CertificateNo); err != nil || !verified.Valid || verified.PublicationReadable {
		t.Fatal("撤回作品影响独立验真或仍有公开阅读入口", err)
	}
	if err := s.runStateStep(ctx, func() error { var err error; order, err = s.CreatePrintOrder(session.User.ID, input); return err }); err != nil || order.ID != originalID {
		t.Fatal("已删除地址和下架作品导致原请求不能重放原订单", err)
	}
}

func TestPostgresDeliveryPaymentCancelAndProductionRemainAtomicAndReplayable(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	work, _ := publishedDeliveryWork(t, s, session.User.ID, actor)
	var address *print.Address
	if err := s.runStateStep(ctx, func() error {
		var err error
		address, err = s.CreateAddress(session.User.ID, print.AddressInput{Recipient: "隔离收货人", Phone: "1" + strings.Repeat("0", 10), Province: "隔离省", City: "隔离市", District: "隔离区", Detail: "原物流验证地址"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	input := print.CreateOrderInput{WorkID: work.Work.ID, ProductID: "print-soft-a4", AddressID: address.ID, Copies: 1, RequestKey: "delivery-payment-request"}
	var order *print.Order
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_delivery_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated delivery insert failure'; END $$;CREATE TRIGGER fail_delivery_insert BEFORE INSERT ON print_orders FOR EACH ROW EXECUTE FUNCTION fail_delivery_insert()`); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { var err error; order, err = s.CreatePrintOrder(session.User.ID, input); return err }); err == nil {
		t.Fatal("印刷订单失败没有传播")
	}
	if payments, err := s.OrdersContext(ctx, session.User.ID); err != nil {
		t.Fatal(err)
	} else {
		for _, value := range payments {
			if value.Kind == "physical_book" {
				t.Fatal("印刷订单失败留下付款记录")
			}
		}
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_delivery_insert ON print_orders`); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { var err error; order, err = s.CreatePrintOrder(session.User.ID, input); return err }); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.StartPrintProduction(actor, order.ID); return err }); err == nil {
		t.Fatal("未支付实体订单能进入生产")
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.PayOrder(session.User.ID, order.BillingOrderID); return err }); err != nil {
		t.Fatal(err)
	}
	if value, err := s.GetPrintOrderContext(ctx, session.User.ID, order.ID); err != nil || value.Status != "paid" || value.PaidAt == nil {
		t.Fatal("支付订单与实体订单没有一起提交", err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.CancelPrintOrder(session.User.ID, order.ID); return err }); err == nil {
		t.Fatal("已付款的实体订单仍可按未付款取消")
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.StartPrintProduction(actor, order.ID); return err }); err != nil {
		t.Fatal(err)
	}
	production, err := s.GetPrintOrderContext(ctx, session.User.ID, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.StartPrintProduction(actor, order.ID); return err }); err != nil {
		t.Fatal("原生产动作不能重放", err)
	}
	if current, err := s.GetPrintOrderContext(ctx, session.User.ID, order.ID); err != nil || !current.ProductionAt.Equal(*production.ProductionAt) {
		t.Fatal("重复生产推进原生产时间", err)
	}
	ship := PrintShipInput{TrackingCompany: "隔离物流", TrackingNo: "isolated-tracking-original"}
	if err := s.runStateStep(ctx, func() error { _, err := s.ShipPrintOrder(actor, order.ID, ship); return err }); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.ShipPrintOrder(actor, order.ID, ship); return err }); err != nil {
		t.Fatal("相同运单不能重放", err)
	}
	ship.TrackingNo = "different-tracking"
	if err := s.runStateStep(ctx, func() error { _, err := s.ShipPrintOrder(actor, order.ID, ship); return err }); err == nil {
		t.Fatal("原发货运单被重复动作替换")
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.CompletePrintOrder(actor, order.ID); return err }); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.CompletePrintOrder(actor, order.ID); return err }); err != nil {
		t.Fatal("完成动作不能重放", err)
	}
	if payment, err := s.BillingOrderContext(ctx, session.User.ID, order.BillingOrderID); err != nil || payment.Status != billing.OrderPaid {
		t.Fatal("生产流程改写了付款记录", err)
	}
}
