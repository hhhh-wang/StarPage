package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func configurationHTTPAdmins(t *testing.T, first *cmsHTTPFixture, roles ...string) map[string]app.AdminSession {
	t.Helper()
	ctx := context.Background()
	root := identity.Actor{}
	for _, account := range first.service.AdminAccounts() {
		if account.Admin.Role == "super_admin" {
			root.AdminID = account.Admin.ID
			break
		}
	}
	password := postgresHTTPSecret(t)
	func() {
		release, err := first.service.BeginStateMutation(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		for _, role := range roles {
			if _, err := first.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "configuration-http-" + role, DisplayName: "配置验证 " + role, Role: role, Password: password, Reason: "隔离配置路由验证"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := first.service.Persist(ctx); err != nil {
			t.Fatal(err)
		}
	}()
	result := map[string]app.AdminSession{}
	for _, role := range roles {
		result[role] = cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: "configuration-http-" + role, Password: password}, http.StatusOK))
	}
	return result
}

func TestPostgresHTTPConfigurationCurrentCatalogsPrivacyAndRollback(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	admins := configurationHTTPAdmins(t, first, "operator", "finance")
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "7", Password: postgresHTTPSecret(t), Nickname: "配置路由作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	personal := cmsHTTPData[ai.Preset](t, first.request(t, http.MethodPost, "/api/v1/presets", author.AccessToken, map[string]any{"name": "本人配置预设", "prompt": "private-configuration-user-prompt"}, http.StatusCreated))
	used := cmsHTTPData[ai.Preset](t, first.request(t, http.MethodPost, "/api/v1/presets/"+personal.ID+"/use", author.AccessToken, nil, http.StatusOK))
	response := replica.request(t, http.MethodGet, "/api/v1/presets", author.AccessToken, nil, http.StatusOK)
	rows := cmsHTTPData[[]ai.Preset](t, response)
	if len(rows) == 0 || rows[0].ID != personal.ID || rows[0].LastUsedAt == nil || !rows[0].LastUsedAt.Equal(*used.LastUsedAt) || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("新增/使用预设没有提交关系字段或旧实例返回原缓存")
	}
	first.request(t, http.MethodPost, "/api/v1/presets", author.AccessToken, map[string]any{"name": strings.Repeat("字", 41), "prompt": "超过名称上限"}, http.StatusBadRequest)
	official := cmsHTTPData[ai.Preset](t, first.request(t, http.MethodPost, "/api/admin/v1/ai/presets", admins["operator"].AccessToken, ai.Preset{Name: "关系表官方模板", Prompt: "原官方模板正文"}, http.StatusOK))
	response = replica.request(t, http.MethodGet, "/api/admin/v1/ai/presets", admins["operator"].AccessToken, nil, http.StatusOK)
	rows = cmsHTTPData[[]ai.Preset](t, response)
	found := false
	for _, row := range rows {
		found = found || row.ID == official.ID
	}
	if !found || strings.Contains(response.Body.String(), "private-configuration-user-prompt") {
		t.Fatal("官方模板读取旧缓存或暴露个人提示词")
	}
	other := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "8", Password: postgresHTTPSecret(t), Nickname: "其他配置作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	response = replica.request(t, http.MethodGet, "/api/v1/presets", other.AccessToken, nil, http.StatusOK)
	if strings.Contains(response.Body.String(), "private-configuration-user-prompt") {
		t.Fatal("个人预设跨账号泄露")
	}
	providerResponse := replica.request(t, http.MethodGet, "/api/admin/v1/ai/providers", admins["operator"].AccessToken, nil, http.StatusOK)
	providers := cmsHTTPData[ai.ProviderCatalog](t, providerResponse)
	if len(providers.Providers) == 0 {
		t.Fatal("隔离数据库缺少配置供应商")
	}
	if _, err := connection.Exec(ctx, `UPDATE ai_providers SET name='当前配置供应商',config=config||'{"privateValidationMarker":"private-configuration-provider-marker"}'::jsonb WHERE id=$1`, providers.Providers[0].ID); err != nil {
		t.Fatal(err)
	}
	providerResponse = replica.request(t, http.MethodGet, "/api/admin/v1/ai/providers", admins["operator"].AccessToken, nil, http.StatusOK)
	providers = cmsHTTPData[ai.ProviderCatalog](t, providerResponse)
	if providers.Providers[0].Name != "当前配置供应商" || strings.Contains(providerResponse.Body.String(), "private-configuration-provider-marker") || providerResponse.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("供应商读取旧缓存、泄露配置或没有禁止缓存")
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/ai/models", admins["operator"].AccessToken, nil, http.StatusOK)
	catalog := cmsHTTPData[ai.CreativeCatalog](t, replica.request(t, http.MethodGet, "/api/admin/v1/ai/catalog", admins["operator"].AccessToken, nil, http.StatusOK))
	if len(catalog.Voices) == 0 || len(catalog.Music) == 0 || len(catalog.Styles) == 0 {
		t.Fatal("创作目录没有完整关系数据")
	}
	if _, err := connection.Exec(ctx, `UPDATE voice_catalog SET name='当前可用音色' WHERE id=$1`, catalog.Voices[0].ID); err != nil {
		t.Fatal(err)
	}
	voices := cmsHTTPData[[]ai.VoiceOption](t, replica.request(t, http.MethodGet, "/api/v1/catalog/voices", author.AccessToken, nil, http.StatusOK))
	if len(voices) == 0 || voices[0].Name != "当前可用音色" {
		t.Fatal("创作者音色没有读取最新关系数据")
	}
	for _, path := range []string{"/api/admin/v1/ai/providers", "/api/admin/v1/ai/models", "/api/admin/v1/ai/catalog", "/api/admin/v1/ai/presets"} {
		replica.request(t, http.MethodGet, path, admins["finance"].AccessToken, nil, http.StatusForbidden)
		replica.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusUnauthorized)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_http_configuration_preset() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated preset rollback'; END $$; CREATE TRIGGER reject_http_configuration_preset BEFORE INSERT ON tool_presets FOR EACH ROW EXECUTE FUNCTION reject_http_configuration_preset()`); err != nil {
		t.Fatal(err)
	}
	first.request(t, http.MethodPost, "/api/v1/presets", author.AccessToken, map[string]any{"name": "需要回滚的个人预设", "prompt": "configuration-rolled-back-prompt"}, http.StatusServiceUnavailable)
	response = replica.request(t, http.MethodGet, "/api/v1/presets", author.AccessToken, nil, http.StatusOK)
	if strings.Contains(response.Body.String(), "configuration-rolled-back-prompt") {
		t.Fatal("失败的个人预设仍进入已提交读取")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_http_configuration_preset ON tool_presets; ALTER TABLE voice_catalog RENAME TO configuration_http_unavailable`); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ path, token string }{{"/api/admin/v1/ai/catalog", admins["operator"].AccessToken}, {"/api/v1/catalog/voices", author.AccessToken}, {"/api/v1/catalog/music", author.AccessToken}, {"/api/v1/catalog/styles", author.AccessToken}} {
		failed := replica.request(t, http.MethodGet, entry.path, entry.token, nil, http.StatusServiceUnavailable)
		var envelope struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code != 1507 || strings.Contains(failed.Body.String(), "SELECT") || strings.Contains(failed.Body.String(), "configuration_http_unavailable") {
			t.Fatal("配置读取故障回退旧缓存、机器码错误或暴露内部查询", entry.path, err)
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE configuration_http_unavailable RENAME TO voice_catalog`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE user_id=$1`, author.User.ID); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, "/api/v1/presets", author.AccessToken, nil, http.StatusUnauthorized)
}
