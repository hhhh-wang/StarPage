package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type stateRefreshFixture struct {
	payload  []byte
	checkErr error
	loadErr  error
	loads    int
}

func (r *stateRefreshFixture) Save(context.Context, int, []byte) error { return nil }
func (r *stateRefreshFixture) Close()                                  {}
func (r *stateRefreshFixture) CheckRevision(context.Context) error     { return r.checkErr }
func (r *stateRefreshFixture) Load(context.Context) (int, []byte, error) {
	r.loads++
	if r.loadErr != nil {
		return 0, nil, r.loadErr
	}
	r.checkErr = nil
	return applicationStateVersion, append([]byte(nil), r.payload...), nil
}

func committedStateBody(t *testing.T, service *Service) []byte {
	t.Helper()
	state, _, _ := service.snapshotLocked()
	body, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestStateRefreshWaitCanCancelWithoutReplacingActiveMutation(t *testing.T) {
	service := editorServiceFixture()
	store := &stateRefreshFixture{payload: committedStateBody(t, service)}
	service.stateStore = store
	release, err := service.BeginStateMutation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	service.documents["work-test"].Meta.Title = "正在处理的修改"
	store.checkErr = &database.StateConflictError{ExpectedRevision: 1, CurrentRevision: 2}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := service.RefreshCommittedState(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("等待中的刷新没有响应取消：%v", err)
	}
	if store.loads != 0 || service.documents["work-test"].Meta.Title != "正在处理的修改" {
		t.Fatal("刷新覆盖了尚未结束的写入")
	}
	release()
	if err := service.RefreshCommittedState(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.loads != 1 || service.documents["work-test"].Meta.Title != "原始作品" {
		t.Fatal("释放入口后未读取已提交状态")
	}
}

func TestStateRefreshPreservesDirtyStateUnlessRollbackIsKnown(t *testing.T) {
	service := editorServiceFixture()
	store := &stateRefreshFixture{payload: committedStateBody(t, service), checkErr: &database.StateConflictError{ExpectedRevision: 1, CurrentRevision: 2}}
	service.stateStore = store
	service.documents["work-test"].Meta.Title = "尚未确认的本地变更"
	service.MarkDirty()
	if err := service.RefreshCommittedState(context.Background()); err == nil {
		t.Fatal("未确认的本地变更被当成已回滚")
	}
	if store.loads != 0 || service.documents["work-test"].Meta.Title != "尚未确认的本地变更" {
		t.Fatal("丢弃了尚未确认的本地变更")
	}
	service.stateConflict, service.pendingKnownRollback = true, true
	if err := service.RefreshCommittedState(context.Background()); err != nil {
		t.Fatal(err)
	}
	if service.dirty || service.stateConflict || service.pendingKnownRollback || service.documents["work-test"].Meta.Title != "原始作品" {
		t.Fatal("确认回滚后的旧候选状态仍阻断后续操作")
	}
	release, err := service.BeginStateMutation(context.Background())
	if err != nil {
		t.Fatal("恢复后仍不能进入写入", err)
	}
	release()
}

func TestStateRefreshDocumentReceiptRequiresExactRevisionAndTime(t *testing.T) {
	service := editorServiceFixture()
	store := &stateRefreshFixture{payload: committedStateBody(t, service)}
	service.stateStore = store
	updatedAt := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	expected := editor.SaveResult{Revision: 2, UpdatedAt: updatedAt}
	repository := &editorRepositoryFixture{receipt: &editor.SaveResult{Revision: 2, UpdatedAt: updatedAt.Add(time.Second)}}
	service.documentStore = repository
	service.stateCommitUnconfirmed = true
	service.pendingReceipt = &editor.SaveReceipt{OwnerID: "owner-test", WorkID: "work-test", RequestKey: "same-input", Result: expected}
	if err := service.RefreshCommittedState(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !service.stateCommitUnconfirmed || service.pendingReceipt == nil {
		t.Fatal("相同版本的另一份回执解锁了未确认提交")
	}
	repository.receipt = &editor.SaveResult{Revision: 2, UpdatedAt: updatedAt.Truncate(time.Microsecond)}
	if err := service.RefreshCommittedState(context.Background()); err != nil {
		t.Fatal(err)
	}
	if service.stateCommitUnconfirmed || service.pendingReceipt != nil {
		t.Fatal("精确回执未能确认原提交；未兼容 PostgreSQL 微秒精度")
	}
}

func TestStateRefreshReadFailureDoesNotExposePartialCache(t *testing.T) {
	for _, failure := range []struct {
		name    string
		body    []byte
		readErr error
	}{
		{name: "connection", readErr: errors.New("test connection unavailable")},
		{name: "json", body: []byte("{")},
		{name: "schema", body: []byte(`{"schemaVersion":0,"works":{}}`)},
	} {
		t.Run(failure.name, func(t *testing.T) {
			service := editorServiceFixture()
			before := copyValue(*service.documents["work-test"])
			service.stateStore = &stateRefreshFixture{payload: failure.body, loadErr: failure.readErr, checkErr: &database.StateConflictError{ExpectedRevision: 1, CurrentRevision: 2}}
			if err := service.RefreshCommittedState(context.Background()); err == nil {
				t.Fatal("无效的持久状态没有报错")
			}
			if !reflect.DeepEqual(before, *service.documents["work-test"]) || !service.stateConflict {
				t.Fatal("读取失败后暴露了部分恢复状态")
			}
		})
	}
}

type resolvableStateRefreshFixture struct {
	stateRefreshFixture
	outcome database.StateCommitResolution
	err     error
}

func (r *resolvableStateRefreshFixture) ResolvePendingCommit(context.Context) (database.StateCommitResolution, error) {
	return r.outcome, r.err
}

func TestStateRefreshKnownCommitOutcomeRestoresLatestStateWithoutReplaying(t *testing.T) {
	for _, committed := range []bool{true, false} {
		t.Run(map[bool]string{true: "committed", false: "rolled-back"}[committed], func(t *testing.T) {
			service := editorServiceFixture()
			service.documents["work-test"].Meta.Title = "另一个实例的最新内容"
			latest := committedStateBody(t, service)
			service.documents["work-test"].Meta.Title = "原来未确认的候选内容"
			service.pendingState = committedStateBody(t, service)
			service.stateCommitUnconfirmed, service.dirty = true, true
			service.stateStore = &resolvableStateRefreshFixture{stateRefreshFixture: stateRefreshFixture{payload: latest}, outcome: database.StateCommitResolution{Known: true, Committed: committed}}
			if err := service.RefreshCommittedState(context.Background()); err != nil {
				t.Fatal(err)
			}
			if service.stateCommitUnconfirmed || service.dirty || service.pendingState != nil || service.documents["work-test"].Meta.Title != "另一个实例的最新内容" {
				t.Fatal("已确认的历史结果阻断了最新状态，或重放了旧候选内容")
			}
			if err := service.EnsureWriteState(context.Background()); err != nil {
				t.Fatal("核对并刷新后仍不能继续写入", err)
			}
		})
	}
}

func TestStateRefreshCommitVerificationFailureKeepsCandidateClosed(t *testing.T) {
	service := editorServiceFixture()
	before := copyValue(*service.documents["work-test"])
	service.stateCommitUnconfirmed = true
	service.stateStore = &resolvableStateRefreshFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}, err: errors.New("test receipt read failed")}
	if err := service.RefreshCommittedState(context.Background()); err == nil || !service.stateCommitUnconfirmed {
		t.Fatal("回执核对失败后解锁了写入")
	}
	if !reflect.DeepEqual(before, *service.documents["work-test"]) {
		t.Fatal("回执核对失败仍替换了缓存")
	}
}
