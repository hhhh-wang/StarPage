package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type editorRepositoryFixture struct {
	committed persistedState
	fail      error
	receipt   *editor.SaveResult
	saves     int
}

func (r *editorRepositoryFixture) LoadDocument(_ context.Context, _ string, workID string) (*editor.Document, error) {
	return r.committed.Documents[workID], nil
}
func (r *editorRepositoryFixture) LoadRevisions(_ context.Context, _ string, workID string) ([]editor.Revision, error) {
	var result []editor.Revision
	for _, revision := range r.committed.Revisions[workID] {
		result = append(result, *revision)
	}
	return result, nil
}
func (r *editorRepositoryFixture) LoadSaveReceipt(context.Context, string, string, string) (*editor.SaveResult, error) {
	return r.receipt, nil
}
func (r *editorRepositoryFixture) SaveEditorState(_ context.Context, _ int, body []byte, receipt editor.SaveReceipt) error {
	r.saves++
	if r.fail != nil {
		return r.fail
	}
	if err := json.Unmarshal(body, &r.committed); err != nil {
		return err
	}
	result := receipt.Result
	r.receipt = &result
	return nil
}

func TestCommittedEditorSaveDoesNotAdvanceCacheOnConfirmedRollback(t *testing.T) {
	s := editorServiceFixture()
	store := &editorRepositoryFixture{fail: errors.New("transaction rollback")}
	s.documentStore = store
	beforeDocument, beforeWork := copyValue(*s.documents["work-test"]), copyValue(*s.works["work-test"])
	input := copyValue(beforeDocument)
	input.Meta.Title = "未提交的文档"
	if _, err := s.SaveDocument("owner-test", "work-test", input); err == nil {
		t.Fatal("数据库错误未上报")
	}
	if !reflect.DeepEqual(*s.documents["work-test"], beforeDocument) || !reflect.DeepEqual(*s.works["work-test"], beforeWork) || len(s.revisions["work-test"]) != 0 {
		t.Fatal("回滚后缓存文档/作品/历史仍推进")
	}
	store.fail = nil
	result, err := s.SaveDocument("owner-test", "work-test", input)
	if err != nil || result.Revision != 2 || store.committed.Documents["work-test"].Revision != 2 || store.committed.Works["work-test"].Title != input.Meta.Title || len(store.committed.Revisions["work-test"]) != 1 {
		t.Fatal("文档/作品/历史没有同快照提交", err)
	}
	if _, err := s.SaveDocument("owner-test", "work-test", input); err != nil || store.saves != 2 {
		t.Fatal("相同输入回执重复保存", err)
	}
}

func TestCommittedEditorUnknownAndStateConflictRemainClosedAndReadsUseCommittedData(t *testing.T) {
	for _, failure := range []error{&database.StateCommitUnconfirmedError{Cause: errors.New("lost commit response")}, &database.StateConflictError{ExpectedRevision: 1, CurrentRevision: 2}} {
		s := editorServiceFixture()
		store := &editorRepositoryFixture{fail: failure, committed: persistedState{Documents: map[string]*editor.Document{"work-test": copyPointer(*s.documents["work-test"])}}}
		s.documentStore = store
		input := copyValue(*s.documents["work-test"])
		input.Meta.Title = "尚未确认的提交"
		if _, err := s.SaveDocument("owner-test", "work-test", input); err == nil {
			t.Fatal("未知结果未上报")
		}
		if err := s.EnsureWriteState(context.Background()); err == nil {
			t.Fatal("旧快照继续写入")
		}
		actual, err := s.GetDocument("owner-test", "work-test")
		if err != nil || actual.Meta.Title == input.Meta.Title || actual.Revision != 1 {
			t.Fatal("读取了未提交候选缓存")
		}
	}
}

func copyPointer[T any](value T) *T { result := copyValue(value); return &result }
