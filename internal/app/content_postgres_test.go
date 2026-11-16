package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"testing"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresContentServiceReadsCommittedStorySeriesAndCharacters(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	var owner, workID string
	for id, book := range service.books {
		if service.works[id].DeletedAt == nil && len(book.Characters) > 0 && len(book.Shots) > 0 {
			owner, workID = service.works[id].OwnerID, id
			break
		}
	}
	if workID == "" {
		t.Fatal("content service fixture missing")
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	before, err := service.GetBook(owner, workID)
	if err != nil {
		t.Fatal(err)
	}
	story := "真实 SQL 的创作故事"
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		_, err := service.PatchBookContext(mutation, identity.Actor{UserID: owner}, workID, content.BookPatch{Story: &story, ExpectedUpdatedAt: &before.UpdatedAt}, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	actual, err := replica.GetBook(owner, workID)
	if err != nil || actual.Story != story || replica.books[workID].Story == story {
		t.Fatal("创作读取仍依赖旧实例缓存", err)
	}
	detail, err := replica.GetWork(owner, workID)
	if err != nil || detail.Book.Story != story || detail.Document.WorkID != workID {
		t.Fatal("作品详情没有读取同事务关系模型", err)
	}
	list, err := replica.ListWorks(owner, WorkFilter{Page: int(^uint(0) >> 1), PageSize: 100})
	if err != nil || list.Page < 1 || len(list.Items) == 0 {
		t.Fatal("真实仓储的极大页码导致空列表或溢出", err)
	}
	if err := replica.RefreshCommittedState(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := replica.PatchBook(owner, workID, content.BookPatch{Story: &story, ExpectedUpdatedAt: &before.UpdatedAt}); err == nil {
		t.Fatal("过期创作时间版本没有拒绝")
	}
	seriesID := service.works[workID].SeriesID
	if seriesID != "" {
		currentSeries, err := service.GetSeries(owner, seriesID)
		if err != nil {
			t.Fatal(err)
		}
		name := "真实仓储中的系列名称"
		order := []string{workID}
		if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
			_, err := service.PatchSeriesContext(mutation, identity.Actor{UserID: owner}, seriesID, SeriesPatch{Title: &name, WorkOrder: &order, ExpectedUpdatedAt: &currentSeries.Series.UpdatedAt}, "")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		view, err := replica.GetSeries(owner, seriesID)
		if err != nil || view.Series.Title != name || view.Works[0].ID != workID {
			t.Fatal("系列列表没有读取完整 SQL 编排", err)
		}
	}
	library, err := replica.CharacterLibrary(owner)
	if err != nil || len(library) == 0 {
		t.Fatal("角色仓储未返回原角色", err)
	}
	if _, err := connection.Exec(ctx, "UPDATE library_characters SET appearance='已保存关系表形象' WHERE id=$1", library[0].ID); err != nil {
		t.Fatal(err)
	}
	library, err = replica.CharacterLibrary(owner)
	if err != nil || library[0].Appearance != "已保存关系表形象" {
		t.Fatal("角色列表继续读取内存", err)
	}
}

func TestPostgresContentCopyPreservesPageLinksAndLibrarySource(t *testing.T) {
	service, _, _ := postgresServiceFixture(t)
	ctx := context.Background()
	var owner, workID string
	for id, book := range service.books {
		if service.documents[id] != nil && len(book.Characters) > 0 && len(book.Shots) > 0 && len(service.documents[id].Pages) > 0 {
			owner, workID = service.works[id].OwnerID, id
			break
		}
	}
	if workID == "" {
		t.Fatal("copy content fixture missing")
	}
	service.books[workID].Shots[0].PageID = service.documents[workID].Pages[0].ID
	service.MarkDirty()
	if err := service.Persist(ctx); err != nil {
		t.Fatal(err)
	}
	var copied *WorkDetail
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		copied, err = service.DuplicateWorkContext(mutation, identity.Actor{UserID: owner}, workID, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if copied.Work.ID == workID || copied.Book.Characters[0].ID == service.books[workID].Characters[0].ID || copied.Book.Characters[0].SourceLibraryID == "" {
		t.Fatal("复制没有保留角色来源并分配独立标识")
	}
	if copied.Book.Shots[0].PageID != copied.Document.Pages[0].ID || copied.Book.Shots[0].PageID == service.documents[workID].Pages[0].ID {
		t.Fatal("复制分镜仍关联源星页页面")
	}
	if !reflect.DeepEqual(copied.Document.Pages[0].Objects[0].Props, copyValue(*service.documents[workID]).Pages[0].Objects[0].Props) {
		t.Fatal("复制改写了作者原字体或画布属性")
	}
	read, err := service.GetWork(owner, copied.Work.ID)
	if err != nil || read.Book.Shots[0].PageID != read.Document.Pages[0].ID {
		t.Fatal("数据库副本未保留页面引用", err)
	}
}

func TestPostgresCharacterRestoreUsesRetainedSQLHistory(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	var owner, characterID string
	for id, character := range service.characters {
		owner, characterID = character.OwnerID, id
		break
	}
	if characterID == "" {
		t.Fatal("character fixture missing")
	}
	snapshot := copyValue(*service.characters[characterID])
	snapshot.Name, snapshot.Appearance, snapshot.Version = "从旧 SQL 历史恢复", "较早版本的形象", 1
	body, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, "INSERT INTO library_character_versions(id,character_id,version,label,snapshot) VALUES('retained-only-in-sql',$1,1,'旧SQL版本',$2::jsonb)", characterID, string(body)); err != nil {
		t.Fatal(err)
	}
	var restored *content.LibraryCharacter
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		restored, err = service.RestoreCharacterVersionContext(mutation, identity.Actor{UserID: owner}, characterID, "retained-only-in-sql", "restore-retained-sql-history")
		return err
	}); err != nil {
		t.Fatal("已显示的 SQL 历史无法恢复", err)
	}
	if restored.Appearance != snapshot.Appearance || restored.OwnerID != owner || restored.Version <= snapshot.Version {
		t.Fatal("恢复没有保留历史形象或当前归属")
	}
	versions, err := service.CharacterVersions(owner, characterID)
	if err != nil || len(versions) < 2 {
		t.Fatal("恢复后旧 SQL 版本没有继续保留", err)
	}
}
