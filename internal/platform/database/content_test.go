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

func contentProjectionFixture() contentProjection {
	projection := contentProjection{editorProjection: editorProjectionFixture()}
	now := projection.Works["work"].UpdatedAt
	projection.Works["work"].OwnerName = projection.Users["owner"].Nickname
	projection.Works["work"].SeriesID = "series"
	projection.Series = map[string]*content.Series{"series": {ID: "series", OwnerID: "owner", Title: "原系列", Tags: []string{"故事"}, Status: "draft", Featured: true, Sort: 3, WorkOrder: []string{"work"}, CreatedAt: now, UpdatedAt: now}}
	projection.Books = map[string]*content.Book{"work": {
		WorkID: "work", Step: 4, Theme: "原创主题", Genre: "自定义故事类型", Language: "zh-CN", Perspective: "第三人称", WordTarget: 600,
		Story: "作者原正文", Synopsis: "作者原摘要", Moral: "作者原寓意", StoryVersion: 2, UpdatedAt: now,
		Characters: []content.Character{{ID: "book-character", SourceLibraryID: "library-character", Name: "原创角色", Appearance: "作者原形象", ImageURL: "/fixtures/portrait.svg", Actions: []string{"挥手"}, Expressions: []string{"微笑"}, Status: "ready", CreatedAt: now}},
		Shots:      []content.Shot{{ID: "shot-one", Index: 1, Title: "原第一分镜", Narration: "作者原旁白", Visual: "作者原构图", PageID: "page", Status: "ready"}, {ID: "shot-two", Index: 2, Title: "原第二分镜", Status: "draft"}},
	}}
	projection.Characters = map[string]*content.LibraryCharacter{"library-character": {ID: "library-character", OwnerID: "owner", Name: "原创角色", ImageURL: "/fixtures/portrait.svg", Actions: []string{"挥手"}, Expressions: []string{"微笑"}, Version: 1, UseCount: 10, CreatedAt: now, UpdatedAt: now}}
	projection.CharacterVersions = map[string][]*content.CharacterVersion{"library-character": {{ID: "library-version", CharacterID: "library-character", Version: 1, Label: "作者原版本", Snapshot: *projection.Characters["library-character"], CreatedAt: now}}}
	return projection
}

func encodeContent(t *testing.T, projection contentProjection) []byte {
	t.Helper()
	body, err := json.Marshal(projection)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestContentRepositoryRoundTripAndAtomicStoryboardReorder(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	projection := contentProjectionFixture()
	if err := store.Save(ctx, 1, encodeContent(t, projection)); err != nil {
		t.Fatal(err)
	}
	book, err := store.LoadBook(ctx, "owner", "work")
	if err != nil || !reflect.DeepEqual(*projection.Books["work"], *book) {
		t.Fatal("创作设定、角色或分镜未完整写入关系表", book, err)
	}
	works, series, err := store.LoadOwnedWorks(ctx, "owner")
	if err != nil || len(works) != 1 || !reflect.DeepEqual(*projection.Works["work"], works[0]) || len(series) != 1 || !series[0].Featured || series[0].Sort != 3 || series[0].WorkCount != 1 || !reflect.DeepEqual(series[0].WorkOrder, []string{"work"}) {
		t.Fatal("作品和系列完整字段或真实作品数丢失", err)
	}
	library, err := store.LoadLibraryCharacters(ctx, "owner")
	if err != nil || len(library) != 1 || library[0].UseCount != 1 || !reflect.DeepEqual(library[0].Actions, []string{"挥手"}) {
		t.Fatal("角色库读取没有根据真实作品引用计算使用次数", library, err)
	}
	versions, err := store.LoadCharacterVersions(ctx, "owner", "library-character")
	if err != nil || len(versions) != 1 || versions[0].Snapshot.ImageURL != "/fixtures/portrait.svg" || versions[0].Snapshot.UseCount != 10 {
		t.Fatal("角色历史快照被当前引用计数覆盖", versions, err)
	}
	state, err := store.LoadWorkState(ctx, "owner", "work")
	if err != nil || state.Book.Story != book.Story || state.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || state.Series.ID != "series" {
		t.Fatal("单事务作品详情没有读取完整原始内容", err)
	}
	projection.Books["work"].Shots[0], projection.Books["work"].Shots[1] = projection.Books["work"].Shots[1], projection.Books["work"].Shots[0]
	for i := range projection.Books["work"].Shots {
		projection.Books["work"].Shots[i].Index = i + 1
	}
	projection.Books["work"].UpdatedAt = nowContentTime(projection.Books["work"].UpdatedAt)
	if err := store.Save(ctx, 1, encodeContent(t, projection)); err != nil {
		t.Fatal("交换分镜顺序触发唯一约束冲突", err)
	}
	book, err = store.LoadBook(ctx, "owner", "work")
	if err != nil || book.Shots[0].ID != "shot-two" || book.Shots[1].ID != "shot-one" || book.Shots[1].PageID != "page" {
		t.Fatal("分镜交换丢失 ID、顺序或页面引用", err)
	}
	beforeBook := *book
	beforeRevision, _ := store.Revision()
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_content_shot() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.title='test rollback' THEN RAISE EXCEPTION 'test storyboard rollback'; END IF; RETURN NEW; END $$;
	CREATE TRIGGER reject_content_shot BEFORE UPDATE ON book_shots FOR EACH ROW EXECUTE FUNCTION reject_content_shot()`); err != nil {
		t.Fatal(err)
	}
	projection.Books["work"].Story = "不能部分保存的新故事"
	projection.Books["work"].Shots[0].Title = "test rollback"
	if err := store.Save(ctx, 1, encodeContent(t, projection)); err == nil {
		t.Fatal("注入分镜写入失败没有回滚")
	}
	book, err = store.LoadBook(ctx, "owner", "work")
	afterRevision, _ := store.Revision()
	if err != nil || !reflect.DeepEqual(beforeBook, *book) || afterRevision != beforeRevision {
		t.Fatal("分镜失败后正文、分镜或快照版本仍推进", err)
	}
}

func nowContentTime(previous time.Time) time.Time { return previous.Add(time.Second) }

func TestContentInitialBackfillRefusesConflictingAndOmittedRows(t *testing.T) {
	for _, mismatch := range []string{"story", "missing-character", "missing-shot", "series-order", "history"} {
		t.Run(mismatch, func(t *testing.T) {
			url, schema, connection := databaseFixture(t, editorMigrations...)
			ctx := context.Background()
			store, err := OpenStateStore(ctx, url, schema)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(store.Close)
			if _, _, err := store.Load(ctx); err != nil {
				t.Fatal(err)
			}
			projection := contentProjectionFixture()
			if err := store.Save(ctx, 1, encodeContent(t, projection)); err != nil {
				t.Fatal(err)
			}
			switch mismatch {
			case "story":
				projection.Books["work"].Story = "冲突的旧快照正文"
			case "missing-character":
				projection.Books["work"].Characters = nil
			case "missing-shot":
				projection.Books["work"].Shots = nil
			case "series-order":
				projection.Series["series"].WorkOrder = []string{"different-order"}
			case "history":
				projection.CharacterVersions["library-character"][0].Label = "不能覆盖原历史"
			}
			if _, err := connection.Exec(ctx, "UPDATE application_state SET payload=$1::jsonb,content_projection_version=0", string(encodeContent(t, projection))); err != nil {
				t.Fatal(err)
			}
			version, payload, err := store.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.InitializeEditorProjection(ctx, version, payload); err == nil {
				t.Fatal("冲突或缺失历史行被旧快照覆盖")
			}
			var marker, characterCount, shotCount int
			if err := connection.QueryRow(ctx, "SELECT content_projection_version,(SELECT count(*) FROM book_characters),(SELECT count(*) FROM book_shots) FROM application_state").Scan(&marker, &characterCount, &shotCount); err != nil || marker != 0 || characterCount != 1 || shotCount != 2 {
				t.Fatal("失败回填推进标记或丢弃已有子记录", marker, characterCount, shotCount, err)
			}
		})
	}
}

func TestContentOwnerRLSAndDatabaseReadFailures(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeContent(t, contentProjectionFixture())); err != nil {
		t.Fatal(err)
	}
	role := schema + "_content_reader"
	quotedRole := pgx.Identifier{role}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE ROLE "+quotedRole+" NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+quotedRole+"; GRANT SELECT ON ALL TABLES IN SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+quotedRole); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), "DROP OWNED BY "+quotedRole+"; DROP ROLE "+quotedRole); err != nil {
			t.Error("content reader role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+quotedRole); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"", "foreign-owner", "owner"} {
		if err := setOwnerContext(ctx, tx, owner, ""); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"books", "book_characters", "book_shots", "library_characters", "library_character_versions"} {
			var count int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if owner == "owner" && count == 0 || owner != "owner" && count != 0 {
				t.Fatal("角色或创作内容绕过作者 RLS", table, owner, count)
			}
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadBook(ctx, "foreign-owner", "work"); err == nil {
		t.Fatal("仓储允许其他作者读取星页设定")
	}
	store.Close()
	if _, _, err := store.LoadOwnedWorks(ctx, "owner"); err == nil {
		t.Fatal("数据库不可用时列表伪装成空数据")
	}
}

func TestContentMigrationDownRestoresPriorConstraints(t *testing.T) {
	_, _, connection := databaseFixture(t, editorMigrations...)
	body, err := os.ReadFile("../../../db/migrations/000043_content_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := connection.Exec(ctx, strings.Split(string(body), "-- +goose Down")[1]); err != nil {
		t.Fatal("空数据的内容迁移无法降级", err)
	}
	var exists bool
	if err := connection.QueryRow(ctx, "SELECT to_regclass('library_characters') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("降级没有清理新增空表", err)
	}
}

func TestContentMigrationDownRejectsLossOfPopulatedHistory(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeContent(t, contentProjectionFixture())); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("../../../db/migrations/000043_content_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, strings.Split(string(body), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级静默删除了角色版本或系列编排")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := connection.QueryRow(ctx, "SELECT count(*) FROM library_character_versions").Scan(&count); err != nil || count != 1 {
		t.Fatal("失败降级丢失了原角色版本", count, err)
	}
}

func TestContentBackfillPreservesExistingChildTimestamps(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	projection := contentProjectionFixture()
	if err := store.Save(ctx, 1, encodeContent(t, projection)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, "UPDATE book_characters SET updated_at=updated_at+interval '1 second'; UPDATE book_shots SET updated_at=updated_at+interval '2 seconds'; UPDATE application_state SET content_projection_version=0"); err != nil {
		t.Fatal(err)
	}
	var characterBefore, shotBefore time.Time
	if err := connection.QueryRow(ctx, "SELECT updated_at FROM book_characters LIMIT 1").Scan(&characterBefore); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, "SELECT updated_at FROM book_shots WHERE id='shot-one'").Scan(&shotBefore); err != nil {
		t.Fatal(err)
	}
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, version, payload); err != nil {
		t.Fatal(err)
	}
	var characterAfter, shotAfter time.Time
	if err := connection.QueryRow(ctx, "SELECT updated_at FROM book_characters LIMIT 1").Scan(&characterAfter); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, "SELECT updated_at FROM book_shots WHERE id='shot-one'").Scan(&shotAfter); err != nil {
		t.Fatal(err)
	}
	if !characterBefore.Equal(characterAfter) || !shotBefore.Equal(shotAfter) {
		t.Fatal("首次回填把既有子记录时间改成书本时间")
	}
}
