package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func TestAdminContentCommandWrappersBorrowContextAndDirectPublicCalls(t *testing.T) {
	service := contentCommandMemoryService(t)
	actor := identity.Actor{AdminID: "current-administrator", TokenID: "current-access-session", Role: "auditor", RequestID: "curation-request"}
	service.dirty = false
	snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
	service.stateStore = snapshot
	request := context.WithValue(context.Background(), contentRequestContextKey{}, actor.RequestID)
	mutation, release, err := service.BeginStateMutationContext(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if release != nil {
			release()
		}
	}()
	at := time.Date(2026, 1, 1, 0, 0, 0, 123456789, time.UTC)
	style, title := "原分类", "原系列"
	workInput := AdminWorkPatch{Style: &style, ExpectedUpdatedAt: &at}
	seriesInput := AdminSeriesPatch{Title: &title, ExpectedUpdatedAt: &at}
	publicPhase := false
	prepared, applied := []content.Command{}, []string{}
	service.contentStore = &contentCommandRepositoryProbe{
		prepare: func(ctx context.Context, current identity.Actor, input content.Command) (*content.CommandPreparation, error) {
			if current != actor {
				t.Error("平台命令丢失当前登记会话或审计主体")
			}
			if !publicPhase && (ctx != mutation || ctx.Value(contentRequestContextKey{}) != actor.RequestID) {
				t.Error("平台命令未借用已持有的请求上下文")
			}
			if publicPhase {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > 10*time.Second || time.Until(deadline) <= 0 {
					t.Error("旧公开入口未使用有期限的直接命令上下文")
				}
			}
			prepared = append(prepared, input)
			return &content.CommandPreparation{Command: input, WorkUpdatedAt: &at}, nil
		},
		apply: func(ctx context.Context, current identity.Actor, input content.Command, runtime content.CommandRuntime) (*content.CommandResult, error) {
			if current != actor || !publicPhase && ctx != mutation || runtime.WorkUpdatedAt == nil || !runtime.WorkUpdatedAt.Equal(at) {
				t.Error("平台执行丢失当前请求或真实来源版本")
			}
			applied = append(applied, input.Operation)
			return &content.CommandResult{Operation: input.Operation, RequestKey: input.RequestKey, WorkID: input.WorkID, SeriesID: input.SeriesID, Work: &content.Work{ID: input.WorkID, OwnerID: "author", UpdatedAt: at}, Series: &content.Series{ID: input.SeriesID, OwnerID: "author", UpdatedAt: at}, Purged: input.Operation == "purge_work"}, nil
		},
		load: func(context.Context, identity.Actor, string) (*content.CommandResult, error) { return nil, nil },
	}
	beforeWorks, beforeSeries := copyValue(service.works), copyValue(service.series)
	if _, err := service.AdminPatchWorkContext(mutation, actor, "work", workInput, "curation-context-work"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdminPatchSeriesContext(mutation, actor, "series", seriesInput, "curation-context-series"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdminRestoreDeletedWorkContext(mutation, actor, "work", "curation-context-restore", &at); err != nil {
		t.Fatal(err)
	}
	if err := service.AdminPurgeWorkContext(mutation, actor, "work", "curation-context-purge", &at); err != nil {
		t.Fatal(err)
	}
	for index, key := range []string{"curation-context-work", "curation-context-series", "curation-context-restore", "curation-context-purge"} {
		if prepared[index].RequestKey != key || prepared[index].ExpectedUpdatedAt == nil || !prepared[index].ExpectedUpdatedAt.Equal(at) {
			t.Fatal("平台写入未传递原标识或纳秒条件版本")
		}
	}
	if !reflect.DeepEqual(*prepared[0].CurationPatch, workInput) || !reflect.DeepEqual(*prepared[1].SeriesCurationPatch, seriesInput) {
		t.Fatal("平台整理输入被替换为作者编辑参数")
	}
	for _, invalid := range []identity.Actor{{UserID: "author"}, {AdminID: actor.AdminID, UserID: "author"}, {AdminID: actor.AdminID, OrganizationID: "school"}} {
		_, err := service.AdminPatchWorkContext(mutation, invalid, "work", workInput, "invalid-curation-actor")
		var problem *apperr.Error
		if !errors.As(err, &problem) || problem.Status != 403 || len(prepared) != 4 {
			t.Fatal("非平台或混合身份进入了平台内容仓储")
		}
	}
	if err := service.PersistStateMutation(mutation); err != nil || snapshot.saves != 0 {
		t.Fatal("平台直接命令又保存了全站快照", err)
	}
	release()
	release = nil
	publicPhase = true
	if _, err := service.AdminPatchWork(actor, "work", workInput); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdminPatchSeries(actor, "series", seriesInput); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdminRestoreDeletedWork(actor, "work"); err != nil {
		t.Fatal(err)
	}
	if err := service.AdminPurgeWork(actor, "work"); err != nil {
		t.Fatal(err)
	}
	want := []string{"curate_work", "curate_series", "restore_work", "purge_work", "curate_work", "curate_series", "restore_work", "purge_work"}
	if !reflect.DeepEqual(applied, want) || !reflect.DeepEqual(beforeWorks, service.works) || !reflect.DeepEqual(beforeSeries, service.series) || snapshot.saves != 0 {
		t.Fatal("旧公开入口回退缓存写入、递归执行或保存了整站候选")
	}
}

func TestAdminContentCommandMemoryPreservesAuthorAndRestoresOnlyDraft(t *testing.T) {
	service := contentCommandMemoryService(t)
	author := contentCommandMemoryAuthor(t, service, "6")
	admin := creativeMemoryAdmin(t, service)
	ctx := context.Background()
	created, err := service.CreateWorkContext(ctx, author, content.CreateWorkInput{Type: content.WorkTypeBook, Title: "作者原作品", Ratio: "4:3"}, "memory-curation-created")
	if err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	service.documents[created.Work.ID].Pages[0].Objects = append(service.documents[created.Work.ID].Pages[0].Objects, editor.CanvasObject{ID: "curation-author-font", Type: "text", Visible: true, Props: map[string]any{"text": "作者保留的字体", "fontFamily": "KaiTi"}})
	document, book := copyValue(service.documents[created.Work.ID]), copyValue(service.books[created.Work.ID])
	service.mu.Unlock()
	style := "新分类"
	input := AdminWorkPatch{Style: &style, ExpectedUpdatedAt: &created.Work.UpdatedAt}
	first, err := service.AdminPatchWorkContext(ctx, admin, created.Work.ID, input, "memory-curation-original")
	if err != nil || first.Title != created.Work.Title || first.OwnerID != author.UserID || !reflect.DeepEqual(document, service.documents[created.Work.ID]) || !reflect.DeepEqual(book, service.books[created.Work.ID]) {
		t.Fatal("平台整理修改了作者标题、文档或绘本", err)
	}
	nextStyle := "当前新分类"
	current, err := service.AdminPatchWorkContext(ctx, admin, created.Work.ID, AdminWorkPatch{Style: &nextStyle, ExpectedUpdatedAt: &first.UpdatedAt}, "memory-curation-next")
	if err != nil || current.Style != nextStyle {
		t.Fatal(err)
	}
	original, err := service.AdminPatchWorkContext(ctx, admin, created.Work.ID, input, "memory-curation-original")
	if err != nil || !reflect.DeepEqual(first, original) || service.works[created.Work.ID].Style != nextStyle {
		t.Fatal("原整理回执重复写入或返回了当前分类", err)
	}
	if err := service.DeleteWorkContext(ctx, author, created.Work.ID, "memory-curation-trash"); err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	at := time.Now().UTC()
	service.works[created.Work.ID].Status, service.works[created.Work.ID].PublishedAt = content.StatusPublished, &at
	service.publications["memory-curation-old-publication"] = &editor.Publication{ID: "memory-curation-old-publication", WorkID: created.Work.ID, AuthorID: author.UserID, Status: "published", PublishedAt: &at, CreatedAt: at}
	trashTime := service.works[created.Work.ID].UpdatedAt
	service.mu.Unlock()
	restored, err := service.AdminRestoreDeletedWorkContext(ctx, admin, created.Work.ID, "memory-curation-restored", &trashTime)
	if err != nil || restored.Status != content.StatusDraft || restored.PublishedAt != nil || restored.DeletedAt != nil || service.publications["memory-curation-old-publication"].Status != "archived" {
		t.Fatal("平台恢复重新公开了旧快照或没有恢复为草稿", err)
	}
	if err := service.DeleteWorkContext(ctx, author, created.Work.ID, "memory-curation-trash-again"); err != nil {
		t.Fatal(err)
	}
	trashTime = service.works[created.Work.ID].UpdatedAt
	if err := service.AdminPurgeWorkContext(ctx, admin, created.Work.ID, "memory-curation-purged", &trashTime); err != nil {
		t.Fatal(err)
	}
	if service.works[created.Work.ID] != nil || service.documents[created.Work.ID] != nil || service.books[created.Work.ID] != nil {
		t.Fatal("平台彻底删除保留了作品或作者草稿")
	}
	if err := service.AdminPurgeWorkContext(ctx, admin, created.Work.ID, "memory-curation-purged", &trashTime); err != nil {
		t.Fatal("平台彻底删除原请求不能核对", err)
	}
	service.RevokeUser(admin.TokenID)
	_, err = service.ContentCommandContext(ctx, admin, "memory-curation-purged")
	var problem *apperr.Error
	if !errors.As(err, &problem) || problem.Status != 401 {
		t.Fatal("已撤销管理员会话仍能读取原删除回执")
	}
}
