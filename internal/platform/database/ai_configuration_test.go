package database

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestConfigurationProviderCatalogReadsCurrentFieldsWithoutPrivateConfig(t *testing.T) {
	store, connection, body := openDirectoryFixture(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	body["providers"] = map[string]*ai.Provider{"configuration-provider": {ID: "configuration-provider", Name: "原模型网关", Kind: "text", BaseURL: "gateway://text", Status: "healthy", Priority: 2, Capacity: 10, Models: []string{"configuration-model"}, KeyConfigured: true, LastCheckedAt: now}}
	body["models"] = map[string]*ai.ModelInfo{"configuration-model": {ID: "configuration-model", ProviderID: "configuration-provider", Name: "原映射模型", Capabilities: []string{ai.CapText}, Enabled: true, Weight: 100, UpstreamCostMicros: 123}}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE ai_providers SET name='当前 SQL 网关',config=config||'{"privateValidationMarker":"configuration-private-marker","circuitState":"open","circuitFailures":2}'::jsonb WHERE id='configuration-provider'`); err != nil {
		t.Fatal(err)
	}
	actor := identity.Actor{AdminID: "admin", Role: "finance", TokenID: "admin-session-access"}
	catalog, err := store.LoadAdminProviderCatalog(ctx, actor)
	if err != nil || len(catalog.Providers) != 1 || catalog.Providers[0].Name != "当前 SQL 网关" || catalog.Providers[0].CircuitState != "open" || len(catalog.Models) != 1 || catalog.Models[0].UpstreamCostMicros != 123 {
		t.Fatal("配置目录没有读取当前关系字段", catalog, err)
	}
	encoded, _ := json.Marshal(catalog)
	if strings.Contains(string(encoded), "configuration-private-marker") || strings.Contains(string(encoded), "privateValidationMarker") || strings.Contains(string(encoded), "api_key") {
		t.Fatal("供应商配置读取暴露了私有配置")
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='admin-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadAdminProviderCatalog(ctx, actor); err == nil {
		t.Fatal("撤销管理员仍可读取模型配置")
	}
}
