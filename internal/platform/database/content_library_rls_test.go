package database

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func libraryCommandLimitedStore(t *testing.T, store *StateStore, connection *pgx.Conn) *StateStore {
	t.Helper()
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_") || !schemaPattern.MatchString(schema) {
		t.Fatal("角色库RLS测试必须使用随机隔离schema")
	}
	quoted, role := pgx.Identifier{schema}.Sanitize(), pgx.Identifier{schema + "_library_rls"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+quoted+` TO `+role+`; GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+quoted+` TO `+role); err != nil {
		t.Fatal("无法准备角色库隔离RLS角色")
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("角色库隔离RLS角色清理失败")
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, connection *pgx.Conn) error {
		_, err := connection.Exec(ctx, `SET search_path TO `+quoted+`,public; SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("角色库RLS连接失败")
	}
	t.Cleanup(pool.Close)
	return &StateStore{pool: pool}
}

func TestLibraryCommandsSQLRealRLSChecksCurrentOwnerAndHiddenReferences(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	limited := libraryCommandLimitedStore(t, store, connection)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	created := createLibraryCommandFixtureCharacter(t, limited, actor, "library-rls-created")
	if value, err := limited.LoadContentCommand(ctx, actor, "library-rls-created"); err != nil || value == nil || value.LibraryCharacter.ID != created.CharacterID {
		t.Fatal("真实RLS拒绝当前作者原结果", err)
	}
	var count int
	if err := limited.pool.QueryRow(ctx, `SELECT count(*) FROM library_characters`).Scan(&count); err != nil || count != 0 {
		t.Fatal("没有作者上下文仍可读取私人角色库")
	}
	if value, err := limited.LoadContentCommand(ctx, identity.Actor{UserID: "foreign"}, "library-rls-created"); err != nil || value != nil {
		t.Fatal("真实RLS泄露了其他作者的原角色结果")
	}
	_, err := limited.ApplyContentCommand(ctx, identity.Actor{UserID: "foreign"}, content.Command{Operation: "duplicate_library_character", CharacterID: created.CharacterID, RequestKey: "library-rls-foreign-copy"}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 404)
	foreignReference := idgen.New("library-foreign-source")
	if changed, err := connection.Exec(ctx, `INSERT INTO book_characters(id,work_id,name,source_library_id,status) SELECT $1,w.id,'非本作者SQL引用',$2,'ready' FROM works w JOIN books b ON b.work_id=w.id WHERE w.owner_id='foreign' LIMIT 1`, foreignReference, created.CharacterID); err != nil || changed.RowsAffected() != 1 {
		t.Fatal("无法准备真实SQL跨作者引用保护")
	}
	_, err = limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_library_character", CharacterID: created.CharacterID, RequestKey: "library-rls-hidden-reference"}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 409)
	if _, err := connection.Exec(ctx, `DELETE FROM book_characters WHERE id=$1`, foreignReference); err != nil {
		t.Fatal(err)
	}
	jobID := idgen.New("library-hidden-job")
	body, _ := json.Marshal(map[string]any{"parameters": map[string]string{"characterId": created.CharacterID}})
	if _, err := connection.Exec(ctx, `INSERT INTO generation_jobs(id,owner_id,capability,status,input,queue_name,idempotency_key) VALUES($1,'foreign','character','running',$2::jsonb,'ai',$1)`, jobID, string(body)); err != nil {
		t.Fatal("无法准备只存在SQL中的跨作者生成保护")
	}
	_, err = limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_library_character", CharacterID: created.CharacterID, RequestKey: "library-rls-hidden-generation"}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 409)
	if _, err := connection.Exec(ctx, `UPDATE generation_jobs SET status='failed' WHERE id=$1`, jobID); err != nil {
		t.Fatal(err)
	}
	if _, err := limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_library_character", CharacterID: created.CharacterID, RequestKey: "library-rls-legal-delete"}, content.CommandRuntime{}); err != nil {
		t.Fatal("真实RLS阻止了无引用角色的合法删除", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	_, err = limited.LoadContentCommand(ctx, actor, "library-rls-legal-delete")
	requireCommandBusinessError(t, err, 401)
}
