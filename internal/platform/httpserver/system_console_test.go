package httpserver

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestSystemHTTPSettingsFlagsAndOrganizationVersions(t *testing.T) {
	f := newCMSHTTPFixture(t)
	settings := f.service.Settings()
	path := "/api/admin/v1/system/settings"
	f.request(t, http.MethodPatch, path, f.tokens["reviewer"], settings, http.StatusForbidden)
	request := app.SiteSettingsInput{SiteSettings: settings, ExpectedUpdatedAt: &settings.UpdatedAt}
	request.SiteName = "星页系统测试"
	result := cmsHTTPData[app.SiteSettings](t, f.request(t, http.MethodPatch, path, f.tokens["operator"], request, http.StatusOK))
	if result.SiteName != request.SiteName || result.UpdatedAt.IsZero() {
		t.Fatal("系统配置未返回真实更新")
	}
	f.request(t, http.MethodPatch, path, f.tokens["operator"], request, http.StatusConflict)
	var flag admin.FeatureFlag
	for _, candidate := range f.service.FeatureFlags() {
		flag = candidate
		break
	}
	if flag.Key == "" {
		t.Fatal("隔离数据中没有功能开关")
	}
	flagPath := "/api/admin/v1/system/flags/" + flag.Key
	flagInput := app.FeatureFlagInput{Enabled: true, Scope: "global", Rollout: 0, ExpectedUpdatedAt: &flag.UpdatedAt}
	updated := cmsHTTPData[admin.FeatureFlag](t, f.request(t, http.MethodPatch, flagPath, f.tokens["operator"], flagInput, http.StatusOK))
	if updated.Rollout != 0 {
		t.Fatal("HTTP 零灰度被改成全量")
	}
	f.request(t, http.MethodPatch, flagPath, f.tokens["operator"], flagInput, http.StatusConflict)
	passwordBytes := make([]byte, 24)
	if _, err := rand.Read(passwordBytes); err != nil {
		t.Fatal(err)
	}
	created := cmsHTTPData[identity.Organization](t, f.request(t, http.MethodPost, "/api/admin/v1/organizations", f.tokens["operator"], map[string]any{"name": "机构 HTTP 测试", "code": "ORG_HTTP_TEST", "adminUsername": "org_http_owner", "adminPassword": hex.EncodeToString(passwordBytes), "quotaPoints": 100, "storageQuotaMb": 100}, http.StatusCreated))
	if created.UpdatedAt.IsZero() || created.PlanID != "" {
		t.Fatal("新机构版本或空套餐绑定不正确")
	}
	orgPath := "/api/admin/v1/organizations/" + created.ID
	f.request(t, http.MethodPatch, orgPath, f.tokens["operator"], map[string]any{"status": "disabled", "quotaPoints": -1}, http.StatusBadRequest)
	list := cmsHTTPData[[]identity.Organization](t, f.request(t, http.MethodGet, "/api/admin/v1/organizations", f.tokens["operator"], nil, http.StatusOK))
	for _, candidate := range list {
		if candidate.ID == created.ID && candidate.Status != "active" {
			t.Fatal("失败请求部分停用了机构")
		}
	}
	f.request(t, http.MethodPatch, orgPath, f.tokens["operator"], map[string]any{"quotaPoints": 200, "expectedUpdatedAt": created.UpdatedAt}, http.StatusOK)
	f.request(t, http.MethodPatch, orgPath, f.tokens["operator"], map[string]any{"quotaPoints": 300, "expectedUpdatedAt": created.UpdatedAt}, http.StatusConflict)
}

func TestSystemHTTPExportRequestReplayAndPermission(t *testing.T) {
	f := newCMSHTTPFixture(t)
	path := "/api/admin/v1/export-jobs"
	f.request(t, http.MethodPost, path, f.tokens["operator"], map[string]any{"table": "users"}, http.StatusForbidden)
	input := map[string]any{"table": "users", "requestKey": "http-export-request-test"}
	first := cmsHTTPData[admin.ExportJob](t, f.request(t, http.MethodPost, path, f.tokens["auditor"], input, http.StatusAccepted))
	second := cmsHTTPData[admin.ExportJob](t, f.request(t, http.MethodPost, path, f.tokens["auditor"], input, http.StatusAccepted))
	if first.ID == "" || first.ID != second.ID || first.RequestKey != input["requestKey"] {
		t.Fatal("HTTP 相同请求未返回同一导出任务")
	}
	f.request(t, http.MethodPost, path, f.tokens["auditor"], map[string]any{"table": "orders", "requestKey": input["requestKey"]}, http.StatusConflict)
	f.request(t, http.MethodGet, path+"/"+first.ID, f.tokens["operator"], nil, http.StatusForbidden)
	f.request(t, http.MethodGet, path+"/"+first.ID, f.tokens["auditor"], nil, http.StatusOK)
}

func TestSystemHTTPNotificationsTemplateVersionRequestAndCancel(t *testing.T) {
	f := newCMSHTTPFixture(t)
	base := "/api/admin/v1/notifications"
	input := map[string]any{"name": "模板 HTTP", "title": "消息标题", "body": "消息正文", "requestKey": "http-template-request-test"}
	first := cmsHTTPData[app.NotificationTemplate](t, f.request(t, http.MethodPost, base+"/templates", f.tokens["operator"], input, http.StatusOK))
	replay := cmsHTTPData[app.NotificationTemplate](t, f.request(t, http.MethodPost, base+"/templates", f.tokens["operator"], input, http.StatusOK))
	if first.ID == "" || first.ID != replay.ID {
		t.Fatal("模板创建请求未去重")
	}
	f.request(t, http.MethodPatch, base+"/templates/"+first.ID, f.tokens["reviewer"], input, http.StatusForbidden)
	f.request(t, http.MethodPatch, base+"/templates/"+first.ID, f.tokens["operator"], map[string]any{"name": "模板 HTTP", "title": "标题", "body": "正文", "expectedUpdatedAt": first.UpdatedAt.Add(time.Nanosecond)}, http.StatusConflict)
	f.request(t, http.MethodPost, base+"/broadcast", f.tokens["operator"], map[string]any{"title": "坏路径", "body": "正文", "link": "//outside.invalid"}, http.StatusBadRequest)
	broadcast := cmsHTTPData[app.NotificationBroadcast](t, f.request(t, http.MethodPost, base+"/broadcast", f.tokens["operator"], map[string]any{"templateId": first.ID, "audience": "selected", "userIds": []string{f.user.ID}, "scheduledAt": time.Now().Add(time.Hour), "requestKey": "http-broadcast-request-test"}, http.StatusCreated))
	if broadcast.Status != "scheduled" || broadcast.SentAt != nil {
		t.Fatal("排期请求提前发送")
	}
	path := base + "/broadcasts/" + broadcast.ID + "/cancel"
	f.request(t, http.MethodPost, path, f.tokens["operator"], map[string]any{"reason": "取消测试", "expectedUpdatedAt": broadcast.UpdatedAt.Add(time.Nanosecond)}, http.StatusConflict)
	f.request(t, http.MethodPost, path, f.tokens["operator"], map[string]any{"reason": "取消测试", "expectedUpdatedAt": broadcast.UpdatedAt}, http.StatusOK)
}
