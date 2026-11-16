package database

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/video"
)

func TestCreativeCommandsRollbackAndConcurrentConsumption(t *testing.T) {
	writer, reader, connection := openCreativeCommandFixture(t)
	ctx := context.Background()
	author := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	admin := identity.Actor{AdminID: "admin", TokenID: "admin-session-access"}
	for _, item := range []struct {
		name, table, operation string
		actor                  identity.Actor
		input                  content.Command
	}{
		{"card_creation", "cards", "INSERT", author, content.Command{Operation: "create_card_set", RequestKey: "creative-fail-card-create", Creative: &content.CreativeCommand{CardSetInput: &cards.CreateSetInput{ThemeID: "enabled-theme", CardCount: 6}}}},
		{"theme_history", "card_theme_versions", "INSERT", admin, content.Command{Operation: "upsert_card_theme", RequestKey: "creative-fail-theme", Creative: &content.CreativeCommand{CardThemeInput: &cards.Theme{Name: "原主题事务失败", Prompt: "原主题提示", Enabled: true}}}},
		{"video_original_receipt", "content_command_receipts", "INSERT", author, content.Command{Operation: "patch_video", RequestKey: "creative-fail-video", WorkID: "video-work", Creative: &content.CreativeCommand{VideoPatch: &video.PatchProjectInput{}}}},
		{"card_delete_compatibility", "application_state", "UPDATE", author, content.Command{Operation: "delete_card", RequestKey: "creative-fail-delete", WorkID: "card-work", Creative: &content.CreativeCommand{CardID: "card-a"}}},
	} {
		t.Run(item.name, func(t *testing.T) {
			input, runtime := prepareCreativeCommand(t, writer, item.actor, item.input)
			installContentCommandFailure(t, connection, item.table, item.operation)
			before := creativeCommandRows(t, connection)
			_, err := writer.ApplyContentCommand(ctx, item.actor, input, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated content rollback") || writer.pendingCommit != nil || !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
				t.Fatal("创作失败留下卡面/镜头/主题历史/素材/原回执或局部提交", err)
			}
		})
	}
	input := content.Command{Operation: "add_card", RequestKey: "creative-concurrent-original", WorkID: "card-work", Creative: &content.CreativeCommand{}}
	results := make([]*content.CommandResult, 2)
	errorsFound := make([]error, 2)
	var workers sync.WaitGroup
	start := make(chan struct{})
	for index, store := range []*StateStore{writer, reader} {
		workers.Add(1)
		go func(index int, store *StateStore) {
			defer workers.Done()
			<-start
			results[index], errorsFound[index] = store.ApplyContentCommand(ctx, author, input, content.CommandRuntime{})
		}(index, store)
	}
	close(start)
	workers.Wait()
	if errorsFound[0] != nil || errorsFound[1] != nil || results[0].CardID != results[1].CardID || !projectionEqual(results[0], results[1]) {
		t.Fatal("跨实例同一原请求重复消费或原结果不同")
	}
	actual, err := reader.LoadCardProject(ctx, author.UserID, "card-work")
	if err != nil || actual.Set.CardCount != 3 || len(actual.Cards) != 3 {
		t.Fatal("并发原请求创建了多张卡牌", err)
	}
	expected := actual.Set.UpdatedAt
	start = make(chan struct{})
	for index, store := range []*StateStore{writer, reader} {
		workers.Add(1)
		go func(index int, store *StateStore) {
			defer workers.Done()
			<-start
			input := content.Command{Operation: "add_card", RequestKey: "creative-concurrent-cas-" + string(rune('a'+index)), WorkID: "card-work", ExpectedUpdatedAt: &expected, Creative: &content.CreativeCommand{}}
			results[index], errorsFound[index] = store.ApplyContentCommand(ctx, author, input, content.CommandRuntime{})
		}(index, store)
	}
	close(start)
	workers.Wait()
	success := 0
	for _, err := range errorsFound {
		if err == nil {
			success++
		} else {
			requireCommandBusinessError(t, err, 409)
		}
	}
	actual, err = reader.LoadCardProject(ctx, author.UserID, "card-work")
	if success != 1 || err != nil || len(actual.Cards) != 4 || actual.Set.CardCount != 4 {
		t.Fatal("并发旧版本同时写入了卡牌", err)
	}
}

func TestCreativeCommandsUnknownCommitRestoresExactOriginal(t *testing.T) {
	for _, beforeCommit := range []bool{true, false} {
		t.Run(map[bool]string{true: "发送失败", false: "已提交响应丢失"}[beforeCommit], func(t *testing.T) {
			writer, _, connection := openCreativeCommandFixture(t)
			ctx := context.Background()
			var schema string
			if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
				t.Fatal(err)
			}
			fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, beforeCommit)
			actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
			input := content.Command{Operation: "add_card", RequestKey: "creative-unknown-card", WorkID: "card-work", Creative: &content.CreativeCommand{}}
			armed.Store(true)
			_, err := fault.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
			var unknown *StateCommitUnconfirmedError
			if !errors.As(err, &unknown) || fault.pendingCommit == nil || armed.Load() {
				t.Fatal("实际COMMIT故障没有保留未确认状态", err)
			}
			before := creativeCommandRows(t, connection)
			if _, err := fault.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{}); !errors.As(err, &unknown) || !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
				t.Fatal("未核对COMMIT就重新添加卡牌", err)
			}
			laterName := "另一次已确认套组修改"
			if _, err := writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_card_set", RequestKey: "creative-later-confirmed", WorkID: "card-work", Creative: &content.CreativeCommand{CardSetPatch: &cards.PatchSetInput{Name: &laterName}}}, content.CommandRuntime{}); err != nil {
				t.Fatal(err)
			}
			resolution, err := fault.ResolvePendingCommit(ctx)
			if err != nil || !resolution.Known || resolution.Committed == beforeCommit {
				t.Fatal("后续提交影响了原COMMIT的精确核对", err)
			}
			original, err := fault.LoadContentCommand(ctx, actor, input.RequestKey)
			if err != nil || beforeCommit && original != nil || !beforeCommit && original == nil {
				t.Fatal("只读原结果不对应实际COMMIT", err)
			}
			if !beforeCommit {
				before = creativeCommandRows(t, connection)
			}
			replayed, err := fault.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
			if err != nil || replayed.Card == nil || !beforeCommit && (!projectionEqual(original, replayed) || !reflect.DeepEqual(before, creativeCommandRows(t, connection))) {
				t.Fatal("显式恢复后原卡牌被再次添加或原结果改变", err)
			}
			actual, err := writer.LoadCardProject(ctx, actor.UserID, "card-work")
			if err != nil || actual.Set.CardCount != 3 || len(actual.Cards) != 3 {
				t.Fatal("COMMIT核对后没有唯一卡牌结果", err)
			}
		})
	}
}

func TestCreativeCommandsRLSCurrentMembershipAndIdentity(t *testing.T) {
	writer, _, connection := openCreativeCommandFixture(t)
	limited := contentCommandRestrictedStore(t, writer, connection)
	ctx := context.Background()
	author := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	if _, err := limited.ApplyContentCommand(ctx, author, content.Command{Operation: "add_card", RequestKey: "creative-rls-valid", WorkID: "card-work", Creative: &content.CreativeCommand{}}, content.CommandRuntime{}); err != nil {
		t.Fatal("非超级用户的真实作者命令失败", err)
	}
	_, err := limited.ApplyContentCommand(ctx, identity.Actor{UserID: "foreign"}, content.Command{Operation: "delete_card", RequestKey: "creative-foreign", WorkID: "card-work", Creative: &content.CreativeCommand{CardID: "card-a"}}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 404)
	tx, err := limited.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := setOwnerContext(ctx, tx, "foreign", "org-b"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM cards WHERE set_id='card-work'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("底层RLS暴露其他作者卡牌", err)
	}
	if command, err := tx.Exec(ctx, `UPDATE cards SET name='cross-owner' WHERE set_id='card-work'`); err != nil || command.RowsAffected() != 0 {
		t.Fatal("底层RLS允许改其他作者卡牌", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM card_theme_versions`).Scan(&count); err != nil || count != 0 {
		t.Fatal("作者RLS开放平台主题历史", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	before := creativeCommandRows(t, connection)
	if _, err := connection.Exec(ctx, `UPDATE cards SET owner_id='foreign' WHERE id='card-a'`); err == nil || !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
		t.Fatal("卡牌可在兼容写入中被移动给其他作者")
	}
	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access"}
	input, runtime := prepareCreativeCommand(t, limited, teacher, content.Command{Operation: "create_video", RequestKey: "creative-teacher-source", Creative: &content.CreativeCommand{VideoInput: &video.CreateProjectInput{Theme: "机构教师来源", AgreementAccepted: true}}})
	if runtime.Artwork.OwnerID != teacher.UserID || runtime.Artwork.OrganizationID != teacher.OrganizationID {
		t.Fatal("准备伪造了机构教师归属")
	}
	if _, err := connection.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id='teacher-member'`); err != nil {
		t.Fatal(err)
	}
	before = creativeCommandRows(t, connection)
	_, err = limited.ApplyContentCommand(ctx, teacher, input, runtime)
	requireCommandBusinessError(t, err, 401)
	if !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
		t.Fatal("教师权限撤销后仍提交了作品和封面")
	}
}

func TestCreativeCommandsBackfillOriginalTimeAndDowngrade(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body := statisticsFixtureBody(t)
	creative := creativeFixtureBody(t)
	for _, key := range []string{"videos", "cardThemes", "cardThemeVersions", "cardSets", "cardsById"} {
		body[key] = creative[key]
	}
	for id, work := range creative["works"].(map[string]*content.Work) {
		body["works"].(map[string]*content.Work)[id] = work
	}
	card := body["cardsById"].(map[string]*cards.Card)["card-a"]
	prior := card.UpdatedAt
	name := "回填原卡面名称"
	input, err := content.NormalizeCommand(content.Command{Operation: "patch_card", RequestKey: "creative-original-backfill", WorkID: "card-work", ExpectedUpdatedAt: &prior, Creative: &content.CreativeCommand{CardID: card.ID, CardPatch: &cards.PatchCardInput{Name: &name}}})
	if err != nil {
		t.Fatal(err)
	}
	card.Name, card.UpdatedAt = name, prior.Add(17*time.Nanosecond)
	result := content.CommandResult{Operation: input.Operation, RequestKey: input.RequestKey, WorkID: input.WorkID, CardID: card.ID, Card: card, Changed: true, UpdatedAt: card.UpdatedAt}
	digest, _ := content.CommandDigest(input)
	original := content.StoredCommand{CommandResult: result, ActorKind: "user", ActorID: "owner", OwnerID: "owner", Digest: digest, WorkIDs: []string{"card-work"}}
	body["contentCommands"] = map[string]content.StoredCommand{contentCommandKey("user", "owner", input.RequestKey): original}
	payload := encodeIdentityFixture(t, body)
	if err := store.InitializeEditorProjection(ctx, 1, payload); err != nil {
		t.Fatal("原卡牌命令或时间无法回填", err)
	}
	before := creativeCommandRows(t, connection)
	replayed, err := store.ApplyContentCommand(ctx, identity.Actor{UserID: "owner", TokenID: "user-session-access"}, input, content.CommandRuntime{})
	if err != nil || !projectionEqual(replayed, result) || !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
		t.Fatal("回填原请求改变结果或重新修改卡面", err)
	}
	actual, err := store.LoadCardProject(ctx, "owner", "card-work")
	if err != nil || actual.Cards[0].UpdatedAt != card.UpdatedAt || actual.Cards[0].Name != card.Name {
		t.Fatal("回填SQL读取丢失原卡面纳秒时间", err)
	}
	source, err := os.ReadFile("../../../db/migrations/000074_creative_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, strings.Split(string(source), "-- +goose Down")[1]); err == nil {
		t.Fatal("有创作原证据的迁移允许有损降级")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCreativeCommandsEmptyMigrationRoundTrip(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	migration, err := os.ReadFile("../../../db/migrations/000074_creative_commands.sql")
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
		t.Fatal("空创作命令迁移合法降级失败", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal("空创作命令迁移重新升级失败", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCreativeCommandsLegacyThemeHistorySourceBackfillPreservesOriginal(t *testing.T) {
	store, _, connection := openCreativeCommandFixture(t)
	ctx := context.Background()
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	var themes map[string]*cards.Theme
	var versions map[string][]*cards.ThemeVersion
	if json.Unmarshal(payload, &state) != nil || json.Unmarshal(state["cardThemes"], &themes) != nil || json.Unmarshal(state["cardThemeVersions"], &versions) != nil {
		t.Fatal("原主题历史快照无法读取")
	}
	snapshot := *themes["original-theme"]
	snapshot.Version = 1
	legacy := &cards.ThemeVersion{ID: "legacy-source-theme-history", ThemeID: snapshot.ID, Version: 1, Snapshot: snapshot, CreatedAt: snapshot.CreatedAt.Add(-2 * time.Hour)}
	encodedSnapshot, err := json.Marshal(legacy.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO card_theme_versions(id,theme_id,version,schema_version,snapshot,created_at) VALUES($1,$2,$3,1,$4::jsonb,$5)`, legacy.ID, legacy.ThemeID, legacy.Version, string(encodedSnapshot), legacy.CreatedAt); err != nil {
		t.Fatal("无法准备旧schema默认空metadata的原历史", err)
	}
	var beforeSnapshot, beforeSource []byte
	var beforeCreated time.Time
	if err := connection.QueryRow(ctx, `SELECT snapshot,created_at,source_timestamps FROM card_theme_versions WHERE id=$1`, legacy.ID).Scan(&beforeSnapshot, &beforeCreated, &beforeSource); err != nil || string(beforeSource) != "{}" {
		t.Fatal("旧历史metadata不是默认空对象", err)
	}
	versions[legacy.ThemeID] = append(versions[legacy.ThemeID], legacy)
	state["cardThemeVersions"], _ = json.Marshal(versions)
	backfillPayload, _ := json.Marshal(state)
	if _, err := connection.Exec(ctx, `UPDATE application_state SET creative_projection_version=0,creative_command_projection_version=0 WHERE id=$1`, applicationStateID); err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, version, backfillPayload); err != nil {
		t.Fatal("真实旧历史{}→known时间回填失败", err)
	}
	var afterSnapshot, afterSource []byte
	var afterCreated time.Time
	if err := connection.QueryRow(ctx, `SELECT snapshot,created_at,source_timestamps FROM card_theme_versions WHERE id=$1`, legacy.ID).Scan(&afterSnapshot, &afterCreated, &afterSource); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeSnapshot, afterSnapshot) || !beforeCreated.Equal(afterCreated) {
		t.Fatal("时间回填改写了原snapshot或SQLcreated_at")
	}
	metadata, err := readSourceTimestamps(afterSource)
	if err != nil || len(metadata.Values) != 1 || metadata.Values["created_at"] == nil || !metadata.Values["created_at"].Equal(legacy.CreatedAt) {
		t.Fatal("回填没有精确保留原历史纳秒时间", err)
	}
	for _, statement := range []string{`UPDATE card_theme_versions SET snapshot=snapshot||jsonb_build_object('name','修改原历史') WHERE id=$1`, `DELETE FROM card_theme_versions WHERE id=$1`} {
		if _, err := connection.Exec(ctx, statement, legacy.ID); err == nil || !strings.Contains(err.Error(), "card theme history is immutable") {
			t.Fatal("普通历史mutation未被真实immutable guard拒绝", err)
		}
	}
}
