package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type contentRequestContextKey struct{}

type contentCommandRepositoryProbe struct {
	content.Repository
	prepare func(context.Context, identity.Actor, content.Command) (*content.CommandPreparation, error)
	apply   func(context.Context, identity.Actor, content.Command, content.CommandRuntime) (*content.CommandResult, error)
	load    func(context.Context, identity.Actor, string) (*content.CommandResult, error)
}

func (p *contentCommandRepositoryProbe) PrepareContentCommand(ctx context.Context, actor identity.Actor, input content.Command) (*content.CommandPreparation, error) {
	return p.prepare(ctx, actor, input)
}

func (p *contentCommandRepositoryProbe) ApplyContentCommand(ctx context.Context, actor identity.Actor, input content.Command, runtime content.CommandRuntime) (*content.CommandResult, error) {
	return p.apply(ctx, actor, input, runtime)
}

func (p *contentCommandRepositoryProbe) LoadContentCommand(ctx context.Context, actor identity.Actor, key string) (*content.CommandResult, error) {
	return p.load(ctx, actor, key)
}

func contentCommandMemoryService(t *testing.T) *Service {
	t.Helper()
	cfg := config.Config{Environment: "test", UploadDir: t.TempDir(), ExternalWorker: true, SessionSecret: orgTestSecret(t), AdminSessionSecret: orgTestSecret(t), OrgSessionSecret: orgTestSecret(t), AdminMFAEncryptionKey: orgTestSecret(t)}
	service := newService(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(service.Close)
	return service
}

func contentCommandMemoryAuthor(t *testing.T, service *Service, suffix string) identity.Actor {
	t.Helper()
	session, err := service.Register(RegisterInput{Phone: "1" + strings.Repeat("0", 9) + suffix, Password: orgTestSecret(t), Nickname: "内容原请求作者", AgreeTerms: true, AgreePrivacy: true})
	if err != nil {
		t.Fatal("内容测试作者创建失败")
	}
	claims, err := service.userTokens.Parse(session.AccessToken)
	if err != nil {
		t.Fatal("内容测试会话签发失败")
	}
	return identity.Actor{UserID: session.User.ID, TokenID: claims.JTI, RequestID: orgTestSecret(t)}
}

func TestContentCommandBorrowsRequestContextAndNeverSavesAggregate(t *testing.T) {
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
	prepared, applied := []string{}, []string{}
	bookTime, workTime := time.Now().UTC(), time.Now().UTC().Add(time.Microsecond)
	service.contentStore = &contentCommandRepositoryProbe{
		prepare: func(ctx context.Context, current identity.Actor, input content.Command) (*content.CommandPreparation, error) {
			if ctx != mutation || ctx.Value(contentRequestContextKey{}) != actor.RequestID || current != actor {
				t.Error("准备命令丢失当前请求、登记会话或审计主体")
			}
			prepared = append(prepared, input.Operation)
			return &content.CommandPreparation{Command: input, WorkUpdatedAt: &workTime, BookUpdatedAt: &bookTime}, nil
		},
		apply: func(ctx context.Context, current identity.Actor, input content.Command, runtime content.CommandRuntime) (*content.CommandResult, error) {
			if ctx != mutation || current != actor || runtime.WorkUpdatedAt == nil || !runtime.WorkUpdatedAt.Equal(workTime) || runtime.BookUpdatedAt == nil || !runtime.BookUpdatedAt.Equal(bookTime) {
				t.Error("执行命令更换上下文或丢失真实准备来源版本")
			}
			applied = append(applied, input.Operation)
			return &content.CommandResult{Operation: input.Operation, RequestKey: input.RequestKey, WorkID: input.WorkID, Changed: true}, nil
		},
		load: func(ctx context.Context, current identity.Actor, key string) (*content.CommandResult, error) {
			if ctx != mutation || current != actor || key != "original-content-result" {
				t.Error("原请求查询改变了当前主体或请求范围")
			}
			return &content.CommandResult{RequestKey: key}, nil
		},
	}
	operations := []string{"create_work", "patch_work", "delete_work", "restore_work", "purge_work", "duplicate_work", "create_series", "patch_series", "reorder_series", "patch_book", "add_character", "delete_character", "use_library_character"}
	before := copyValue(service.works)
	waiting, cancel := context.WithTimeout(request, 20*time.Millisecond)
	defer cancel()
	if _, err := service.RunContentCommandContext(waiting, actor, content.Command{Operation: "delete_work", RequestKey: "cancelled-content", WorkID: "work"}); !errors.Is(err, context.DeadlineExceeded) || len(prepared) != 0 {
		t.Fatal("等待内容写入口取消后仍准备或执行命令", err)
	}
	for _, operation := range operations {
		if _, err := service.RunContentCommandContext(mutation, actor, content.Command{Operation: operation, RequestKey: "request-" + operation, WorkID: "work", SeriesID: "series", CharacterID: "character"}); err != nil {
			t.Fatal("内容命令重入已持有的请求锁或回退旧内存写入", operation, err)
		}
	}
	if _, err := service.ContentCommandContext(mutation, actor, "original-content-result"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(operations, prepared) || !reflect.DeepEqual(operations, applied) || !reflect.DeepEqual(before, service.works) {
		t.Fatal("直接端口重复执行或把仓储结果当成缓存候选")
	}
	if err := service.PersistStateMutation(mutation); err != nil || snapshot.saves != 0 {
		t.Fatal("直接内容命令之后又保存了全站快照", err)
	}
}

func TestContentCommandPrepareReplayFailureAndUnknownCommitStayClosed(t *testing.T) {
	for _, phase := range []string{"original", "prepare_failure", "apply_failure", "unknown_commit"} {
		t.Run(phase, func(t *testing.T) {
			service := contentCommandMemoryService(t)
			actor := contentCommandMemoryAuthor(t, service, "5")
			service.dirty = false
			snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
			service.stateStore = snapshot
			input := content.Command{Operation: "delete_work", WorkID: "work", RequestKey: "original-content-command"}
			original := &content.CommandResult{Operation: input.Operation, RequestKey: input.RequestKey, WorkID: input.WorkID, Changed: true}
			prepareCalls, writes, reads := 0, 0, 0
			service.contentStore = &contentCommandRepositoryProbe{
				prepare: func(context.Context, identity.Actor, content.Command) (*content.CommandPreparation, error) {
					prepareCalls++
					if phase == "prepare_failure" {
						return nil, errors.New("isolated content prepare failure")
					}
					plan := &content.CommandPreparation{Command: input}
					if phase == "original" {
						plan.Result = original
					}
					return plan, nil
				},
				apply: func(context.Context, identity.Actor, content.Command, content.CommandRuntime) (*content.CommandResult, error) {
					writes++
					if phase == "unknown_commit" {
						return nil, &database.StateCommitUnconfirmedError{Cause: errors.New("isolated content commit reply loss")}
					}
					return nil, errors.New("isolated content apply failure")
				},
				load: func(_ context.Context, current identity.Actor, key string) (*content.CommandResult, error) {
					reads++
					if current != actor || key != input.RequestKey {
						t.Error("原请求读取越过当前主体和原标识")
					}
					return original, nil
				},
			}
			mutation, release, err := service.BeginStateMutationContext(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			result, err := service.RunContentCommandContext(mutation, actor, input)
			if phase == "original" {
				if err != nil || result != original || writes != 0 || len(service.artworks) != 0 {
					t.Fatal("已有原结果仍执行内容命令或创建封面", err)
				}
			} else {
				var business *apperr.Error
				if !errors.As(err, &business) || business.Status != 503 || strings.Contains(business.Message, "isolated") || len(service.works) != 0 {
					t.Fatal("仓储故障回退为内存写入或泄露内部异常", err)
				}
				if phase == "unknown_commit" {
					if business.Code != 1504 || !service.stateCommitUnconfirmed || writes != 1 {
						t.Fatal("未知提交未阻止后续写入", err)
					}
					if _, err := service.RunContentCommandContext(mutation, actor, input); err == nil || writes != 1 {
						t.Fatal("未知提交自动重新执行了内容输入", err)
					}
					if read, err := service.ContentCommandContext(mutation, actor, input.RequestKey); err != nil || read != original || reads != 1 {
						t.Fatal("未知提交后不能只读核对原请求", err)
					}
				}
			}
			if prepareCalls == 0 {
				t.Fatal("没有经过当前准备和原回执检查")
			}
			if err := service.PersistStateMutation(mutation); err != nil || snapshot.saves != 0 {
				t.Fatal("已有原结果或明确/未知失败仍重放了全站快照", err)
			}
		})
	}
}

func TestContentCommandMemoryExactVersionsOriginalReadsAndRevokedActor(t *testing.T) {
	service := contentCommandMemoryService(t)
	actor := contentCommandMemoryAuthor(t, service, "5")
	ctx := context.Background()
	series, err := service.CreateSeriesContext(ctx, actor, CreateSeriesInput{Title: "内存真实系列"}, "memory-content-series")
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.CreateWorkContext(ctx, actor, content.CreateWorkInput{Title: "内存原作品", SeriesID: series.ID}, "memory-content-created")
	if err != nil {
		t.Fatal(err)
	}
	actual := time.Now().UTC().Truncate(time.Microsecond).Add(187 * time.Nanosecond)
	service.works[created.Work.ID].UpdatedAt = actual
	service.books[created.Work.ID].UpdatedAt = actual
	service.series[series.ID].UpdatedAt = actual
	wrong := actual.Add(time.Nanosecond)
	for _, input := range []content.Command{
		{Operation: "delete_work", WorkID: created.Work.ID}, {Operation: "restore_work", WorkID: created.Work.ID}, {Operation: "duplicate_work", WorkID: created.Work.ID}, {Operation: "purge_work", WorkID: created.Work.ID},
		{Operation: "reorder_series", SeriesID: series.ID, WorkOrder: []string{created.Work.ID}}, {Operation: "use_library_character", WorkID: created.Work.ID, CharacterID: "not-yet-used"},
	} {
		input.RequestKey, input.ExpectedUpdatedAt = "memory-version-"+input.Operation, &wrong
		_, err := service.RunContentCommandContext(ctx, actor, input)
		var business *apperr.Error
		if !errors.As(err, &business) || business.Status != 409 {
			t.Fatal("同微秒的不同原版本没有拒绝", input.Operation, err)
		}
	}
	subtitle := "精确原版本已更新"
	input := content.Command{Operation: "patch_work", WorkID: created.Work.ID, RequestKey: "memory-content-original-patch", ExpectedUpdatedAt: &actual, WorkPatch: &content.WorkPatch{Subtitle: &subtitle}}
	original, err := service.RunContentCommandContext(ctx, actor, input)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().UTC().Add(time.Hour)
	service.users[actor.UserID].RateLimitedUntil = &until
	for _, action := range []string{"read", "replay"} {
		var result *content.CommandResult
		if action == "read" {
			result, err = service.ContentCommandContext(ctx, actor, input.RequestKey)
		} else {
			result, err = service.RunContentCommandContext(ctx, actor, input)
		}
		if err != nil || !reflect.DeepEqual(result, original) {
			t.Fatal("限流期间不能核对原成功结果", action, err)
		}
	}
	service.RevokeUser(actor.TokenID)
	_, err = service.ContentCommandContext(ctx, actor, input.RequestKey)
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 401 {
		t.Fatal("原回执查询接受已撤销会话", err)
	}
}

func TestContentCommandMemoryCopyAndPurgePreserveIndependentSource(t *testing.T) {
	service := contentCommandMemoryService(t)
	actor := contentCommandMemoryAuthor(t, service, "5")
	ctx := context.Background()
	created, err := service.CreateWorkContext(ctx, actor, content.CreateWorkInput{Title: "复制原字段"}, "memory-copy-source")
	if err != nil {
		t.Fatal(err)
	}
	character, err := service.AddCharacterContext(ctx, actor, created.Work.ID, content.CreateCharacterInput{Name: "独立角色来源"}, "memory-copy-character")
	if err != nil {
		t.Fatal(err)
	}
	document := copyValue(*service.documents[created.Work.ID])
	if len(document.Pages[0].Objects) == 0 {
		document.Pages[0].Objects = []editor.CanvasObject{{ID: "memory-copy-text", Type: "text", Width: 300, Height: 100, Visible: true, Props: map[string]any{"text": "原作者字体正文", "fontFamily": "KaiTi", "characterId": character.ID}}}
	} else {
		document.Pages[0].Objects[0].Props["fontFamily"], document.Pages[0].Objects[0].Props["characterId"] = "KaiTi", character.ID
	}
	if _, err := service.SaveDocument(actor.UserID, created.Work.ID, document); err != nil {
		t.Fatal(err)
	}
	shots := []content.Shot{{ID: "memory-copy-shot", PageID: document.Pages[0].ID}}
	if _, err := service.PatchBookContext(ctx, actor, created.Work.ID, content.BookPatch{Shots: &shots}, "memory-copy-shots"); err != nil {
		t.Fatal(err)
	}
	copy, err := service.RunContentCommandContext(ctx, actor, content.Command{Operation: "duplicate_work", RequestKey: "memory-copy-original", WorkID: created.Work.ID})
	if err != nil || copy.Document.Pages[0].ID == document.Pages[0].ID || copy.Book.Shots[0].PageID != copy.Document.Pages[0].ID || copy.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || copy.Document.Pages[0].Objects[0].Props["characterId"] != copy.Book.Characters[0].ID {
		t.Fatal("复制没有重映射角色对象/分镜页引用或丢失原字体", err)
	}
	if _, err := service.RunContentCommandContext(ctx, actor, content.Command{Operation: "delete_work", RequestKey: "memory-purge-delete", WorkID: created.Work.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RunContentCommandContext(ctx, actor, content.Command{Operation: "purge_work", RequestKey: "memory-purge-original", WorkID: created.Work.ID}); err != nil {
		t.Fatal(err)
	}
	if service.works[created.Work.ID] != nil || service.works[copy.WorkID] == nil || service.characters[character.ID] == nil {
		t.Fatal("purge遗留目标作品或误删独立副本/角色库")
	}
	for _, command := range service.contentCommands {
		if command.WorkID == created.Work.ID && command.Operation != "purge_work" {
			t.Fatal("purge遗留包含旧目标私有正文的冻结回执")
		}
	}
	body, err := json.Marshal(service.contentCommands)
	if err != nil || strings.Contains(string(body), "memory-copy-source") || strings.Contains(string(body), "memory-copy-original") {
		t.Fatal("purge未移除涉及原作品的创建和复制回执")
	}
}
