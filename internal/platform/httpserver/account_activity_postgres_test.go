package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/billing"
)

func TestPostgresHTTPAccountActivityCurrentReadsAndDeniedFailures(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	admins := configurationHTTPAdmins(t, first, "operator", "finance", "reviewer")
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "5", Password: postgresHTTPSecret(t), Nickname: "账务读取作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	invitee := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "6", Password: postgresHTTPSecret(t), Nickname: "账务读取受邀人", InviteCode: author.User.InviteCode, AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	if invitee.User.InviteCode == "" || strings.EqualFold(invitee.User.InviteCode, author.User.InviteCode) || invitee.User.InvitedBy != author.User.ID {
		t.Fatal("受邀注册把来源邀请码作为自己的码，或没有保留真实邀请人")
	}
	invites := cmsHTTPData[[]billing.Invite](t, replica.request(t, http.MethodGet, "/api/admin/v1/invites", admins["operator"].AccessToken, nil, http.StatusOK))
	var original billing.Invite
	for _, invite := range invites {
		if invite.InviterID == author.User.ID && invite.InviteeID == invitee.User.ID {
			original = invite
			break
		}
	}
	if original.ID == "" {
		t.Fatal("邀请目录没有读到另一实例新增的真实记录")
	}
	if original.Status != "accepted" {
		first.request(t, http.MethodPost, "/api/admin/v1/invites/"+original.ID+"/review", admins["operator"].AccessToken, app.InviteReviewInput{Action: "approve", Reason: "隔离邀请核验"}, http.StatusOK)
	}
	response := replica.request(t, http.MethodGet, "/api/v1/billing/invites", author.AccessToken, nil, http.StatusOK)
	summary := cmsHTTPData[billing.InviteSummary](t, response)
	if summary.Total != 1 || summary.Earned != 50 || summary.Invitees[0].InviteeID != invitee.User.ID || summary.Invitees[0].Status != "accepted" || summary.Code != author.User.InviteCode || !strings.Contains(summary.Link, summary.Code) || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("邀请摘要没有读取当前已确认的记录、奖励或链接")
	}
	ledger := cmsHTTPData[[]billing.LedgerEntry](t, replica.request(t, http.MethodGet, "/api/v1/billing/ledger?type=grant", author.AccessToken, nil, http.StatusOK))
	found := false
	for _, entry := range ledger {
		found = found || entry.RefID == invitee.User.ID && entry.Amount == 50
		if entry.UserID != author.User.ID {
			t.Fatal("真实用户账本包含他人流水")
		}
	}
	if !found {
		t.Fatal("真实用户账本没有读取当前邀请奖励流水")
	}
	ledgerPath := "/api/admin/v1/points/users/" + author.User.ID + "/ledger?page=1"
	response = replica.request(t, http.MethodGet, ledgerPath, admins["finance"].AccessToken, nil, http.StatusOK)
	page := cmsHTTPData[billing.LedgerPage](t, response)
	if page.Total < len(ledger) || page.Account.UserID != author.User.ID || page.PageSize != 50 || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("财务账本没有当前账户、准确总数或禁止缓存")
	}
	replica.request(t, http.MethodGet, ledgerPath, admins["reviewer"].AccessToken, nil, http.StatusForbidden)
	replica.request(t, http.MethodGet, ledgerPath, author.AccessToken, nil, http.StatusUnauthorized)
	replica.request(t, http.MethodGet, "/api/admin/v1/points/users/missing-account/ledger", admins["finance"].AccessToken, nil, http.StatusNotFound)
	prices := cmsHTTPData[[]billing.PricingRule](t, first.request(t, http.MethodGet, "/api/admin/v1/pricing", admins["finance"].AccessToken, nil, http.StatusOK))
	if len(prices) == 0 {
		t.Fatal("隔离价格配置为空")
	}
	rule := prices[0]
	updated := cmsHTTPData[billing.PricingRule](t, first.request(t, http.MethodPatch, "/api/admin/v1/pricing/"+rule.Capability, admins["finance"].AccessToken, app.PricingUpdateInput{ExpectedVersion: &rule.Version, Points: rule.Points + 1, MemberPoints: rule.MemberPoints + 1, Note: "隔离价格历史", ModelPrices: rule.ModelPrices, ResolutionPrices: rule.ResolutionPrices}, http.StatusOK))
	history := cmsHTTPData[[]billing.PricingVersion](t, replica.request(t, http.MethodGet, "/api/admin/v1/pricing/versions?capability="+rule.Capability, admins["finance"].AccessToken, nil, http.StatusOK))
	if len(history) == 0 || history[0].Version != updated.Version || history[0].Points != updated.Points {
		t.Fatal("价格历史没有读取当前确认版本")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE point_ledger RENAME TO activity_http_ledger_unavailable`); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ path, token string }{{"/api/v1/billing/ledger", author.AccessToken}, {ledgerPath, admins["finance"].AccessToken}} {
		failed := replica.request(t, http.MethodGet, entry.path, entry.token, nil, http.StatusServiceUnavailable)
		var envelope struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code != 1507 || strings.Contains(failed.Body.String(), "SELECT") || strings.Contains(failed.Body.String(), "activity_http_ledger_unavailable") {
			t.Fatal("账本读取错误回退旧数据或暴露内部查询", entry.path, err)
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE activity_http_ledger_unavailable RENAME TO point_ledger; ALTER TABLE invites RENAME TO activity_http_invites_unavailable`); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ path, token string }{{"/api/v1/billing/invites", author.AccessToken}, {"/api/admin/v1/invites", admins["operator"].AccessToken}} {
		failed := replica.request(t, http.MethodGet, entry.path, entry.token, nil, http.StatusServiceUnavailable)
		var envelope struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code != 1507 {
			t.Fatal("邀请读取没有传播数据读取失败", entry.path, err)
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE activity_http_invites_unavailable RENAME TO invites`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE admin_id=$1`, admins["finance"].Admin.ID); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, ledgerPath, admins["finance"].AccessToken, nil, http.StatusUnauthorized)
}
