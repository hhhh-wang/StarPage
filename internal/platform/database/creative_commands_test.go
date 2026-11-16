package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
)

func prepareCreativeCommand(t *testing.T, store *StateStore, actor identity.Actor, input content.Command) (content.Command, content.CommandRuntime) {
	t.Helper()
	ctx := context.Background()
	plan, err := store.PrepareContentCommand(ctx, actor, input)
	if err != nil || plan == nil || plan.Result != nil {
		t.Fatal("创作命令没有取得当前SQL准备结果", err)
	}
	runtime := content.CommandRuntime{WorkUpdatedAt: plan.WorkUpdatedAt, CreativeVersions: plan.CreativeVersions}
	if plan.Artwork == nil {
		return plan.Command, runtime
	}
	id := idgen.New("img")
	body := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="960" height="1280"><rect width="960" height="1280" fill="#346873"/></svg>`)
	digest := sha256.Sum256(body)
	artwork := &content.CommandArtwork{ID: id, OwnerID: plan.Artwork.OwnerID, OrganizationID: plan.Artwork.OrganizationID, URL: "/artworks/" + id + ".svg", MimeType: "image/svg+xml", Hash: hex.EncodeToString(digest[:]), Size: int64(len(body)), CreatedAt: time.Now().UTC().Truncate(time.Microsecond), StorageKey: "state/artworks/" + id + ".svg"}
	file := media.GeneratedFile{StorageKey: artwork.StorageKey, Kind: "artwork", ResourceID: id, OwnerID: artwork.OwnerID, URL: artwork.URL, Hash: artwork.Hash, Size: artwork.Size}
	location := filepath.Join(t.TempDir(), "creative-cover.svg")
	if err := store.WriteGeneratedFile(ctx, file, func() error { return os.WriteFile(location, body, 0600) }); err != nil {
		t.Fatal("创作封面未经过实际受保护文件写入", err)
	}
	runtime.Artwork = artwork
	return plan.Command, runtime
}

func creativeCommandRows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := contentCommandRows(t, connection)
	for _, table := range []string{"card_themes", "card_theme_versions"} {
		var body string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&body); err != nil {
			t.Fatal(err)
		}
		result[table] = body
	}
	return result
}

func openCreativeCommandFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn) {
	t.Helper()
	writer, connection, _ := openDirectoryFixture(t)
	var schema string
	if err := connection.QueryRow(context.Background(), `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_") {
		t.Fatal("创作命令必须使用完整投影的隔离schema")
	}
	reader, err := OpenStateStore(context.Background(), connection.Config().ConnString(), schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	if _, _, err := reader.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return writer, reader, connection
}

func TestCreativeCommandsVideoCardCRUDOriginalAndExactSource(t *testing.T) {
	writer, reader, connection := openCreativeCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	createdVideoInput, videoRuntime := prepareCreativeCommand(t, writer, actor, content.Command{Operation: "create_video", RequestKey: "creative-create-video", Creative: &content.CreativeCommand{VideoInput: &video.CreateProjectInput{Theme: "记录原故事", Ratio: "9:16", AgreementAccepted: true}}})
	createdVideo, err := writer.ApplyContentCommand(ctx, actor, createdVideoInput, videoRuntime)
	if err != nil || createdVideo.Video == nil || createdVideo.Work.OwnerID != actor.UserID || createdVideo.Video.AgreementAcceptedAt == nil || createdVideo.Video.Shots == nil {
		t.Fatal("视频作品和协议没有一起提交", err)
	}
	videoSource, err := reader.LoadVideoProject(ctx, actor.UserID, "video-work")
	if err != nil {
		t.Fatal(err)
	}
	wrongTime := videoSource.UpdatedAt.Add(time.Nanosecond)
	unchanged := creativeCommandRows(t, connection)
	_, err = writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_video", RequestKey: "creative-old-nano", WorkID: "video-work", ExpectedUpdatedAt: &wrongTime, Creative: &content.CreativeCommand{VideoPatch: &video.PatchProjectInput{}}}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(unchanged, creativeCommandRows(t, connection)) {
		t.Fatal("同微秒不同纳秒的旧版本仍写入了内容")
	}
	shots := []video.Shot{videoSource.Shots[1], videoSource.Shots[0]}
	script := "当前SQL视频脚本"
	patchInput, patchRuntime := prepareCreativeCommand(t, writer, actor, content.Command{Operation: "patch_video", RequestKey: "creative-video-reorder", WorkID: "video-work", ExpectedUpdatedAt: &videoSource.UpdatedAt, Creative: &content.CreativeCommand{VideoPatch: &video.PatchProjectInput{Script: &script, Shots: &shots}}})
	patched, err := writer.ApplyContentCommand(ctx, actor, patchInput, patchRuntime)
	if err != nil || patched.Video.Script != script || patched.Video.Shots[0].ID != shots[0].ID || patched.Video.Shots[0].Index != 1 || patched.Video.Shots[1].Duration != shots[1].Duration || !patched.Video.CreatedAt.Equal(videoSource.CreatedAt) || patched.Video.AgreementVersion != videoSource.AgreementVersion {
		t.Fatal("真实镜头交换/原时长/协议/时间没有保留", err)
	}
	cardInput, cardRuntime := prepareCreativeCommand(t, writer, actor, content.Command{Operation: "create_card_set", RequestKey: "creative-create-set", Creative: &content.CreativeCommand{CardSetInput: &cards.CreateSetInput{ThemeID: "enabled-theme", CardCount: 6, Mode: "custom"}}})
	createdCards, err := writer.ApplyContentCommand(ctx, actor, cardInput, cardRuntime)
	if err != nil || createdCards.CardSet == nil || len(createdCards.CardSet.Cards) != 6 || createdCards.Work.PageCount != 6 || createdCards.CardSet.Cards[0].ImageURL != "" {
		t.Fatal("完整卡组未与作品一起创建", err)
	}
	setName := "原作者套组新名称"
	setResult, err := writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_card_set", RequestKey: "creative-set-patch", WorkID: createdCards.WorkID, ExpectedUpdatedAt: &createdCards.CardSet.Set.UpdatedAt, Creative: &content.CreativeCommand{CardSetPatch: &cards.PatchSetInput{Name: &setName}}}, content.CommandRuntime{})
	if err != nil || setResult.Work.Title != setName || setResult.CardSet.Set.Name != setName {
		t.Fatal("套组和作品名称没有一起更新", err)
	}
	card := setResult.CardSet.Cards[0]
	cardName, skill := "原卡面新名称", "保留字段技能"
	cardResult, err := writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_card", RequestKey: "creative-card-patch", WorkID: createdCards.WorkID, ExpectedUpdatedAt: &card.UpdatedAt, Creative: &content.CreativeCommand{CardID: card.ID, CardPatch: &cards.PatchCardInput{Name: &cardName, SkillName: &skill}}}, content.CommandRuntime{})
	if err != nil || cardResult.Card.Name != cardName || cardResult.Card.SkillName != skill || !cardResult.Card.CreatedAt.Equal(card.CreatedAt) || cardResult.Card.Rarity != card.Rarity {
		t.Fatal("卡面编辑没有保留原字段或源时间", err)
	}
	added, err := writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "add_card", RequestKey: "creative-card-add", WorkID: "card-work", Creative: &content.CreativeCommand{}}, content.CommandRuntime{})
	if err != nil || added.Card.Index != 3 || added.Card.ImageURL != "" || added.Work.PageCount != 3 {
		t.Fatal("已停用主题的原套组不能添加空图卡牌", err)
	}
	deleted, err := writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_card", RequestKey: "creative-card-delete", WorkID: "card-work", Creative: &content.CreativeCommand{CardID: "card-a"}}, content.CommandRuntime{})
	if err != nil || deleted.Card != nil || deleted.CardID != "card-a" || deleted.Work.PageCount != 2 || deleted.CardSet.Cards[0].ID != "card-b" || deleted.CardSet.Cards[0].Index != 1 {
		t.Fatal("卡牌删除没有精确删除或重排", err)
	}
	before := creativeCommandRows(t, connection)
	for _, original := range []struct {
		input  content.Command
		result *content.CommandResult
	}{{createdVideoInput, createdVideo}, {patchInput, patched}, {cardInput, createdCards}} {
		replay, err := reader.ApplyContentCommand(ctx, actor, original.input, content.CommandRuntime{})
		if err != nil || !projectionEqual(replay, original.result) {
			t.Fatal("原创作回执被新来源替换", err)
		}
		plan, err := reader.PrepareContentCommand(ctx, actor, original.input)
		if err != nil || plan.Artwork != nil || !projectionEqual(plan.Result, original.result) {
			t.Fatal("原请求重新准备文件或新结果", err)
		}
	}
	if !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
		t.Fatal("创作原请求生成了第二次业务提交")
	}
	if value, err := reader.LoadContentCommand(ctx, identity.Actor{UserID: "foreign"}, cardInput.RequestKey); err != nil || value != nil {
		t.Fatal("原创作回执泄露给其他作者", err)
	}
}

func TestCreativeCommandsGlobalThemeArtworkHistoryAndCurrentPermission(t *testing.T) {
	writer, reader, connection := openCreativeCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", TokenID: "admin-session-access", Role: "super_admin"}
	input, runtime := prepareCreativeCommand(t, writer, actor, content.Command{Operation: "upsert_card_theme", RequestKey: "creative-global-theme", Creative: &content.CreativeCommand{CardThemeInput: &cards.Theme{Name: "平台原创主题", Prompt: "真实全局主题", Enabled: true}}})
	created, err := writer.ApplyContentCommand(ctx, actor, input, runtime)
	if err != nil || created.CardTheme == nil || created.CardTheme.Version != 1 || created.CardTheme.CoverURL != runtime.Artwork.URL {
		t.Fatal("全局主题未使用受保护本地SVG", err)
	}
	var ownerNull bool
	var owner, status, hash string
	if err := connection.QueryRow(ctx, `SELECT c.owner_id IS NULL,i.owner_id,i.status,i.sha256 FROM content_command_receipts c JOIN generated_file_intents i ON i.resource_id=$2 WHERE c.request_key=$1`, input.RequestKey, runtime.Artwork.ID).Scan(&ownerNull, &owner, &status, &hash); err != nil || !ownerNull || owner != "" || status != "committed" || hash != runtime.Artwork.Hash {
		t.Fatal("平台主题伪造了用户归属或文件登记不准确", err)
	}
	public, err := reader.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, media.ResourceArtwork, runtime.Artwork.ID)
	if err != nil || public == nil || !public.Public || public.Asset.OwnerID != "" || public.Asset.Hash != runtime.Artwork.Hash {
		t.Fatal("启用主题的真实封面不能公开读取", err)
	}
	updatedInput := *created.CardTheme
	updatedInput.Name, updatedInput.Enabled = "停用平台主题", false
	updated, err := writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "upsert_card_theme", RequestKey: "creative-theme-disable", ExpectedUpdatedAt: &created.CardTheme.UpdatedAt, Creative: &content.CreativeCommand{ThemeID: created.ThemeID, CardThemeInput: &updatedInput}}, content.CommandRuntime{})
	if err != nil || updated.CardTheme.Version != 2 || !updated.CardTheme.CreatedAt.Equal(created.CardTheme.CreatedAt) {
		t.Fatal("主题更新未保留原时间和版本", err)
	}
	if _, err := reader.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, media.ResourceArtwork, runtime.Artwork.ID); err == nil {
		t.Fatal("已停用主题仍开放公开封面")
	}
	if _, err := reader.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessAdmin, Actor: actor}, media.ResourceArtwork, runtime.Artwork.ID); err != nil {
		t.Fatal("管理员无法核对原主题历史封面", err)
	}
	deleted, err := writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_card_theme", RequestKey: "creative-theme-delete", Creative: &content.CreativeCommand{ThemeID: created.ThemeID}}, content.CommandRuntime{})
	if err != nil || deleted.ThemeID != created.ThemeID || deleted.CardTheme != nil {
		t.Fatal("未被套组引用的主题无法删除", err)
	}
	var history int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM card_theme_versions WHERE theme_id=$1`, created.ThemeID).Scan(&history); err != nil || history != 2 {
		t.Fatal("删除主题清掉了不可变历史", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE card_theme_versions SET snapshot='{}'::jsonb WHERE theme_id=$1`, created.ThemeID); err == nil {
		t.Fatal("主题历史可被改写")
	}
	_, err = writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_card_theme", RequestKey: "creative-theme-in-use", Creative: &content.CreativeCommand{ThemeID: "original-theme"}}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 409)
	before := creativeCommandRows(t, connection)
	replay, err := reader.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || !projectionEqual(created, replay) || !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
		t.Fatal("删除后原主题请求再次创建主题/文件", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='auditor' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	_, err = reader.LoadContentCommand(ctx, actor, input.RequestKey)
	requireCommandBusinessError(t, err, 401)
}

func TestCreativeCommandsPreparedThemeConflictKeepsFileStaged(t *testing.T) {
	writer, _, connection := openCreativeCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	input, runtime := prepareCreativeCommand(t, writer, actor, content.Command{Operation: "create_card_set", RequestKey: "creative-changed-theme", Creative: &content.CreativeCommand{CardSetInput: &cards.CreateSetInput{ThemeID: "enabled-theme", CardCount: 6}}})
	if _, err := connection.Exec(ctx, `UPDATE card_themes SET version=version+1 WHERE id='enabled-theme'`); err != nil {
		t.Fatal(err)
	}
	before := creativeCommandRows(t, connection)
	_, err := writer.ApplyContentCommand(ctx, actor, input, runtime)
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
		t.Fatal("准备后主题改变仍登记素材、卡组或原回执")
	}
	var status string
	if err := connection.QueryRow(ctx, `SELECT status FROM generated_file_intents WHERE resource_id=$1`, runtime.Artwork.ID).Scan(&status); err != nil || status != "staging" {
		t.Fatal("冲突事务将未引用文件错误标为已提交", err)
	}
	if strings.TrimSpace(input.Creative.CardSetInput.ThemeID) != "enabled-theme" {
		t.Fatal("准备改写了原请求主题标识")
	}
}
