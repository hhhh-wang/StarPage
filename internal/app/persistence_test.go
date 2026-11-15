package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type testSnapshotStore struct {
	save func(context.Context, int, []byte) error
}

func (s testSnapshotStore) Save(ctx context.Context, version int, body []byte) error {
	return s.save(ctx, version, body)
}
func (s testSnapshotStore) Close() {}

func TestFailedSnapshotCommitRemainsDirtyAndCanRecover(t *testing.T) {
	s := editorServiceFixture()
	s.cfg.UploadDir = t.TempDir()
	fail := true
	var persisted persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, version int, body []byte) error {
		if version != applicationStateVersion {
			t.Fatal("快照版本错误")
		}
		if fail {
			return errors.New("storage unavailable")
		}
		return json.Unmarshal(body, &persisted)
	}}
	input := copyValue(*s.documents["work-test"])
	input.Meta.Title = "待持久化的修改"
	if _, err := s.SaveDocument("owner-test", "work-test", input); err != nil {
		t.Fatal(err)
	}
	s.MarkDirty()
	if err := s.Persist(context.Background()); err == nil {
		t.Fatal("存储故障未向上传播")
	}
	if !s.dirty {
		t.Fatal("失败提交清除了待保存标记")
	}
	fail = false
	if err := s.Persist(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.dirty || persisted.Documents["work-test"].Meta.Title != "待持久化的修改" || persisted.Documents["work-test"].Revision != 2 {
		t.Fatal("恢复未持久化实际文档状态")
	}
}

func TestSnapshotCommitDoesNotClearNewerConcurrentChanges(t *testing.T) {
	s := editorServiceFixture()
	s.cfg.UploadDir = t.TempDir()
	entered := make(chan struct{})
	release := make(chan struct{})
	var snapshots []persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, _ int, body []byte) error {
		var state persistedState
		if err := json.Unmarshal(body, &state); err != nil {
			return err
		}
		snapshots = append(snapshots, state)
		if len(snapshots) == 1 {
			close(entered)
			<-release
		}
		return nil
	}}
	s.MarkDirty()
	committed := make(chan error, 1)
	go func() { committed <- s.Persist(context.Background()) }()
	<-entered
	input := copyValue(*s.documents["work-test"])
	input.Meta.Title = "提交期间的新修改"
	if _, err := s.SaveDocument("owner-test", "work-test", input); err != nil {
		t.Fatal(err)
	}
	s.MarkDirty()
	close(release)
	if err := <-committed; err != nil {
		t.Fatal(err)
	}
	if !s.dirty {
		t.Fatal("旧快照提交清除了新修改")
	}
	if err := s.Persist(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.dirty || len(snapshots) != 2 || snapshots[0].Documents["work-test"].Meta.Title == snapshots[1].Documents["work-test"].Meta.Title {
		t.Fatal("没有补存新快照")
	}
}
