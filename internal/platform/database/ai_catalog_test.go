package database

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openConfigurationFixture(t *testing.T) (*StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	store, connection, body := openDirectoryFixture(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	recent := at.Add(time.Hour + 55*time.Nanosecond)
	body["providers"] = map[string]*ai.Provider{"catalog-provider": {ID: "catalog-provider", Name: "原配置供应商", Kind: "text", BaseURL: "gateway://text", Status: "healthy", Priority: 2, Capacity: 12, Models: nil, LastCheckedAt: at, CircuitState: "open", CircuitFailures: 3, CircuitOpenedAt: &at, CircuitRetryAt: &recent}}
	body["models"] = map[string]*ai.ModelInfo{}
	body["voices"] = map[string]ai.VoiceOption{"voice-a": {ID: "voice-a", Name: "原音色", Description: "原音色说明", Gender: "女", Age: "青年", Style: "温柔", PreviewText: "原试听文本", CopyrightFileURL: "https://catalog.invalid/voice-rights.pdf", ProviderVoiceID: "original-voice", Premium: true, Enabled: true}, "voice-disabled": {ID: "voice-disabled", Name: "停用音色"}}
	body["music"] = map[string]ai.MusicOption{"music-a": {ID: "music-a", Title: "原音乐", Mood: "轻柔", Duration: 127, Tags: nil, Copyright: "原授权记录", CopyrightFileURL: "https://catalog.invalid/music-rights.pdf", ProviderTrackID: "original-track", PreviewURL: "https://catalog.invalid/music.mp3", Premium: true, Enabled: true}}
	body["styles"] = map[string]ai.StyleOption{"style-a": {ID: "style-a", Name: "原画风", Category: "原分类", Prompt: "保留原画风提示词", PreviewURL: "https://catalog.invalid/style.png", Tags: []string{"原标签"}, Version: 7, Enabled: true}}
	body["presets"] = map[string]*ai.Preset{"official-a": {ID: "official-a", Name: "原官方模板", Description: "原官方说明", Prompt: "原官方提示词", Official: true, CreatedAt: at}, "personal-a": {ID: "personal-a", OwnerID: "owner", Name: "本人预设", Description: "本人说明", Prompt: "private-owner-prompt", ToolKey: "text-story", LastUsedAt: &recent, CreatedAt: at}, "personal-foreign": {ID: "personal-foreign", OwnerID: "teacher", Name: "他人预设", Prompt: "private-foreign-prompt", CreatedAt: at}}
	if err := store.Save(context.Background(), 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	return store, connection, body
}

func TestAIConfigurationCurrentFieldsOriginalPrecisionAndPresetPrivacy(t *testing.T) {
	store, connection, body := openConfigurationFixture(t)
	ctx := context.Background()
	admin := identity.Actor{AdminID: "admin", Role: "finance", TokenID: "admin-session-access"}
	user := identity.Actor{UserID: "owner", Role: "stale-role", TokenID: "user-session-access"}
	providers, err := store.LoadAdminProviderCatalog(ctx, admin)
	original := body["providers"].(map[string]*ai.Provider)["catalog-provider"]
	if err != nil || len(providers.Providers) != 1 || !reflect.DeepEqual(providers.Providers[0], *original) {
		t.Fatal("供应商目录丢失原精度、空切片或熔断字段", providers, err)
	}
	catalog, err := store.LoadAdminCreativeCatalog(ctx, admin)
	if err != nil || len(catalog.Voices) != 2 || len(catalog.Music) != 1 || catalog.Music[0].Duration != 127 || catalog.Music[0].Tags != nil || catalog.Music[0].Copyright != "原授权记录" || catalog.Styles[0].Prompt != "保留原画风提示词" || catalog.Styles[0].Version != 7 {
		t.Fatal("创作目录没有完整保留业务字段", catalog, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE voice_catalog SET name='当前 SQL 音色' WHERE id='voice-a'; UPDATE style_catalog SET prompt='当前 SQL 画风' WHERE id='style-a'`); err != nil {
		t.Fatal(err)
	}
	latest, err := (&StateStore{pool: store.pool}).LoadCreativeCatalog(ctx, user)
	if err != nil || len(latest.Voices) != 1 || latest.Voices[0].Name != "当前 SQL 音色" || latest.Styles[0].Prompt != "当前 SQL 画风" {
		t.Fatal("创作者目录读取旧缓存或公开停用配置", latest, err)
	}
	rows, err := store.LoadPresets(ctx, user)
	if err != nil || len(rows) != 2 || rows[0].ID != "personal-a" || !rows[0].CreatedAt.Equal(body["presets"].(map[string]*ai.Preset)["personal-a"].CreatedAt) || !rows[0].LastUsedAt.Equal(*body["presets"].(map[string]*ai.Preset)["personal-a"].LastUsedAt) {
		t.Fatal("预设范围、最近使用排序或原时间错误", rows, err)
	}
	encoded, _ := json.Marshal(rows)
	if strings.Contains(string(encoded), "private-foreign-prompt") || strings.Contains(string(encoded), "source_timestamps") {
		t.Fatal("个人预设包含他人提示词或内部时间元数据")
	}
	official, err := store.LoadAdminOfficialPresets(ctx, admin)
	if err != nil || len(official) != 1 || official[0].ID != "official-a" {
		t.Fatal("平台官方模板包含个人预设", official, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadPresets(ctx, user); err == nil {
		t.Fatal("撤销用户会话仍可读取私有预设")
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='finance' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadAdminCreativeCatalog(ctx, admin); err == nil {
		t.Fatal("管理员当前权限变化没有关闭配置访问")
	}
}

func TestAIConfigurationCatalogReadOnlyNonSuperuserRLS(t *testing.T) {
	store, connection, _ := openConfigurationFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_configuration"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("configuration role cleanup failed")
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET search_path TO `+pgx.Identifier{schema}.Sanitize()+`,public; SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var superuser, bypass bool
	if err := pool.QueryRow(ctx, `SELECT rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user`).Scan(&superuser, &bypass); err != nil || superuser || bypass {
		t.Fatal("配置夹具仍绕过 RLS", err)
	}
	limited := &StateStore{pool: pool}
	admin := identity.Actor{AdminID: "admin", TokenID: "admin-session-access"}
	if catalog, err := limited.LoadAdminCreativeCatalog(ctx, admin); err != nil || len(catalog.Voices) != 2 {
		t.Fatal("真实 RLS 下平台配置不完整", catalog, err)
	}
	if catalog, err := limited.LoadAdminProviderCatalog(ctx, admin); err != nil || len(catalog.Providers) != 1 {
		t.Fatal("真实 RLS 下供应商配置不可读", catalog, err)
	}
	if rows, err := limited.LoadPresets(ctx, identity.Actor{UserID: "owner", TokenID: "user-session-access"}); err != nil || len(rows) != 2 {
		t.Fatal("真实 RLS 下个人与官方预设范围错误", rows, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','ai',true)`); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"ai_providers", "ai_models", "voice_catalog", "music_catalog", "style_catalog", "tool_presets"} {
		if result, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()); err != nil || result.RowsAffected() != 0 {
			t.Fatal("配置读取策略允许删除业务数据", table, err)
		}
	}
}

func TestAIConfigurationProjectionRollbackAndConflictingInitialData(t *testing.T) {
	store, connection, body := openConfigurationFixture(t)
	ctx := context.Background()
	voices := body["voices"].(map[string]ai.VoiceOption)
	voice := voices["voice-a"]
	voice.Name = "待提交新音色"
	voices[voice.ID] = voice
	styles := body["styles"].(map[string]ai.StyleOption)
	style := styles["style-a"]
	style.Version++
	styles[style.ID] = style
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_configuration_style() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'configuration fixture rollback'; END $$; CREATE TRIGGER reject_configuration_style BEFORE UPDATE ON style_catalog FOR EACH ROW EXECUTE FUNCTION reject_configuration_style()`); err != nil {
		t.Fatal(err)
	}
	beforeRevision, _ := store.Revision()
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("配置故障没有拒绝整个候选提交")
	}
	var name string
	var version int
	var revision int64
	if err := connection.QueryRow(ctx, `SELECT v.name,a.version,s.state_revision FROM voice_catalog v,style_catalog a,application_state s WHERE v.id='voice-a' AND a.id='style-a' AND s.id='default'`).Scan(&name, &version, &revision); err != nil || name != "原音色" || version != 7 || revision != beforeRevision {
		t.Fatal("配置写入失败后留下部分关系字段或快照版本", name, version, revision, err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_configuration_style ON style_catalog; UPDATE application_state SET ai_configuration_projection_version=0 WHERE id='default'`); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("首次回填覆盖了已有 SQL 差异")
	}
	if _, err := connection.Exec(ctx, `INSERT INTO voice_catalog SELECT 'configuration-unmatched',name,description,gender,age,style,preview_text,copyright_file_url,provider_voice_id,premium,enabled FROM voice_catalog WHERE id='voice-a'`); err != nil {
		t.Fatal(err)
	}
	body["voices"] = map[string]ai.VoiceOption{}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("空目录回填没有检测 SQL 中已有的额外记录")
	}
}

func TestAIConfigurationMigrationRoundTripAndDowngradeDataGuard(t *testing.T) {
	store, connection, body := openConfigurationFixture(t)
	ctx := context.Background()
	source, err := os.ReadFile("../../../db/migrations/000064_ai_creative_catalog.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(source), "-- +goose Down")
	if len(parts) != 2 {
		t.Fatal("配置迁移缺少明确的降级段")
	}
	down := parts[1]
	up, err := ParseUp(string(source))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, down); err != nil {
		t.Fatal("已有兼容快照的配置不能安全降级", err)
	}
	if _, err := connection.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("配置重新回填失败", err)
	}
	if rows, err := store.LoadPresets(ctx, identity.Actor{UserID: "owner", TokenID: "user-session-access"}); err != nil || len(rows) != 2 || !rows[0].CreatedAt.Equal(body["presets"].(map[string]*ai.Preset)["personal-a"].CreatedAt) {
		t.Fatal("迁移往返丢失预设原精度", rows, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE music_catalog SET title='独立 SQL 新音乐' WHERE id='music-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, down); err == nil {
		t.Fatal("降级丢弃了快照之外的当前音乐字段")
	}
	var title string
	if err := connection.QueryRow(ctx, `SELECT title FROM music_catalog WHERE id='music-a'`).Scan(&title); err != nil || title != "独立 SQL 新音乐" {
		t.Fatal("失败的迁移降级没有保留当前数据", title, err)
	}
}
