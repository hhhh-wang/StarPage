package app

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func TestLibraryCommandWrappersBorrowRequestAndNeverCacheOrSaveAggregate(t *testing.T) {
	service := contentCommandMemoryService(t)
	actor := contentCommandMemoryAuthor(t, service, "5")
	service.dirty = false
	snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
	service.stateStore = snapshot
	request := context.WithValue(context.Background(), contentRequestContextKey{}, actor.RequestID)
	mutation, release, err := service.BeginStateMutationContext(request)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	at := time.Now().UTC().Add(173 * time.Nanosecond)
	prepared, applied := []string{}, []string{}
	service.contentStore = &contentCommandRepositoryProbe{
		prepare: func(ctx context.Context, current identity.Actor, input content.Command) (*content.CommandPreparation, error) {
			if ctx != mutation || ctx.Value(contentRequestContextKey{}) != actor.RequestID || current != actor {
				t.Error("角色命令准备没有继承当前请求、会话或审计主体")
			}
			prepared = append(prepared, input.Operation)
			return &content.CommandPreparation{Command: input, LibraryUpdatedAt: &at}, nil
		},
		apply: func(ctx context.Context, current identity.Actor, input content.Command, runtime content.CommandRuntime) (*content.CommandResult, error) {
			if ctx != mutation || current != actor || runtime.LibraryUpdatedAt == nil || !runtime.LibraryUpdatedAt.Equal(at) {
				t.Error("角色命令执行丢失真实来源版本或当前请求")
			}
			applied = append(applied, input.Operation)
			return &content.CommandResult{Operation: input.Operation, RequestKey: input.RequestKey, CharacterID: "result", LibraryCharacter: &content.LibraryCharacter{ID: "result", OwnerID: actor.UserID}, Changed: true}, nil
		},
		load: func(context.Context, identity.Actor, string) (*content.CommandResult, error) { return nil, nil },
	}
	before := copyValue(service.characters)
	input := content.LibraryCharacterInput{Name: "当前请求角色"}
	if _, err := service.CreateLibraryCharacterContext(mutation, actor, input, "library-context-create"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateLibraryCharacterContext(mutation, actor, "character", input, "library-context-patch", &at); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteLibraryCharacterContext(mutation, actor, "character", "library-context-delete", &at); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RestoreCharacterVersionContext(mutation, actor, "character", "version", "library-context-restore", &at); err != nil {
		t.Fatal(err)
	}
	if _, err := service.DuplicateLibraryCharacterContext(mutation, actor, "character", "library-context-copy", &at); err != nil {
		t.Fatal(err)
	}
	want := []string{"create_library_character", "patch_library_character", "delete_library_character", "restore_library_character", "duplicate_library_character"}
	if !reflect.DeepEqual(prepared, want) || !reflect.DeepEqual(applied, want) || !reflect.DeepEqual(before, service.characters) {
		t.Fatal("角色五项命令没有直接执行，或把返回资源装入缓存候选")
	}
	if err := service.PersistStateMutation(mutation); err != nil || snapshot.saves != 0 {
		t.Fatal("角色直接命令之后又保存全站快照", err)
	}
}

func TestLibraryCommandReadFailuresReturnNoPartialResultOrPreparedFiles(t *testing.T) {
	service := contentCommandMemoryService(t)
	actor := contentCommandMemoryAuthor(t, service, "5")
	partial := &content.CommandResult{LibraryCharacter: &content.LibraryCharacter{ID: "partial", OwnerID: actor.UserID, Prompt: "读取失败不能返回的作者内容"}}
	writes := 0
	service.contentStore = &contentCommandRepositoryProbe{
		prepare: func(context.Context, identity.Actor, content.Command) (*content.CommandPreparation, error) {
			return &content.CommandPreparation{Result: partial, Artwork: &content.ArtworkSpec{OwnerID: actor.UserID, Prompt: "失败后不得生成"}}, errors.New("isolated library read failure")
		},
		apply: func(context.Context, identity.Actor, content.Command, content.CommandRuntime) (*content.CommandResult, error) {
			writes++
			return partial, nil
		},
		load: func(context.Context, identity.Actor, string) (*content.CommandResult, error) {
			return partial, errors.New("isolated library receipt failure")
		},
	}
	value, err := service.CreateLibraryCharacterContext(context.Background(), actor, content.LibraryCharacterInput{Name: "失败角色"}, "library-failed-prepare")
	var business *apperr.Error
	if value != nil || !errors.As(err, &business) || business.Status != 503 || writes != 0 || len(service.artworks) != 0 || len(service.characters) != 0 {
		t.Fatal("准备读取失败后返回部分角色、执行命令或回退缓存")
	}
	files, err := os.ReadDir(service.cfg.UploadDir)
	if err != nil || len(files) != 0 {
		t.Fatal("准备读取失败仍生成了文件")
	}
	result, err := service.ContentCommandContext(context.Background(), actor, "library-failed-read")
	if result != nil || !errors.As(err, &business) || business.Status != 503 {
		t.Fatal("原角色回执读取失败仍返回部分作者结果")
	}
}

func TestLibraryCommandMemoryPreservesFrozenHistoryCopyAndRevokedSession(t *testing.T) {
	service := contentCommandMemoryService(t)
	actor := contentCommandMemoryAuthor(t, service, "5")
	ctx := context.Background()
	input := content.LibraryCharacterInput{Name: "作者内存角色", Style: "作者自定义画风", Prompt: "原作者内容", Actions: []string{"阅读"}, Expressions: []string{"微笑"}}
	created, err := service.CreateLibraryCharacterContext(ctx, actor, input, "memory-library-original")
	if err != nil {
		t.Fatal(err)
	}
	versions, err := service.CharacterVersions(actor.UserID, created.ID)
	if err != nil || len(versions) != 1 {
		t.Fatal(err)
	}
	input.Name, input.Prompt = "第二版作者角色", "第二版作者内容"
	patched, err := service.UpdateLibraryCharacterContext(ctx, actor, created.ID, input, "memory-library-patch", &created.UpdatedAt)
	if err != nil || patched.Version != 2 {
		t.Fatal("内存角色修改没有追加新版本", err)
	}
	restored, err := service.RestoreCharacterVersionContext(ctx, actor, created.ID, versions[0].ID, "memory-library-restore", &patched.UpdatedAt)
	if err != nil || restored.Version != 3 || restored.Prompt != created.Prompt || restored.Style != created.Style || !restored.CreatedAt.Equal(created.CreatedAt) {
		t.Fatal("内存角色恢复没有保留原作者内容和身份", err)
	}
	copy, err := service.DuplicateLibraryCharacterContext(ctx, actor, created.ID, "memory-library-copy", &restored.UpdatedAt)
	if err != nil || copy.ID == created.ID || copy.Version != 1 || copy.ImageURL != created.ImageURL || copy.Prompt != created.Prompt {
		t.Fatal("内存角色副本覆盖来源或丢失作者内容", err)
	}
	if original, err := service.ContentCommandContext(ctx, actor, "memory-library-original"); err != nil || !reflect.DeepEqual(original.LibraryCharacter, created) {
		t.Fatal("内存原回执被当前角色覆盖", err)
	}
	if err := service.DeleteLibraryCharacterContext(ctx, actor, created.ID, "memory-library-delete", &restored.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if original, err := service.ContentCommandContext(ctx, actor, "memory-library-original"); err != nil || original != nil {
		t.Fatal("合法删除仍保留旧角色原快照", err)
	}
	if original, err := service.ContentCommandContext(ctx, actor, "memory-library-copy"); err != nil || original.LibraryCharacter.ID != copy.ID {
		t.Fatal("删除来源误删独立副本的原结果", err)
	}
	if err := service.DeleteLibraryCharacterContext(ctx, actor, created.ID, "memory-library-delete", &restored.UpdatedAt); err != nil {
		t.Fatal("内存删除原回执不能重用", err)
	}
	service.RevokeUser(actor.TokenID)
	_, err = service.ContentCommandContext(ctx, actor, "memory-library-copy")
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 401 {
		t.Fatal("退出用户仍可重用原角色会话读取回执")
	}
}
