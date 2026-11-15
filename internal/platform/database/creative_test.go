package database

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
)

func creativeFixtureBody(t *testing.T) map[string]any {
	t.Helper()
	body, _ := identityFixtureBody(t)
	at := time.Date(2026, 2, 3, 4, 5, 6, 123456789, time.UTC)
	accepted := at.Add(time.Minute)
	body["works"] = map[string]*content.Work{
		"video-work":   {ID: "video-work", OwnerID: "owner", OwnerName: "隔离身份资料", Type: content.WorkTypeVideo, Title: "原视频作品", Ratio: "9:16", Status: content.StatusDraft, Tags: []string{}, CreatedAt: at, UpdatedAt: at},
		"card-work":    {ID: "card-work", OwnerID: "owner", OwnerName: "隔离身份资料", Type: content.WorkTypeCard, Title: "原卡牌作品", Ratio: "1:1", Status: content.StatusDraft, Tags: []string{}, CreatedAt: at, UpdatedAt: at},
		"foreign-work": {ID: "foreign-work", OwnerID: "foreign", OwnerName: "隔离身份资料", Type: content.WorkTypeVideo, Title: "其他作者草稿", Ratio: "16:9", Status: content.StatusDraft, Tags: []string{}, CreatedAt: at, UpdatedAt: at},
	}
	body["videos"] = map[string]*video.Project{"video-work": {
		WorkID: "video-work", OwnerID: "owner", Step: 3, Theme: "原视频主题", Genre: "原体裁", Script: "原脚本", Summary: "原摘要", Moral: "原寓意", Style: "原画风", Ratio: "9:16",
		Duration: 8.123456789, Voice: "原音色", MusicID: "original-music", MusicTitle: "原音乐", SubtitleStyle: "candy", SubtitleFontSize: 44, SubtitlePosition: "top",
		CoverTitle: "原封面标题", CoverSubtitle: "原封面副标题", CoverURL: "https://creative.invalid/cover.png", AgreementVersion: "original-agreement", AgreementAcceptedAt: &accepted,
		CreatedAt: at, UpdatedAt: at, Shots: []video.Shot{
			{ID: "shot-b", Index: 2, Title: "原第一镜", Narration: "原第一段旁白", Visual: "原第一幅画面", Prompt: "原第一提示", ImageURL: "https://creative.invalid/first.png", ClipURL: "https://creative.invalid/first.mp4", Duration: 4.123456789, Transition: "fade", TransitionDuration: 0.8, Subtitle: "原第一字幕", Status: video.ShotReady},
			{ID: "shot-a", Index: 1, Title: "原第二镜", Narration: "原第二段旁白", Visual: "原第二幅画面", Prompt: "原第二提示", ImageURL: "https://creative.invalid/second.png", Duration: 3.333333333, Transition: "none", TransitionDuration: 0.2, Subtitle: "原第二字幕", Status: video.ShotDraft},
		},
	}}
	theme := &cards.Theme{ID: "original-theme", Name: "原主题", Faction: "原阵营", Description: "原主题介绍", CoverURL: "https://creative.invalid/theme.png", Color: "#346873", Tags: []string{"原标签", "自然"}, Prompt: "原提示词", Version: 3, Enabled: false, CreatedAt: at, UpdatedAt: at}
	body["cardThemes"] = map[string]*cards.Theme{theme.ID: theme, "enabled-theme": {ID: "enabled-theme", Name: "启用主题", Color: "#8A5A44", Tags: []string{}, Version: 1, Enabled: true, CreatedAt: at, UpdatedAt: at}}
	snapshot := *theme
	snapshot.Version = 2
	body["cardThemeVersions"] = map[string][]*cards.ThemeVersion{theme.ID: {{ID: "original-theme-version", ThemeID: theme.ID, Version: 2, Snapshot: snapshot, CreatedAt: at.Add(-time.Hour)}}}
	body["cardSets"] = map[string]*cards.Set{"card-work": {ID: "card-work", WorkID: "card-work", OwnerID: "owner", ThemeID: theme.ID, Name: "原套组", Description: "原套组说明", Mode: "custom", CardCount: 2, Step: 3, CreatedAt: at, UpdatedAt: at}}
	body["cardsById"] = map[string]*cards.Card{
		"card-b": {ID: "card-b", SetID: "card-work", OwnerID: "owner", Index: 2, Type: cards.TypeRole, Name: "原角色卡", Title: "原副标题", Rarity: "SSR", Role: "原定位", Cost: 12, Attack: 30, Health: 40, Element: "原属性", SkillName: "原技能", SkillDescription: "原技能描述", Backstory: "原背景", ImageURL: "https://creative.invalid/card-b.png", BackColor: "#346873", BackText: "原卡背", Status: "ready", CreatedAt: at, UpdatedAt: at},
		"card-a": {ID: "card-a", SetID: "card-work", OwnerID: "owner", Index: 1, Type: cards.TypeItem, Name: "原道具卡", Rarity: "R", BackColor: "#8A5A44", Status: "draft", CreatedAt: at, UpdatedAt: at},
	}
	return body
}

func openCreativeFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn, map[string]any) {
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
	body := creativeFixtureBody(t)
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
	return writer, reader, connection, body
}

func TestCreativeRepositoryPreservesFullSourceOrderingAndPrecision(t *testing.T) {
	_, reader, _, body := openCreativeFixture(t)
	ctx := context.Background()
	expected := body["videos"].(map[string]*video.Project)["video-work"]
	project, err := reader.LoadVideoProject(ctx, "owner", "video-work")
	if err != nil || !reflect.DeepEqual(project, expected) {
		t.Fatal("视频字段、原顺序、时长或原时间未完整往返", project, err)
	}
	state, err := reader.LoadWorkState(ctx, "owner", "video-work")
	work := body["works"].(map[string]*content.Work)["video-work"]
	if err != nil || !reflect.DeepEqual(state.Video, expected) || !state.Work.UpdatedAt.Equal(work.UpdatedAt) {
		t.Fatal("作品与视频详细状态不是完整关系仓储读取", err)
	}
	project.Shots[0].Subtitle = "caller mutation"
	again, err := reader.LoadVideoProject(ctx, "owner", "video-work")
	if err != nil || !reflect.DeepEqual(again, expected) {
		t.Fatal("调用方改动污染了持久视频文档", err)
	}
	cardProject, err := reader.LoadCardProject(ctx, "owner", "card-work")
	set := body["cardSets"].(map[string]*cards.Set)["card-work"]
	cardValues := body["cardsById"].(map[string]*cards.Card)
	theme := body["cardThemes"].(map[string]*cards.Theme)[set.ThemeID]
	if err != nil || !reflect.DeepEqual(cardProject.Set, *set) || !reflect.DeepEqual(cardProject.Theme, *theme) || !reflect.DeepEqual(cardProject.Cards, []cards.Card{*cardValues["card-a"], *cardValues["card-b"]}) {
		t.Fatal("卡面完整字段、停用主题或原时间丢失", err)
	}
	cardState, err := reader.LoadWorkState(ctx, "owner", "card-work")
	if err != nil || !reflect.DeepEqual(cardState.CardSet, cardProject) {
		t.Fatal("作品详情未使用完整卡牌关系仓储", err)
	}
	if values, err := reader.LoadCardThemes(ctx); err != nil || len(values) != 1 || values[0].ID != "enabled-theme" {
		t.Fatal("用户主题目录暴露停用主题", err)
	}
	actor := identity.Actor{AdminID: "admin", Role: "finance"}
	if values, err := reader.LoadAdminCardThemes(ctx, actor); err != nil || len(values) != 2 {
		t.Fatal("平台目录没有按当前 SQL 权限读取完整主题", err)
	}
	versions, err := reader.LoadCardThemeVersions(ctx, actor, theme.ID)
	if err != nil || len(versions) != 1 || !reflect.DeepEqual(versions[0], *body["cardThemeVersions"].(map[string][]*cards.ThemeVersion)[theme.ID][0]) {
		t.Fatal("原主题历史标识、正文或时间未保留", err)
	}
	if _, err := reader.LoadVideoProject(ctx, "foreign", "video-work"); err == nil {
		t.Fatal("其他作者读取了视频私有草稿")
	}
	if _, err := reader.LoadCardProject(ctx, "foreign", "card-work"); err == nil {
		t.Fatal("其他作者读取了卡牌私有草稿")
	}
}

func TestCreativeProjectionReorderChildFailureAndUnknownHistoryRemainAtomic(t *testing.T) {
	writer, reader, connection, body := openCreativeFixture(t)
	ctx := context.Background()
	project := body["videos"].(map[string]*video.Project)["video-work"]
	project.Shots[0], project.Shots[1] = project.Shots[1], project.Shots[0]
	project.Shots[0].Index, project.Shots[1].Index = 1, 2
	project.UpdatedAt = project.UpdatedAt.Add(time.Second)
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("镜头互换被中间顺序唯一约束阻断", err)
	}
	if result, err := reader.LoadVideoProject(ctx, "owner", "video-work"); err != nil || !reflect.DeepEqual(result, project) {
		t.Fatal("重排的原镜头标识、内容或顺序改变", err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_creative_card() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated card failure'; END $$;CREATE TRIGGER fail_creative_card BEFORE UPDATE ON cards FOR EACH ROW EXECUTE FUNCTION fail_creative_card()`); err != nil {
		t.Fatal(err)
	}
	body["cardSets"].(map[string]*cards.Set)["card-work"].Name = "candidate set"
	body["cardsById"].(map[string]*cards.Card)["card-b"].SkillDescription = "candidate card"
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("卡面故障没有传播")
	}
	if result, err := reader.LoadCardProject(ctx, "owner", "card-work"); err != nil || result.Set.Name != "原套组" || result.Cards[1].SkillDescription != "原技能描述" {
		t.Fatal("子记录失败仍确认了套组或卡面", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_creative_card ON cards`); err != nil {
		t.Fatal(err)
	}
	delete(body["cardThemeVersions"].(map[string][]*cards.ThemeVersion), "original-theme")
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if values, err := reader.LoadCardThemeVersions(ctx, identity.Actor{AdminID: "admin"}, "original-theme"); err != nil || len(values) != 1 || values[0].ID != "original-theme-version" {
		t.Fatal("缓存裁剪删除了 SQL 中的旧主题历史", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE card_theme_versions SET snapshot='{}' WHERE id='original-theme-version'`); err == nil {
		t.Fatal("SQL 可以改写原主题历史")
	}
}

func TestCreativeRLSDeniesAnonymousForeignWritesAndHistoryAccess(t *testing.T) {
	_, _, connection, _ := openCreativeFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_creative"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS;GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`;GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`;DROP ROLE `+role); err != nil {
			t.Error("creative role cleanup failed")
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
	for _, userID := range []string{"", "foreign", "owner"} {
		if err := setOwnerContext(ctx, tx, userID, ""); err != nil {
			t.Fatal(err)
		}
		var projects, shots, sets, cardCount, themes, versions int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM video_projects),(SELECT count(*) FROM video_shots),(SELECT count(*) FROM card_sets),(SELECT count(*) FROM cards),(SELECT count(*) FROM card_themes),(SELECT count(*) FROM card_theme_versions)`).Scan(&projects, &shots, &sets, &cardCount, &themes, &versions); err != nil {
			t.Fatal(err)
		}
		if userID == "owner" {
			if projects != 1 || shots != 2 || sets != 1 || cardCount != 2 || themes != 2 || versions != 0 {
				t.Fatal("作者读取缺少自己的项目或暴露了平台历史", projects, shots, sets, cardCount, themes, versions)
			}
		} else if projects != 0 || shots != 0 || sets != 0 || cardCount != 0 || themes != 1 || versions != 0 {
			t.Fatal("匿名或其他作者越过创作数据边界", userID, projects, shots, sets, cardCount, themes, versions)
		}
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT foreign_video`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO video_projects(work_id,owner_id) VALUES('foreign-work','owner')`); err == nil {
		t.Fatal("作者可以把其他作者作品挂为自己的视频项目")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT foreign_video`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','creative',true)`); err != nil {
		t.Fatal(err)
	}
	var versions int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM card_theme_versions`).Scan(&versions); err != nil || versions != 1 {
		t.Fatal("平台只读权限没有包含历史", err)
	}
	if command, err := tx.Exec(ctx, `UPDATE card_themes SET name='forged' WHERE id='enabled-theme'`); err != nil || command.RowsAffected() != 0 {
		t.Fatal("平台只读范围获得了主题写权限", err)
	}
}

func TestCreativeProjectionInitialConflictAndDowngradePreserveSavedData(t *testing.T) {
	writer, _, connection, body := openCreativeFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `UPDATE application_state SET creative_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	body["videos"].(map[string]*video.Project)["video-work"].Script = "candidate overwrite"
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("首次回填覆盖了已有视频正文")
	}
	var script string
	if err := connection.QueryRow(ctx, `SELECT script FROM video_projects WHERE work_id='video-work'`).Scan(&script); err != nil || script != "原脚本" {
		t.Fatal("冲突回填改变了原 SQL 内容", err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000055_creative_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级删除了已有原时长、顺序或主题历史")
	}
}

func TestCreativeMigrationEmptyDowngradeAndUpgrade(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	migration, err := os.ReadFile("../../../db/migrations/000055_creative_repository.sql")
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
		t.Fatal("空数据创作迁移无法降级", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal("空数据降级后无法重新升级", err)
	}
}

func TestCreativeThemeHistoryProtectsAssetsAndGeneratedFilesAfterCacheTrim(t *testing.T) {
	writer, _, connection, body := openCreativeFixture(t)
	ctx := context.Background()
	const assetURL = "https://creative.invalid/old-theme-art.png"
	history := body["cardThemeVersions"].(map[string][]*cards.ThemeVersion)["original-theme"][0]
	history.ID = "theme-art-version"
	history.Snapshot.CoverURL = assetURL
	body["assets"] = map[string]storedMediaAsset{"theme-art": {Asset: media.Asset{ID: "theme-art", OwnerID: "owner", Name: "历史主题图", URL: assetURL, MimeType: "image/png", Size: 12, Kind: media.KindImage, Status: "ready", CreatedAt: time.Now().UTC()}, StorageKey: "isolated-theme-art.png"}}
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	delete(body["cardThemeVersions"].(map[string][]*cards.ThemeVersion), "original-theme")
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	refs, err := writer.LoadAssetReferences(ctx, "owner", "theme-art")
	if err != nil || len(refs) == 0 {
		t.Fatal("仅在 SQL 中的主题历史没有保护素材", err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true)`); err != nil {
		t.Fatal(err)
	}
	if referenced, err := generatedFileHasHistoricalReference(ctx, tx, media.GeneratedFile{ResourceID: "theme-art", URL: assetURL}); err != nil || !referenced {
		t.Fatal("文件清理没有核对 SQL 主题历史", err)
	}
}

func TestCreativeProjectionKeepsEmptySourceAndRecycledDataDistinct(t *testing.T) {
	writer, reader, _, body := openCreativeFixture(t)
	ctx := context.Background()
	project := body["videos"].(map[string]*video.Project)["video-work"]
	project.Shots = nil
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if value, err := reader.LoadVideoProject(ctx, "owner", "video-work"); err != nil || value.Shots != nil {
		t.Fatal("原未知镜头列表被补造为空列表", err)
	}
	project.Shots = []video.Shot{}
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if value, err := reader.LoadVideoProject(ctx, "owner", "video-work"); err != nil || value.Shots == nil || len(value.Shots) != 0 {
		t.Fatal("原显式空镜头列表被改为未知", err)
	}
	deleted := time.Now().UTC()
	body["works"].(map[string]*content.Work)["video-work"].DeletedAt = &deleted
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadVideoProject(ctx, "owner", "video-work"); err == nil {
		t.Fatal("已进入回收站的视频仍从编辑路由读取")
	}
	body["works"].(map[string]*content.Work)["video-work"].DeletedAt = nil
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadVideoProject(ctx, "owner", "video-work"); err != nil {
		t.Fatal("恢复作品丢失了原视频结构", err)
	}
}

func TestCreativeProjectionCardReorderAndWorkDeletionPreserveHistory(t *testing.T) {
	writer, reader, connection, body := openCreativeFixture(t)
	ctx := context.Background()
	values := body["cardsById"].(map[string]*cards.Card)
	values["card-a"].Index, values["card-b"].Index = 2, 1
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("卡面重排被中间唯一约束阻断", err)
	}
	if value, err := reader.LoadCardProject(ctx, "owner", "card-work"); err != nil || value.Cards[0].ID != "card-b" {
		t.Fatal("卡面重排未保留原标识", err)
	}
	delete(values, "card-a")
	delete(values, "card-b")
	delete(body["cardSets"].(map[string]*cards.Set), "card-work")
	delete(body["works"].(map[string]*content.Work), "card-work")
	delete(body["videos"].(map[string]*video.Project), "video-work")
	delete(body["works"].(map[string]*content.Work), "video-work")
	delete(body["cardThemes"].(map[string]*cards.Theme), "original-theme")
	delete(body["cardThemeVersions"].(map[string][]*cards.ThemeVersion), "original-theme")
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("删除创作项目的领域顺序没有完成", err)
	}
	var videos, shots, sets, cardCount, history int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM video_projects),(SELECT count(*) FROM video_shots),(SELECT count(*) FROM card_sets),(SELECT count(*) FROM cards),(SELECT count(*) FROM card_theme_versions)`).Scan(&videos, &shots, &sets, &cardCount, &history); err != nil || videos != 0 || shots != 0 || sets != 0 || cardCount != 0 || history != 1 {
		t.Fatal("删除项目残留当前内容或丢失不可变历史", videos, shots, sets, cardCount, history, err)
	}
}

func TestCreativeProjectionRejectsConflictingNewFieldsDuringRepeatedBackfill(t *testing.T) {
	for _, field := range []string{"themeEnabled", "themeVersion", "transitionDuration"} {
		t.Run(field, func(t *testing.T) {
			writer, _, connection, body := openCreativeFixture(t)
			ctx := context.Background()
			if _, err := connection.Exec(ctx, `UPDATE application_state SET creative_projection_version=0`); err != nil {
				t.Fatal(err)
			}
			theme := body["cardThemes"].(map[string]*cards.Theme)["enabled-theme"]
			switch field {
			case "themeEnabled":
				theme.Enabled = false
			case "themeVersion":
				theme.Version = 2
			case "transitionDuration":
				body["videos"].(map[string]*video.Project)["video-work"].Shots[0].TransitionDuration = 0.5
			}
			if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
				t.Fatal("新字段的可追溯 SQL 差异被当作旧默认值覆盖")
			}
		})
	}
}

func TestCreativePlatformReadUsesCurrentDatabasePermission(t *testing.T) {
	_, reader, connection, _ := openCreativeFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "super_admin"}
	if _, err := reader.LoadAdminCardThemes(ctx, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='reviewer' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadAdminCardThemes(ctx, actor); err == nil {
		t.Fatal("旧或伪造管理员角色绕过了当前 SQL 权限")
	}
	if _, err := reader.LoadCardThemeVersions(ctx, actor, "original-theme"); err == nil {
		t.Fatal("旧权限继续读取平台主题历史")
	}
}

func TestCreativeProjectionRejectsMovingExistingCardToAnotherOwner(t *testing.T) {
	writer, _, connection, body := openCreativeFixture(t)
	ctx := context.Background()
	at := time.Now().UTC()
	body["works"].(map[string]*content.Work)["foreign-card-work"] = &content.Work{ID: "foreign-card-work", OwnerID: "foreign", OwnerName: "隔离身份资料", Type: content.WorkTypeCard, Title: "其他作者卡牌", Ratio: "1:1", Status: content.StatusDraft, Tags: []string{}, CreatedAt: at, UpdatedAt: at}
	body["cardSets"].(map[string]*cards.Set)["foreign-card-work"] = &cards.Set{ID: "foreign-card-work", WorkID: "foreign-card-work", OwnerID: "foreign", ThemeID: "original-theme", Name: "其他作者套组", Mode: "custom", CardCount: 1, Step: 2, CreatedAt: at, UpdatedAt: at}
	value := body["cardsById"].(map[string]*cards.Card)["card-b"]
	value.OwnerID, value.SetID = "foreign", "foreign-card-work"
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("既有卡牌可以被重新归属到其他作者套组")
	}
	var ownerID, setID string
	if err := connection.QueryRow(ctx, `SELECT owner_id,set_id FROM cards WHERE id='card-b'`).Scan(&ownerID, &setID); err != nil || ownerID != "owner" || setID != "card-work" {
		t.Fatal("归属失败改变了原卡牌身份", err)
	}
}
