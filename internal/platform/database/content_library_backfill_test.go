package database

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/jackc/pgx/v5"
)

func libraryCommandPreviousSchema(t *testing.T) (*StateStore, *pgx.Conn, []byte, *content.LibraryCharacter) {
	t.Helper()
	entries, err := os.ReadDir("../../../db/migrations")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") && entry.Name() < "000073_" {
			names = append(names, entry.Name())
		}
	}
	url, schema, connection := databaseFixture(t, names...)
	store, err := OpenStateStore(context.Background(), url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := statisticsFixtureBody(t)
	books := map[string]*content.Book{}
	for id, work := range body["works"].(map[string]*content.Work) {
		books[id] = &content.Book{WorkID: id, Step: 2, Theme: "回填夹具原设定", WordTarget: 500, UpdatedAt: work.UpdatedAt}
	}
	body["books"] = books
	at := time.Now().UTC().Truncate(time.Microsecond).Add(789 * time.Nanosecond)
	character := &content.LibraryCharacter{ID: "original-library", OwnerID: "owner", Name: "迁移前作者角色", ImageURL: "/fixtures/author-original.svg", Style: "保留作者自定义画风", Version: 25, CreatedAt: at.Add(-time.Hour), UpdatedAt: at, Actions: []string{"保留原自定义动作"}}
	body["characters"] = map[string]*content.LibraryCharacter{character.ID: character}
	versions := []*content.CharacterVersion{}
	for i := 6; i <= 25; i++ {
		snapshot := *character
		snapshot.Version = i
		snapshot.Prompt = "作者原历史正文"
		versions = append(versions, &content.CharacterVersion{ID: "library-history-" + string(rune('A'+i)), CharacterID: character.ID, Version: i, Label: "原作者历史", Snapshot: snapshot, CreatedAt: at.Add(time.Duration(i-25) * time.Minute)})
	}
	body["characterVersions"] = map[string][]*content.CharacterVersion{character.ID: versions}
	payload := encodeIdentityFixture(t, body)
	if err := store.Save(context.Background(), 1, payload); err != nil {
		t.Fatal("旧迁移缺元数据列时无法保存角色库", err)
	}
	for i := 1; i <= 5; i++ {
		snapshot := *character
		snapshot.Version = i
		snapshot.Prompt = "旧SQL保留的原作者历史"
		encoded, _ := json.Marshal(snapshot)
		if _, err := connection.Exec(context.Background(), `INSERT INTO library_character_versions(id,character_id,version,label,snapshot,created_at) VALUES($1,$2,$3,'较早SQL历史',$4::jsonb,$5)`, "sql-history-"+string(rune('A'+i)), character.ID, i, string(encoded), at.Add(time.Duration(i-25)*time.Minute)); err != nil {
			t.Fatal("无法准备旧兼容数组之外的原SQL历史")
		}
	}
	return store, connection, payload, character
}

func applyLibraryCommandMigration(t *testing.T, connection *pgx.Conn) {
	t.Helper()
	body, err := os.ReadFile("../../../db/migrations/000073_library_character_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, err := ParseUp(string(body))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(context.Background(), up); err != nil {
		t.Fatal("角色库迁移失败", err)
	}
}

func TestLibraryCommandBackfillKeepsKnownPrecisionAndOlderSQLHistory(t *testing.T) {
	store, connection, payload, character := libraryCommandPreviousSchema(t)
	ctx := context.Background()
	applyLibraryCommandMigration(t, connection)
	if err := store.InitializeEditorProjection(ctx, 1, payload); err != nil {
		t.Fatal("合法较早SQL历史阻止了角色库启动回填", err)
	}
	list, err := store.LoadLibraryCharacters(ctx, character.OwnerID)
	if err != nil || len(list) != 1 || !list[0].CreatedAt.Equal(character.CreatedAt) || !list[0].UpdatedAt.Equal(character.UpdatedAt) || !reflect.DeepEqual(list[0].Actions, character.Actions) {
		t.Fatal("角色库回填丢失已知原时间或作者动作", err)
	}
	versions, err := store.LoadCharacterVersions(ctx, character.OwnerID, character.ID)
	if err != nil || len(versions) != 25 {
		t.Fatal("回填丢失了兼容20条之外的原SQL历史", err)
	}
	for _, version := range versions {
		expected := character.UpdatedAt.Add(time.Duration(version.Version-25) * time.Minute)
		if version.Version <= 5 {
			expected = expected.Truncate(time.Microsecond)
		}
		if !version.CreatedAt.Equal(expected) || !version.Snapshot.CreatedAt.Equal(character.CreatedAt) {
			t.Fatal("历史外层未知精度被猜造或内层作者快照被重写")
		}
	}
	var known, unknown, ready int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM library_character_versions WHERE source_timestamps<>'{}'::jsonb),(SELECT count(*) FROM library_character_versions WHERE source_timestamps='{}'::jsonb),(SELECT library_command_projection_version FROM application_state)`).Scan(&known, &unknown, &ready); err != nil || known != 20 || unknown != 5 || ready != 1 {
		t.Fatal("源时间回填没有区分已知与仅SQL历史精度")
	}
	before := contentCommandRows(t, connection)
	initialized, _, _, err := readProjectionVersions(ctx, connection, false)
	if err != nil || !initialized.ready() {
		t.Fatalf("回填夹具未完成其余必要投影: %+v", initialized)
	}
	if err := store.InitializeEditorProjection(ctx, 1, payload); err != nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("已完成角色库初始化再次改写历史或提交", err)
	}
}

func TestLibraryCommandBackfillRejectsCurrentRowDifferencesAtomically(t *testing.T) {
	for _, fault := range []string{"time", "extra_character"} {
		t.Run(fault, func(t *testing.T) {
			store, connection, payload, character := libraryCommandPreviousSchema(t)
			ctx := context.Background()
			if fault == "time" {
				if _, err := connection.Exec(ctx, `UPDATE library_characters SET updated_at=$2 WHERE id=$1`, character.ID, character.UpdatedAt.Add(time.Hour)); err != nil {
					t.Fatal(err)
				}
			} else if _, err := connection.Exec(ctx, `INSERT INTO library_characters(id,owner_id,name,created_at,updated_at) VALUES('extra-current-library','owner','额外SQL作者角色',$1,$1)`, character.CreatedAt); err != nil {
				t.Fatal(err)
			}
			applyLibraryCommandMigration(t, connection)
			before := contentCommandRows(t, connection)
			if err := store.InitializeEditorProjection(ctx, 1, payload); err == nil {
				t.Fatal("不一致的原时间或额外当前SQL角色被静默回填")
			}
			if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
				t.Fatal("失败回填留下部分元数据、历史或初始化标记")
			}
		})
	}
}
