package database

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

var editorMigrations = []string{"000002_identity.sql", "000003_content_editor_media.sql", "000004_ai_billing.sql", "000006_application_state.sql", "000018_asset_favorites.sql", "000023_point_expiry_lots.sql", "000030_character_library_source.sql", "000034_admin_job_retry.sql", "000040_application_state_revision.sql", "000041_editor_revision_history.sql", "000042_application_state_commits.sql", "000043_content_repository.sql", "000044_media_repository.sql", "000045_generation_billing_repository.sql"}

func editorProjectionFixture() editorProjection {
	now := time.Now().UTC().Truncate(time.Microsecond)
	user := &identity.User{ID: "owner", Phone: "1" + strings.Repeat("0", 10), Role: identity.RoleUser, Status: identity.StatusActive, Nickname: "测试作者", CreatedAt: now, UpdatedAt: now}
	work := &content.Work{ID: "work", OwnerID: user.ID, Type: content.WorkTypeBook, Title: "原文档", Ratio: "4:3", Language: "zh-CN", Status: content.StatusDraft, PageCount: 1, Tags: []string{}, CreatedAt: now, UpdatedAt: now}
	document := &editor.Document{SchemaVersion: 1, WorkID: work.ID, Revision: 1, Meta: editor.Meta{Title: work.Title, Author: user.Nickname, Ratio: "4:3", Language: "zh-CN"}, Pages: []editor.Page{{ID: "page", Ratio: "4:3", Kind: "page", BackgroundColor: "#fff", Objects: []editor.CanvasObject{{ID: "text", Type: "text", Width: 400, Height: 120, Visible: true, Props: map[string]any{"text": "原作者内容", "fontFamily": "KaiTi"}}}}}, UpdatedAt: now}
	return editorProjection{Users: map[string]*identity.User{user.ID: user}, Works: map[string]*content.Work{work.ID: work}, Documents: map[string]*editor.Document{work.ID: document}, Revisions: map[string][]*editor.Revision{work.ID: {{ID: "history-one", WorkID: work.ID, Revision: 1, Label: "手动保存", Document: *document, CreatedAt: now}, {ID: "history-publication", WorkID: work.ID, Revision: 1, Label: "发布快照", Document: *document, CreatedAt: now}}}}
}

func encodeProjection(t *testing.T, projection editorProjection) []byte {
	t.Helper()
	body, err := json.Marshal(projection)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
func copyProjection(t *testing.T, projection editorProjection) editorProjection {
	t.Helper()
	var result editorProjection
	if err := json.Unmarshal(encodeProjection(t, projection), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestEditorProjectionPreservesOldDocumentAndSameRevisionHistory(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	projection := editorProjectionFixture()
	body := encodeProjection(t, projection)
	if _, err := connection.Exec(ctx, "INSERT INTO application_state(id,schema_version,payload) VALUES('default',1,$1::jsonb)", string(body)); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("state store unavailable")
	}
	t.Cleanup(store.Close)
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, version, payload); err != nil {
		t.Fatal(err)
	}
	actual, err := store.LoadDocument(ctx, "owner", "work")
	if err != nil || actual.Revision != 1 || actual.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("old document changed during projection", err)
	}
	history, err := store.LoadRevisions(ctx, "owner", "work")
	if err != nil || len(history) != 2 {
		t.Fatal("same document revision lost distinct history ids", err)
	}
	var marker int
	if err := connection.QueryRow(ctx, "SELECT editor_projection_version FROM application_state").Scan(&marker); err != nil || marker != 1 {
		t.Fatal("projection marker not committed")
	}
	if err := store.Save(ctx, 1, body); err != nil {
		t.Fatal("repeated projection failed", err)
	}
	var updatedAt time.Time
	if err := connection.QueryRow(ctx, "SELECT updated_at FROM works WHERE id='work'").Scan(&updatedAt); err != nil || !updatedAt.Equal(projection.Works["work"].UpdatedAt) {
		t.Fatal("repeated projection changed source work timestamp")
	}
	history, err = store.LoadRevisions(ctx, "owner", "work")
	if err != nil || len(history) != 2 {
		t.Fatal("projection replay duplicated history")
	}
	migration, err := os.ReadFile("../../../db/migrations/000041_editor_revision_history.sql")
	if err != nil {
		t.Fatal(err)
	}
	down := strings.Split(string(migration), "-- +goose Down")[1]
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, down); err == nil {
		t.Fatal("downgrade must not discard distinct history sharing one document revision")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	history, err = store.LoadRevisions(ctx, "owner", "work")
	if err != nil || len(history) != 2 {
		t.Fatal("failed downgrade lost immutable history")
	}
	if _, err := store.LoadDocument(ctx, "foreign-owner", "work"); err == nil {
		t.Fatal("foreign owner read committed document")
	}
	delete(projection.Works, "work")
	delete(projection.Documents, "work")
	delete(projection.Revisions, "work")
	if err := store.Save(ctx, 1, encodeProjection(t, projection)); err != nil {
		t.Fatal("permanent deletion projection failed", err)
	}
	if _, err := store.LoadDocument(ctx, "owner", "work"); err == nil {
		t.Fatal("deleted work remained visible in committed repository")
	}
}

func TestEditorProjectionTransactionRollbackAndTwoConnectionCAS(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	original := editorProjectionFixture()
	a, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("store unavailable")
	}
	t.Cleanup(a.Close)
	b, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("store unavailable")
	}
	t.Cleanup(b.Close)
	if _, _, err := a.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.Save(ctx, 1, encodeProjection(t, original)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_editor_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.label='injected failure' THEN RAISE EXCEPTION 'injected history failure'; END IF; RETURN NEW; END $$;
	CREATE TRIGGER reject_editor_history BEFORE INSERT ON editor_revisions FOR EACH ROW EXECUTE FUNCTION reject_editor_history()`); err != nil {
		t.Fatal(err)
	}
	candidate := copyProjection(t, original)
	candidate.Documents["work"].Revision = 2
	candidate.Documents["work"].Meta.Title = "不应提交"
	candidate.Works["work"].Title = "不应提交"
	candidate.Revisions["work"] = append(candidate.Revisions["work"], &editor.Revision{ID: "failing-history", WorkID: "work", Revision: 2, Label: "injected failure", Document: *candidate.Documents["work"], CreatedAt: time.Now().UTC()})
	if err := a.Save(ctx, 1, encodeProjection(t, candidate)); err == nil {
		t.Fatal("injected transaction failure accepted")
	}
	document, err := a.LoadDocument(ctx, "owner", "work")
	if err != nil || document.Revision != 1 {
		t.Fatal("document update not rolled back", err)
	}
	var title string
	var count int
	var stateRevision int64
	if err := connection.QueryRow(ctx, "SELECT title FROM works WHERE id='work'").Scan(&title); err != nil || title != "原文档" {
		t.Fatal("work metadata not rolled back")
	}
	if err := connection.QueryRow(ctx, "SELECT count(*) FROM editor_revisions").Scan(&count); err != nil || count != 2 {
		t.Fatal("history insert not rolled back")
	}
	if err := connection.QueryRow(ctx, "SELECT state_revision FROM application_state").Scan(&stateRevision); err != nil || stateRevision != 1 {
		t.Fatal("compatibility CAS not rolled back")
	}
	if revision, _ := a.Revision(); revision != 1 {
		t.Fatal("uncommitted revision advanced local store")
	}
	var group sync.WaitGroup
	results := make(chan error, 2)
	for index, store := range []*StateStore{a, b} {
		group.Add(1)
		go func(i int, s *StateStore) {
			defer group.Done()
			candidate := copyProjection(t, original)
			candidate.Documents["work"].Revision = 2
			candidate.Documents["work"].Meta.Title = []string{"连接一保存", "连接二保存"}[i]
			candidate.Works["work"].Title = candidate.Documents["work"].Meta.Title
			results <- s.Save(ctx, 1, encodeProjection(t, candidate))
		}(index, store)
	}
	group.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrStateConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("two connection save did not protect document and snapshot")
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_editor_history ON editor_revisions"); err != nil {
		t.Fatal(err)
	}
}

func TestEditorRepositoryRealOwnerRowSecurityAndReceipts(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("store unavailable")
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	projection := editorProjectionFixture()
	receipt := editor.SaveReceipt{WorkID: "work", OwnerID: "owner", RequestKey: strings.Repeat("a", 64), Result: editor.SaveResult{Revision: 1, UpdatedAt: projection.Documents["work"].UpdatedAt}}
	if err := store.SaveEditorState(ctx, 1, encodeProjection(t, projection), receipt); err != nil {
		t.Fatal(err)
	}
	actual, err := store.LoadSaveReceipt(ctx, "owner", "work", receipt.RequestKey)
	if err != nil || actual == nil || actual.Revision != 1 {
		t.Fatal("committed save receipt missing", err)
	}
	role := schema + "_reader"
	if !schemaPattern.MatchString(role) {
		t.Fatal("unsafe role name")
	}
	if _, err := connection.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" NOLOGIN NOSUPERUSER NOBYPASSRLS;GRANT USAGE ON SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+pgx.Identifier{role}.Sanitize()+";GRANT SELECT ON ALL TABLES IN SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := connection.Exec(cleanup, "DROP OWNED BY "+pgx.Identifier{role}.Sanitize()+";DROP ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
			t.Error("test role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"", "foreign-owner", "owner"} {
		if err := setOwnerContext(ctx, tx, owner, ""); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM editor_documents").Scan(&count); err != nil {
			t.Fatal(err)
		}
		expected := 0
		if owner == "owner" {
			expected = 1
		}
		if count != expected {
			t.Fatal("owner RLS did not isolate editor records")
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}
