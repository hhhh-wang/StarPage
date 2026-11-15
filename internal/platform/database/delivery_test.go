package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/print"
	"github.com/jackc/pgx/v5"
)

func deliveryFixtureBody(t *testing.T) (map[string]any, string) {
	t.Helper()
	body := communityFixtureBody(t)
	body["admins"].(map[string]*identity.Admin)["admin"].Role = "finance"
	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		t.Fatal(err)
	}
	key := hex.EncodeToString(keyBytes)
	at := time.Date(2026, 3, 4, 5, 6, 7, 123456789, time.UTC)
	works := body["works"].(map[string]*content.Work)
	works["first-work"].Status = content.StatusPublished
	publication := body["publications"].(map[string]*editor.Publication)["first-work-publication"]
	publication.PublishedAt = &at
	newPublication := *publication
	newPublication.ID = "second-owner-publication"
	newPublicationTime := at.Add(time.Nanosecond)
	newPublication.PublishedAt = &newPublicationTime
	newPublication.Title = "新一轮发布版本"
	body["publications"].(map[string]*editor.Publication)[newPublication.ID] = &newPublication
	notaries := map[string]*notary.Record{}
	for index, source := range []*editor.Publication{publication, &newPublication} {
		hash, err := notary.HashPublication(*source)
		if err != nil {
			t.Fatal(err)
		}
		certificateNo := []string{"SP-earlier", "SP-later"}[index]
		value := &notary.Record{ID: certificateNo, CertificateNo: certificateNo, WorkID: source.WorkID, PublicationID: source.ID,
			OwnerID: source.AuthorID, OwnerName: "原证书作者", Title: source.Title, Kind: source.Kind, ContentHash: hash,
			HashAlgorithm: "SHA-256", SignatureMethod: "HMAC-SHA256", Issuer: "隔离存证签发者", Status: "active",
			IssuedAt: at.Add(time.Duration(index)), VerificationURL: "https://notary.invalid/api/public/v1/notary/" + certificateNo}
		value.Signature = notary.Signature(*value, key)
		notaries[certificateNo] = value
	}
	product := &print.Product{ID: "original-product", Name: "原印刷规格", Description: "原印刷说明", Binding: "原装订", Size: "原尺寸",
		Paper: "原纸张", Cover: "原封面", BasePriceCents: 10000, PerPageCents: 200, MinPages: 1, MaxPages: 100, ProductionDays: 5, Enabled: true}
	address := &print.Address{ID: "original-address", UserID: "owner", Recipient: "原收货人", Phone: "1" + strings.Repeat("0", 10),
		Province: "隔离省", City: "隔离市", District: "隔离区", Detail: "原测试收货地址", PostalCode: "000000", IsDefault: true, CreatedAt: at, UpdatedAt: at}
	order := &print.Order{ID: "physical-order", BillingOrderID: "physical-payment", RequestKey: "original-print-request", UserID: "owner",
		WorkID: publication.WorkID, PublicationID: publication.ID, ProductID: product.ID, ProductName: product.Name,
		Title: publication.Title, CoverURL: publication.CoverURL, AddressID: address.ID, Recipient: address.Recipient,
		Phone: "100****0000", AddressText: address.Province + address.City + address.District + address.Detail, Copies: 1,
		PageCount: 1, AmountCents: 11000, Status: "pending_payment", CreatedAt: at, UpdatedAt: at}
	body["notaries"], body["printProducts"], body["addresses"], body["printOrders"] = notaries, map[string]*print.Product{product.ID: product}, map[string]*print.Address{address.ID: address}, map[string]*print.Order{order.ID: order}
	body["orders"] = map[string]*billing.Order{order.BillingOrderID: {ID: order.BillingOrderID, UserID: order.UserID, UserName: "原付款人", Kind: "physical_book", ProductID: product.ID, ProductName: product.Name, AmountCents: order.AmountCents, Status: billing.OrderPending, PaymentMethod: "wechat", CreatedAt: at}}
	return body, key
}

func openDeliveryFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn, map[string]any, string) {
	t.Helper()
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	writer, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(writer.Close)
	if _, _, err := writer.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body, key := deliveryFixtureBody(t)
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	if _, _, err := reader.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return writer, reader, connection, body, key
}

func TestDeliveryRepositoryPreservesCertificatesOrderHistoryAndCurrentAccess(t *testing.T) {
	_, reader, connection, body, key := openDeliveryFixture(t)
	ctx := context.Background()
	expectedRecord := body["notaries"].(map[string]*notary.Record)["SP-later"]
	record, err := reader.LoadNotary(ctx, "owner", "first-work")
	if err != nil || !reflect.DeepEqual(record, expectedRecord) {
		t.Fatal("证书原纳秒签发时间、签名或同微秒最新顺序未保存", record, err)
	}
	source, err := reader.LoadNotaryVerification(ctx, expectedRecord.CertificateNo)
	if err != nil || !notary.Verify(source.Record, key, source.SnapshotHash, source.SnapshotAvailable, source.MetadataMatches, source.PublicationReadable).Valid {
		t.Fatal("SQL 原快照无法独立校验旧证书", source, err)
	}
	if _, err := reader.LoadNotary(ctx, "foreign", "first-work"); err == nil {
		t.Fatal("其他作者能读取本人证书目录")
	}
	if products, err := reader.LoadPrintProducts(ctx, "owner"); err != nil || len(products) != 1 || !reflect.DeepEqual(products[0], *body["printProducts"].(map[string]*print.Product)["original-product"]) {
		t.Fatal("印刷规格完整字段未往返", err)
	}
	quote, err := reader.LoadPrintQuote(ctx, "owner", "first-work", print.QuoteInput{ProductID: "original-product", Copies: 2})
	if err != nil || quote.PageCount != 1 || quote.TotalCents != 21400 || quote.Title != "新一轮发布版本" {
		t.Fatal("关系仓储报价未使用原公开快照和整数金额", quote, err)
	}
	expectedOrder := body["printOrders"].(map[string]*print.Order)["physical-order"]
	order, err := reader.LoadPrintOrder(ctx, "owner", expectedOrder.ID)
	if err != nil || !reflect.DeepEqual(order, expectedOrder) {
		t.Fatal("实体订单原版本、金额、地址、请求或时间丢失", order, err)
	}
	if values, err := reader.LoadPrintOrders(ctx, "owner", expectedOrder.RequestKey); err != nil || len(values) != 1 || values[0].ID != order.ID {
		t.Fatal("原实体书请求无法恢复", err)
	}
	if values, err := reader.LoadPrintAddresses(ctx, "foreign"); err != nil || len(values) != 0 {
		t.Fatal("地址簿越过当前用户边界", err)
	}
	if _, err := reader.LoadPrintOrder(ctx, "foreign", order.ID); err == nil {
		t.Fatal("其他作者读取了实体书订单及收货地址")
	}
	actor := identity.Actor{AdminID: "admin", Role: "reviewer"}
	if values, err := reader.LoadAdminPrintOrders(ctx, actor, "all"); err != nil || len(values) != 1 {
		t.Fatal("当前平台 SQL 权限未允许财务读取", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='reviewer' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	actor.Role = "super_admin"
	if _, err := reader.LoadAdminPrintOrders(ctx, actor, "all"); err == nil {
		t.Fatal("旧或伪造管理员角色读取了实体订单")
	}
	if _, err := connection.Exec(ctx, `UPDATE publications SET status='unpublished' WHERE work_id='first-work'`); err != nil {
		t.Fatal(err)
	}
	source, err = reader.LoadNotaryVerification(ctx, expectedRecord.CertificateNo)
	if err != nil {
		t.Fatal(err)
	}
	verified := notary.Verify(source.Record, key, source.SnapshotHash, source.SnapshotAvailable, source.MetadataMatches, source.PublicationReadable)
	if !verified.Valid || verified.PublicationReadable {
		t.Fatal("作品下架影响独立验真，或仍允许公开阅读", verified)
	}
	if _, err := connection.Exec(ctx, `UPDATE notary_records SET status='revoked' WHERE certificate_no=$1`, expectedRecord.CertificateNo); err != nil {
		t.Fatal(err)
	}
	source, err = reader.LoadNotaryVerification(ctx, expectedRecord.CertificateNo)
	if err != nil || notary.Verify(source.Record, key, source.SnapshotHash, source.SnapshotAvailable, source.MetadataMatches, source.PublicationReadable).Valid {
		t.Fatal("撤销后的原证书继续验真通过", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE users SET deleted_at=clock_timestamp() WHERE id='owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadPrintOrder(ctx, "owner", order.ID); err == nil {
		t.Fatal("已注销主体仍可读取私有订单")
	}
}

func TestDeliveryProjectionRollbackOriginalRecordsAndAddressRemoval(t *testing.T) {
	writer, reader, connection, body, _ := openDeliveryFixture(t)
	ctx := context.Background()
	order := body["printOrders"].(map[string]*print.Order)["physical-order"]
	original := *order
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_physical_order() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated physical order failure'; END $$;CREATE TRIGGER fail_physical_order BEFORE UPDATE ON print_orders FOR EACH ROW EXECUTE FUNCTION fail_physical_order()`); err != nil {
		t.Fatal(err)
	}
	paidAt := time.Now().UTC().Truncate(time.Microsecond)
	order.Status, order.PaidAt, order.UpdatedAt = "paid", &paidAt, paidAt
	payment := body["orders"].(map[string]*billing.Order)[order.BillingOrderID]
	payment.Status, payment.PaidAt = billing.OrderPaid, &paidAt
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil || !strings.Contains(err.Error(), "isolated physical order failure") {
		t.Fatal("实体订单故障没有传播", err)
	}
	if saved, err := reader.LoadPrintOrder(ctx, "owner", order.ID); err != nil || !reflect.DeepEqual(*saved, original) {
		t.Fatal("实体订单失败留下部分状态", err)
	}
	if saved, err := reader.LoadOrder(ctx, "owner", payment.ID); err != nil || saved.Status != billing.OrderPending || saved.PaidAt != nil {
		t.Fatal("实体订单失败后付款记录已先确认", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_physical_order ON print_orders`); err != nil {
		t.Fatal(err)
	}
	*order = original
	payment.Status, payment.PaidAt = billing.OrderPending, nil
	delete(body["addresses"].(map[string]*print.Address), order.AddressID)
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("订单存在时删除地址簿失败", err)
	}
	if values, err := reader.LoadPrintAddresses(ctx, "owner"); err != nil || len(values) != 0 {
		t.Fatal("已删除地址继续展示", err)
	}
	if saved, err := reader.LoadPrintOrder(ctx, "owner", order.ID); err != nil || saved.AddressText != original.AddressText || saved.AddressID != original.AddressID {
		t.Fatal("删除地址改写了订单收货历史", err)
	}
	order.AmountCents++
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("原实体订单金额被改写")
	}
	*order = original
	if _, err := connection.Exec(ctx, `UPDATE print_orders SET title='changed historical title' WHERE id=$1`, order.ID); err == nil {
		t.Fatal("直接 SQL 能改写原订单作品标题")
	}
	if _, err := connection.Exec(ctx, `UPDATE notary_records SET source_timestamps=jsonb_set(source_timestamps,'{values,issued_at}',to_jsonb('2026-03-04T05:06:07.123456780Z'::text)) WHERE certificate_no='SP-earlier'`); err == nil {
		t.Fatal("直接 SQL 能改写原签名纳秒时间")
	}
	if _, err := connection.Exec(ctx, `DELETE FROM notary_records WHERE certificate_no='SP-earlier'`); err == nil {
		t.Fatal("直接 SQL 能删除已签发证书历史")
	}
}

func TestDeliveryInitialBackfillPreservesMissingAddressHistoryAndRejectsConflicts(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	writer, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(writer.Close)
	if _, _, err := writer.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body, key := deliveryFixtureBody(t)
	delete(body["addresses"].(map[string]*print.Address), "original-address")
	publication := body["publications"].(map[string]*editor.Publication)["first-work-publication"]
	changedPublicationTime := publication.PublishedAt.Add(time.Second)
	publication.PublishedAt = &changedPublicationTime
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("旧订单的地址簿已删除时回填补造或丢失订单", err)
	}
	if saved, err := writer.LoadPrintOrder(ctx, "owner", "physical-order"); err != nil || saved.AddressID != "original-address" || saved.Recipient != "原收货人" {
		t.Fatal("缺失旧地址丢失已保存订单收货信息", err)
	}
	source, err := writer.LoadNotaryVerification(ctx, "SP-earlier")
	if err != nil {
		t.Fatal(err)
	}
	verified := notary.Verify(source.Record, key, source.SnapshotHash, source.SnapshotAvailable, source.MetadataMatches, source.PublicationReadable)
	if !verified.SignatureValid || verified.Valid || verified.ContentHashMatches {
		t.Fatal("不可追溯的旧发布时间被补造或重签后冒充有效证书", verified)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET delivery_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	delete(body["printOrders"].(map[string]*print.Order), "physical-order")
	if err := writer.InitializeEditorProjection(ctx, 1, encodeIdentityFixture(t, body)); err == nil || !strings.Contains(err.Error(), "omits an existing SQL") {
		t.Fatal("回填遗漏已有订单没有拒绝", err)
	}
}

func TestDeliveryRLSAndMigrationProtectPrivateHistoryAndDowngrade(t *testing.T) {
	_, _, connection, _, _ := openDeliveryFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_delivery"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS;GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`;GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`;DROP ROLE `+role); err != nil {
			t.Error("delivery role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+role); err != nil {
		t.Fatal(err)
	}
	if err := setOwnerContext(ctx, tx, "", ""); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"notary_records", "print_orders", "print_addresses"} {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil || count != 0 {
			t.Fatal("匿名 SQL 读取私有交付记录", table, count, err)
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.notary_certificate','SP-earlier',true)`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM notary_records`).Scan(&count); err != nil || count != 1 {
		t.Fatal("验真范围未按当前编号隔离", count, err)
	}
	if command, err := tx.Exec(ctx, `UPDATE print_orders SET status='paid'`); err != nil || command.RowsAffected() != 0 {
		t.Fatal("匿名 SQL 获得实体订单写权限", err)
	}
	if err := setOwnerContext(ctx, tx, "owner", ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM print_orders`).Scan(&count); err != nil || count != 1 {
		t.Fatal("作者不能读取本人订单", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000057_delivery_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	if _, err := connection.Exec(ctx, parts[1]); err == nil {
		t.Fatal("已提交交付记录被有损降级")
	}
}

func TestDeliveryMigrationEmptyUpgradeAndDowngrade(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	migration, err := os.ReadFile("../../../db/migrations/000057_delivery_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
}
