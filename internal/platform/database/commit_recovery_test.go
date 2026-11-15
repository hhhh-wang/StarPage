package database

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
)

type commitReplyReader struct {
	reader io.Reader
	armed  *atomic.Bool
	buffer []byte
}

func (r *commitReplyReader) Read(body []byte) (int, error) {
	if len(body) == 0 {
		return 0, nil
	}
	if len(r.buffer) == 0 {
		header := make([]byte, 5)
		if _, err := io.ReadFull(r.reader, header); err != nil {
			return 0, err
		}
		length := binary.BigEndian.Uint32(header[1:])
		if length < 4 || length > 64<<20 {
			return 0, errors.New("invalid PostgreSQL test frame")
		}
		payload := make([]byte, int(length)-4)
		if _, err := io.ReadFull(r.reader, payload); err != nil {
			return 0, err
		}
		if header[0] == 'C' && bytes.Equal(payload, []byte("COMMIT\x00")) && r.armed.CompareAndSwap(true, false) {
			return 0, io.EOF
		}
		r.buffer = append(header, payload...)
	}
	n := copy(body, r.buffer)
	r.buffer = r.buffer[n:]
	return n, nil
}

type commitRequestWriter struct {
	writer io.Writer
	armed  *atomic.Bool
}

func (w *commitRequestWriter) Write(body []byte) (int, error) {
	if bytes.Contains(bytes.ToLower(body), []byte("commit\x00")) && w.armed.CompareAndSwap(true, false) {
		return 0, io.ErrClosedPipe
	}
	return w.writer.Write(body)
}

func commitFaultStore(t *testing.T, url, schema string, beforeCommit bool) (*StateStore, *atomic.Bool) {
	t.Helper()
	ctx := context.Background()
	base, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("test store connection unavailable")
	}
	config := base.pool.Config()
	base.Close()
	armed := &atomic.Bool{}
	config.ConnConfig.BuildFrontend = func(reader io.Reader, writer io.Writer) *pgproto3.Frontend {
		if beforeCommit {
			writer = &commitRequestWriter{writer: writer, armed: armed}
		} else {
			reader = &commitReplyReader{reader: reader, armed: armed}
		}
		return pgproto3.NewFrontend(reader, writer)
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	store := &StateStore{pool: pool}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return store, armed
}

func TestStateCommitLostReplyCanBeConfirmedAfterNewerReplicaWrite(t *testing.T) {
	url, schema, connection := databaseFixture(t, "000006_application_state.sql", "000040_application_state_revision.sql", "000042_application_state_commits.sql")
	ctx := context.Background()
	store, armed := commitFaultStore(t, url, schema, false)
	if err := store.Save(ctx, 1, []byte(`{"value":"before"}`)); err != nil {
		t.Fatal(err)
	}
	armed.Store(true)
	err := store.Save(ctx, 1, []byte(`{"value":"pending"}`))
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) || armed.Load() || store.pendingCommit == nil {
		t.Fatal("丢失实际 COMMIT 响应后没有保留未确认状态", err)
	}
	replica, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if _, _, err := replica.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := replica.Save(ctx, 1, []byte(`{"value":"newer"}`)); err != nil {
		t.Fatal(err)
	}
	blocking, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockStateCommit(ctx, blocking); err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := store.ResolvePendingCommit(deadline); err == nil || store.pendingCommit.resolved {
		t.Fatal("其他事务尚未结束时提前确认了提交")
	}
	if err := blocking.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	outcome, err := store.ResolvePendingCommit(ctx)
	if err != nil || !outcome.Known || !outcome.Committed {
		t.Fatal("最新快照变化后未能通过原回执确认历史提交", outcome, err)
	}
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, []byte(`{"value":"after-recovery"}`)); err != nil {
		t.Fatal("确认并刷新后仍无法保存", err)
	}
	var revision, receiptCount int64
	if err := connection.QueryRow(ctx, "SELECT state_revision FROM application_state").Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, "SELECT count(*) FROM application_state_commits").Scan(&receiptCount); err != nil || revision != 4 || receiptCount != 4 {
		t.Fatal("提交回执与成功版本不一致", revision, receiptCount, err)
	}
}

func TestStateCommitConnectionFailureBeforeCommitConfirmsRollback(t *testing.T) {
	url, schema, connection := databaseFixture(t, "000006_application_state.sql", "000040_application_state_revision.sql", "000042_application_state_commits.sql")
	ctx := context.Background()
	store, armed := commitFaultStore(t, url, schema, true)
	if err := store.Save(ctx, 1, []byte(`{"value":"before"}`)); err != nil {
		t.Fatal(err)
	}
	armed.Store(true)
	err := store.Save(ctx, 1, []byte(`{"value":"not-committed"}`))
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) || armed.Load() || store.pendingCommit == nil {
		t.Fatal("实际 COMMIT 发送失败未被识别为未知结果", err)
	}
	outcome, err := store.ResolvePendingCommit(ctx)
	if err != nil || !outcome.Known || outcome.Committed {
		t.Fatal("回滚事务被当作提交成功", outcome, err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil || !jsonEqual(payload, []byte(`{"value":"before"}`)) {
		t.Fatal("提交前断线改变了持久状态", err)
	}
	if err := store.Save(ctx, 1, []byte(`{"value":"explicit-retry"}`)); err != nil {
		t.Fatal("确认回滚后不能显式重试", err)
	}
	var count int
	if err := connection.QueryRow(ctx, "SELECT count(*) FROM application_state_commits").Scan(&count); err != nil || count != 2 {
		t.Fatal("回滚事务产生了成功回执", count, err)
	}
}

func TestStateCommitReceiptCorruptionKeepsOutcomeUnknown(t *testing.T) {
	url, schema, connection := databaseFixture(t, "000006_application_state.sql", "000040_application_state_revision.sql", "000042_application_state_commits.sql")
	store, armed := commitFaultStore(t, url, schema, false)
	ctx := context.Background()
	armed.Store(true)
	if err := store.Save(ctx, 1, []byte(`{"value":"first"}`)); err == nil || store.pendingCommit == nil {
		t.Fatal("未注入首个提交响应丢失", err)
	}
	if _, err := connection.Exec(ctx, "UPDATE application_state_commits SET payload_hash=repeat('0',64) WHERE commit_id=$1", store.pendingCommit.id); err != nil {
		t.Fatal(err)
	}
	if outcome, err := store.ResolvePendingCommit(ctx); err == nil || outcome.Known || store.pendingCommit.resolved {
		t.Fatal("不匹配的回执确认了原提交", outcome, err)
	}
	var unknown *StateCommitUnconfirmedError
	if err := store.Save(ctx, 1, []byte(`{"value":"blocked"}`)); !errors.As(err, &unknown) {
		t.Fatal("未核对原提交就发起了第二次保存", err)
	}
	var count int
	if err := connection.QueryRow(ctx, "SELECT count(*) FROM application_state_commits").Scan(&count); err != nil || count != 1 {
		t.Fatal("未确认的后续写入改变了数据库", count, err)
	}
}

func TestEditorInitialProjectionDoesNotOverwriteExistingDocument(t *testing.T) {
	for _, mismatch := range []string{"older-revision", "schema", "updater", "updated-at"} {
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
			projection := editorProjectionFixture()
			if err := store.Save(ctx, 1, encodeProjection(t, projection)); err != nil {
				t.Fatal(err)
			}
			switch mismatch {
			case "older-revision":
				projection.Documents["work"].Revision = 2
				projection.Documents["work"].Pages[0].Objects[0].Props["text"] = "不能覆盖原 SQL 文档"
			case "schema":
				_, err = connection.Exec(ctx, "UPDATE editor_documents SET schema_version=2")
			case "updater":
				_, err = connection.Exec(ctx, "UPDATE editor_documents SET updated_by=NULL")
			case "updated-at":
				_, err = connection.Exec(ctx, "UPDATE editor_documents SET updated_at=updated_at+interval '1 second'")
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := connection.Exec(ctx, "UPDATE application_state SET payload=$1::jsonb,editor_projection_version=0", string(encodeProjection(t, projection))); err != nil {
				t.Fatal(err)
			}
			if _, _, err := store.Load(ctx); err != nil {
				t.Fatal(err)
			}
			var before []byte
			if err := connection.QueryRow(ctx, "SELECT to_jsonb(editor_documents) FROM editor_documents").Scan(&before); err != nil {
				t.Fatal(err)
			}
			if err := store.InitializeEditorProjection(ctx, 1, encodeProjection(t, projection)); err == nil {
				t.Fatal("第一次回填覆盖了已有不同的 SQL 文档")
			}
			var after []byte
			if err := connection.QueryRow(ctx, "SELECT to_jsonb(editor_documents) FROM editor_documents").Scan(&after); err != nil || !jsonEqual(before, after) {
				t.Fatal("回填冲突后文档行仍然改变", err)
			}
			var marker int
			if err := connection.QueryRow(ctx, "SELECT editor_projection_version FROM application_state").Scan(&marker); err != nil || marker != 0 {
				t.Fatal("失败回填仍将切换标记推进", err)
			}
		})
	}
}
