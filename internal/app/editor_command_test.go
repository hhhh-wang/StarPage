package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type commandEditorRepositoryFixture struct {
	editorRepositoryFixture
	save func(context.Context, identity.Actor, string, editor.Document) (*editor.SaveResult, error)
}

func (r *commandEditorRepositoryFixture) SaveDocumentCommand(ctx context.Context, actor identity.Actor, workID string, input editor.Document) (*editor.SaveResult, error) {
	return r.save(ctx, actor, workID, input)
}

type commandSnapshotFixture struct {
	stateRefreshFixture
	saves int
}

func (r *commandSnapshotFixture) Save(context.Context, int, []byte) error {
	r.saves++
	return nil
}

func TestEditorCommandWaitCanCancelAndBorrowedRequestDoesNotReenter(t *testing.T) {
	service := editorServiceFixture()
	snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
	service.stateStore = snapshot
	calls := 0
	repository := &commandEditorRepositoryFixture{save: func(_ context.Context, actor identity.Actor, workID string, input editor.Document) (*editor.SaveResult, error) {
		calls++
		if actor.TokenID != "current-request-token" || workID != "work-test" {
			t.Error("直接命令没有收到当前请求主体和作品")
		}
		return &editor.SaveResult{Revision: input.Revision + 1, UpdatedAt: time.Now().UTC()}, nil
	}}
	service.documentStore = repository
	ctx, release, err := service.BeginStateMutationContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	before := copyValue(*service.documents["work-test"])
	actor := identity.Actor{UserID: "owner-test", TokenID: "current-request-token"}
	waitContext, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := service.SaveDocumentContext(waitContext, actor, "work-test", before); !errors.Is(err, context.DeadlineExceeded) || calls != 0 || !reflect.DeepEqual(before, *service.documents["work-test"]) {
		release()
		t.Fatal("直接调用没有等待当前写入或取消后推进了候选", err)
	}
	if _, err := service.SaveDocumentContext(ctx, actor, "work-test", before); err != nil || calls != 1 {
		release()
		t.Fatal("请求内直接命令重复等待自己持有的锁", err)
	}
	if err := service.PersistStateMutation(ctx); err != nil || snapshot.saves != 0 {
		release()
		t.Fatal("直接命令之后仍提交了整站快照", err)
	}
	release()
	release()
	if service.currentStateMutation(ctx) != nil {
		t.Fatal("已经结束的请求上下文仍能借用写入口")
	}
	if _, err := service.SaveDocumentContext(context.Background(), actor, "work-test", before); err != nil || calls != 2 {
		t.Fatal("释放请求后独立调用不能取得写入口", err)
	}
}

func TestEditorCommandCommittedSaveRefreshFailureRequiresRecoveryWithoutReplay(t *testing.T) {
	service := editorServiceFixture()
	snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
	service.stateStore = snapshot
	input := copyValue(*service.documents["work-test"])
	input.Meta.Title = "已经提交到仓储的文档"
	committed := service.snapshotForCommandTest(t, input)
	calls := 0
	service.documentStore = &commandEditorRepositoryFixture{save: func(context.Context, identity.Actor, string, editor.Document) (*editor.SaveResult, error) {
		calls++
		snapshot.payload = committed
		snapshot.checkErr = &database.StateConflictError{ExpectedRevision: 1, CurrentRevision: 2}
		snapshot.loadErr = errors.New("isolated read interruption after successful commit")
		return &editor.SaveResult{Revision: input.Revision + 1, UpdatedAt: time.Now().UTC()}, nil
	}}
	actor := identity.Actor{UserID: "owner-test"}
	result, err := service.SaveDocumentContext(context.Background(), actor, "work-test", input)
	if err != nil || result.Revision != 2 || service.documents["work-test"].Revision != 1 || !service.pendingKnownRollback {
		t.Fatal("提交后刷新失败丢失了成功回执或泄露部分缓存", result, err)
	}
	if _, err := service.SaveDocumentContext(context.Background(), actor, "work-test", input); err == nil || calls != 1 {
		t.Fatal("未恢复缓存就重新执行了已提交命令", err)
	}
	snapshot.loadErr = nil
	if err := service.RefreshCommittedState(context.Background()); err != nil || service.documents["work-test"].Revision != 2 || service.documents["work-test"].Meta.Title != input.Meta.Title || service.pendingKnownRollback {
		t.Fatal("恢复没有加载实际提交的文档", err)
	}
}

func (s *Service) snapshotForCommandTest(t *testing.T, input editor.Document) []byte {
	t.Helper()
	state, _, _ := s.snapshotLocked()
	state = copyValue(state)
	input.Revision++
	input.UpdatedAt = time.Now().UTC()
	state.Documents["work-test"] = &input
	state.Works["work-test"].Title = input.Meta.Title
	state.Works["work-test"].UpdatedAt = input.UpdatedAt
	body, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestEditorCommandUnknownOutcomeDoesNotTriggerAggregateReplay(t *testing.T) {
	service := editorServiceFixture()
	snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
	service.stateStore = snapshot
	calls := 0
	service.documentStore = &commandEditorRepositoryFixture{save: func(context.Context, identity.Actor, string, editor.Document) (*editor.SaveResult, error) {
		calls++
		return nil, &database.StateCommitUnconfirmedError{Cause: errors.New("isolated lost commit reply")}
	}}
	ctx, release, err := service.BeginStateMutationContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, err = service.SaveDocumentContext(ctx, identity.Actor{UserID: "owner-test"}, "work-test", copyValue(*service.documents["work-test"]))
	var business *apperr.Error
	if !errors.As(err, &business) || business.Code != 1504 || !service.stateCommitUnconfirmed || calls != 1 {
		t.Fatal("未知提交没有明确阻断写入", err)
	}
	if err := service.PersistStateMutation(ctx); err != nil || snapshot.saves != 0 {
		t.Fatal("未知直接提交被自动回退为整站快照重放", err)
	}
}
