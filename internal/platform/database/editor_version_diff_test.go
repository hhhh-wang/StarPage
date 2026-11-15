package database

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestEditorVersionDiffReadsCurrentSQLAndUncachedImmutableHistory(t *testing.T) {
	store, _, connection, _ := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	current := commandDocument(t, store, "private-work", "原SQL历史标题")
	history := current
	body, err := json.Marshal(history)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,label,document,created_by) VALUES('uncached-sql-history','private-work',$1,'原SQL历史',$2::jsonb,'owner')`, history.Revision, string(body)); err != nil {
		t.Fatal(err)
	}
	current.Revision++
	current.Meta.Title = "当前SQL文档标题"
	body, err = json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE editor_documents SET revision=$1,document=$2::jsonb WHERE work_id='private-work'`, current.Revision, string(body)); err != nil {
		t.Fatal(err)
	}
	result, err := store.LoadVersionDiff(ctx, actor, "private-work", "uncached-sql-history")
	if err != nil || result.BaseLabel != "原SQL历史" || result.TargetRevision != current.Revision || len(result.MetaChanges) != 1 || result.MetaChanges[0].After != current.Meta.Title {
		t.Fatal("版本对比依赖旧兼容缓存而非同事务SQL文档/历史", result, err)
	}
	_, err = store.LoadVersionDiff(ctx, identity.Actor{UserID: "foreign"}, "private-work", "uncached-sql-history")
	requireCommandBusinessError(t, err, 403)
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.LoadVersionDiff(ctx, actor, "private-work", "uncached-sql-history")
	requireCommandBusinessError(t, err, 401)
}
