package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresHTTPAccountReadCurrentQuotaDeletionGuardianAndFailures(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	admins := configurationHTTPAdmins(t, first, "finance", "operator")
	password := postgresHTTPSecret(t)
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "1", Password: password, Nickname: "账户读取作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	quota := cmsHTTPData[billing.FreeQuota](t, replica.request(t, http.MethodGet, "/api/v1/billing/free-quota", author.AccessToken, nil, http.StatusOK))
	if !quota.CanClaim || quota.Member || quota.LastGrantedAt != nil {
		t.Fatal("新用户配额没有读取真实领取状态")
	}
	claimed := cmsHTTPData[billing.FreeQuota](t, first.request(t, http.MethodPost, "/api/v1/billing/free-quota/claim", author.AccessToken, nil, http.StatusOK))
	quota = cmsHTTPData[billing.FreeQuota](t, replica.request(t, http.MethodGet, "/api/v1/billing/free-quota", author.AccessToken, nil, http.StatusOK))
	if quota.CanClaim || quota.GrantedToday != 20 || quota.LastGrantedAt == nil || !quota.LastGrantedAt.Equal(*claimed.LastGrantedAt) {
		t.Fatal("旧实例配额没有读取当前领取记录和原时间")
	}
	first.request(t, http.MethodPost, "/api/v1/billing/free-quota/claim", author.AccessToken, nil, http.StatusConflict)
	deletion := cmsHTTPData[identity.DeletionRequest](t, first.request(t, http.MethodPost, "/api/v1/me/deletion", author.AccessToken, app.AccountDeletionInput{Password: password, Reason: "原注销申请"}, http.StatusAccepted))
	actual := cmsHTTPData[identity.DeletionRequest](t, replica.request(t, http.MethodGet, "/api/v1/me/deletion", author.AccessToken, nil, http.StatusOK))
	if actual.ID != deletion.ID || actual.Status != "pending" || !actual.RequestedAt.Equal(deletion.RequestedAt) {
		t.Fatal("旧实例没有读取真实注销请求")
	}
	first.request(t, http.MethodDelete, "/api/v1/me/deletion", author.AccessToken, nil, http.StatusOK)
	actual = cmsHTTPData[identity.DeletionRequest](t, replica.request(t, http.MethodGet, "/api/v1/me/deletion", author.AccessToken, nil, http.StatusOK))
	if actual.Status != "canceled" {
		t.Fatal("注销撤销结果未同步读取")
	}
	kid := true
	first.request(t, http.MethodPatch, "/api/v1/me", author.AccessToken, app.PatchMeInput{KidMode: &kid}, http.StatusOK)
	author = cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/login", "", app.LoginInput{Phone: author.User.Phone, Password: password}, http.StatusOK))
	guardianPhone := "1" + strings.Repeat("0", 9) + "9"
	code := cmsHTTPData[struct {
		DevCode string `json:"devCode"`
	}](t, first.request(t, http.MethodPost, "/api/v1/me/guardian-consent/request-code", author.AccessToken, map[string]string{"guardianPhone": guardianPhone}, http.StatusOK))
	consent := cmsHTTPData[identity.GuardianConsent](t, first.request(t, http.MethodPost, "/api/v1/me/guardian-consent", author.AccessToken, app.GuardianConsentInput{GuardianName: "隔离监护人", GuardianPhone: guardianPhone, Relationship: "parent", Code: code.DevCode, Scopes: []string{"publish"}, PolicyVersion: "original-read-policy"}, http.StatusCreated))
	current := cmsHTTPData[identity.GuardianConsent](t, replica.request(t, http.MethodGet, "/api/v1/me/guardian-consent", author.AccessToken, nil, http.StatusOK))
	if current.ID != consent.ID || current.PolicyVersion != consent.PolicyVersion || !current.VerifiedAt.Equal(consent.VerifiedAt) {
		t.Fatal("有效监护授权没有读取原记录")
	}
	first.request(t, http.MethodDelete, "/api/v1/me/guardian-consent", author.AccessToken, nil, http.StatusOK)
	response := replica.request(t, http.MethodGet, "/api/v1/me/guardian-consent", author.AccessToken, nil, http.StatusOK)
	var nullable struct {
		Data *identity.GuardianConsent `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &nullable); err != nil || nullable.Data != nil {
		t.Fatal("已撤销监护授权仍可读取为有效", err)
	}
	report := cmsHTTPData[billing.ReconciliationSummary](t, replica.request(t, http.MethodGet, "/api/admin/v1/points/reconciliation", admins["finance"].AccessToken, nil, http.StatusOK))
	found := false
	for _, row := range report.Items {
		found = found || row.UserID == author.User.ID && row.BalanceMatches && row.HeldMatches && row.Granted == 100
	}
	if !found {
		t.Fatal("真实对账没有读取当前注册和每日领取流水")
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/points/reconciliation", admins["operator"].AccessToken, nil, http.StatusForbidden)
	for _, failure := range []struct{ table, path string }{{"daily_point_grants", "/api/v1/billing/free-quota"}, {"account_deletion_requests", "/api/v1/me/deletion"}, {"guardian_consents", "/api/v1/me/guardian-consent"}} {
		if _, err := connection.Exec(ctx, `ALTER TABLE `+failure.table+` RENAME TO account_read_http_unavailable`); err != nil {
			t.Fatal(err)
		}
		failed := replica.request(t, http.MethodGet, failure.path, author.AccessToken, nil, http.StatusServiceUnavailable)
		var envelope struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code != 1507 || strings.Contains(failed.Body.String(), "account_read_http_unavailable") {
			t.Fatal("账户读取错误没有关闭旧缓存回退", failure.path, err)
		}
		if _, err := connection.Exec(ctx, `ALTER TABLE account_read_http_unavailable RENAME TO `+failure.table); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPostgresHTTPActivityReadSelfRecordsPublicScoreAndWithdrawal(t *testing.T) {
	first, cfg, _ := postgresHTTPService(t)
	ctx := context.Background()
	admins := configurationHTTPAdmins(t, first, "operator", "reviewer")
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "2", Password: postgresHTTPSecret(t), Nickname: "活动读取作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	now := time.Now().UTC()
	activity := cmsHTTPData[cms.Activity](t, first.request(t, http.MethodPost, "/api/admin/v1/activities", admins["operator"].AccessToken, cms.Activity{Title: "活动读取赛事", Level: "city", Kind: "competition", Status: "published", StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour), AllowSubmissions: true}, http.StatusOK))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	first.request(t, http.MethodPost, "/api/public/v1/cms/activities/"+activity.ID+"/signup", author.AccessToken, app.ActivitySignupInput{Name: "原报名人", Contact: "隔离联系方式", Phone: author.User.Phone, Note: "private-http-signup"}, http.StatusCreated)
	signups := cmsHTTPData[[]cms.ActivitySignup](t, replica.request(t, http.MethodGet, "/api/v1/me/activity-signups", author.AccessToken, nil, http.StatusOK))
	if len(signups) != 1 || signups[0].Note != "private-http-signup" {
		t.Fatal("本人报名没有读取已提交记录")
	}
	work := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, content.CreateWorkInput{Type: "book", Title: "活动读取参赛作品", Ratio: "4:3"}, http.StatusCreated))
	publication := cmsHTTPData[app.PublishResult](t, first.request(t, http.MethodPost, "/api/v1/works/"+work.Work.ID+"/publish", author.AccessToken, nil, http.StatusAccepted))
	first.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", admins["reviewer"].AccessToken, app.ApproveReviewInput{Note: "活动读取公开审核"}, http.StatusOK)
	submission := cmsHTTPData[cms.ActivitySubmission](t, first.request(t, http.MethodPost, "/api/public/v1/cms/activities/"+activity.ID+"/submissions", author.AccessToken, app.ActivitySubmissionInput{PublicationID: publication.Publication.ID, WorkID: work.Work.ID, Note: "private-http-submission"}, http.StatusCreated))
	path := "/api/public/v1/cms/activities/" + activity.ID + "/competition"
	view := cmsHTTPData[cms.CompetitionView](t, replica.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	if view.Submission == nil || view.Submission.ID != submission.ID || view.Submission.Note != "private-http-submission" || len(view.Leaderboard) != 0 {
		t.Fatal("本人赛事读取没有当前投稿或错误显示待审榜单")
	}
	view = cmsHTTPData[cms.CompetitionView](t, replica.request(t, http.MethodGet, path, "", nil, http.StatusOK))
	if view.Submission != nil {
		t.Fatal("匿名赛事读取暴露私人投稿")
	}
	first.request(t, http.MethodPost, "/api/v1/works/"+work.Work.ID+"/unpublish", author.AccessToken, nil, http.StatusOK)
	view = cmsHTTPData[cms.CompetitionView](t, replica.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	if view.Submission == nil || len(view.Leaderboard) != 0 {
		t.Fatal("下架后本人不能核对既有投稿")
	}
}
