package app

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func characterServiceFixture() *Service {
	return &Service{
		users:      map[string]*identity.User{"owner-test": {ID: "owner-test", Status: identity.StatusActive}},
		characters: map[string]*content.LibraryCharacter{"source-test": {ID: "source-test", OwnerID: "owner-test", Name: "小星", ImageURL: "portrait-test", RefImageURL: "reference-test", Version: 3, Actions: []string{"挥手"}, CreatedAt: time.Now()}},
		books:      map[string]*content.Book{"book-test": {WorkID: "book-test", Characters: []content.Character{}}},
		works:      map[string]*content.Work{"book-test": {ID: "book-test", OwnerID: "owner-test", Type: content.WorkTypeBook}},
	}
}

func TestUseLibraryCharacterIdempotentAndPreservesImage(t *testing.T) {
	s := characterServiceFixture()
	var wg sync.WaitGroup
	results := make(chan string, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			character, err := s.UseLibraryCharacter("owner-test", "source-test", "book-test")
			if err != nil {
				t.Error(err)
				return
			}
			results <- character.ID
		}()
	}
	wg.Wait()
	close(results)
	ids := []string{}
	for id := range results {
		ids = append(ids, id)
	}
	if len(ids) != 2 || ids[0] != ids[1] || len(s.books["book-test"].Characters) != 1 || len(s.characters) != 1 {
		t.Fatal("重试或并发复用产生了副本")
	}
	character := s.books["book-test"].Characters[0]
	if character.ImageURL != "portrait-test" || character.RefImageURL != "reference-test" || character.SourceLibraryID != "source-test" {
		t.Fatal("复用丢失图像或来源")
	}
	s.characters["source-test"].Actions[0] = "奔跑"
	if character.Actions[0] != "挥手" {
		t.Fatal("作品内角色不是独立快照")
	}
	library, err := s.CharacterLibrary("owner-test")
	if err != nil || library[0].UseCount != 1 {
		t.Fatal("使用计数错误")
	}
}

func TestUseLibraryCharacterRejectsWrongOwnerAndType(t *testing.T) {
	for _, variant := range []string{"source-owner", "work-owner", "video", "missing"} {
		t.Run(variant, func(t *testing.T) {
			s := characterServiceFixture()
			switch variant {
			case "source-owner":
				s.characters["source-test"].OwnerID = "other"
			case "work-owner":
				s.works["book-test"].OwnerID = "other"
			case "video":
				s.works["book-test"].Type = content.WorkTypeVideo
			case "missing":
				delete(s.books, "book-test")
			}
			if _, err := s.UseLibraryCharacter("owner-test", "source-test", "book-test"); err == nil {
				t.Fatal("非法复用未拒绝")
			}
			if len(s.characters) != 1 {
				t.Fatal("拒绝时修改角色库")
			}
			if book := s.books["book-test"]; book != nil && len(book.Characters) != 0 {
				t.Fatal("拒绝时插入作品角色")
			}
		})
	}
}

func TestCharacterGenerationValidatesOwnershipBeforeCharging(t *testing.T) {
	s := characterServiceFixture()
	for _, input := range []ai.CreateJobInput{
		{Capability: ai.CapCharacter, Prompt: "测试", Parameters: map[string]any{"characterId": "other-character"}},
		{Capability: ai.CapCharacter, WorkID: "book-test", Prompt: "测试", Parameters: map[string]any{"characterId": "source-test"}},
	} {
		if _, err := s.EstimateJob("owner-test", input); err == nil {
			t.Fatal("对不存在的目标提供了价格")
		}
		if _, err := s.CreateJob("owner-test", input); err == nil {
			t.Fatal("对不存在的目标扣费")
		}
	}
	if len(s.accounts) != 0 || len(s.jobsByID) != 0 {
		t.Fatal("拒绝目标后仍然扣费或创建任务")
	}
}

func TestGeneratedPortraitCreatesVersionAndDuplicatePreservesIt(t *testing.T) {
	s := characterServiceFixture()
	s.mu.Lock()
	err := s.applyLibraryPortraitLocked("owner-test", "source-test", "new-portrait")
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	versions, err := s.CharacterVersions("owner-test", "source-test")
	if err != nil || len(versions) != 2 || versions[0].Snapshot.ImageURL != "new-portrait" || versions[1].Snapshot.ImageURL != "portrait-test" {
		t.Fatal("没有保留生成前后形象", err)
	}
	copy, err := s.DuplicateLibraryCharacter("owner-test", "source-test")
	if err != nil || copy.ImageURL != "new-portrait" || copy.Version != 1 {
		t.Fatal("复制角色重绘了形象", err)
	}
	_, err = s.RestoreCharacterVersion("owner-test", "source-test", versions[1].ID)
	if err != nil || s.characters["source-test"].ImageURL != "portrait-test" || s.characters["source-test"].Version != 5 {
		t.Fatal("恢复未追加版本", err)
	}
}

func TestCharacterDeleteAndEditRespectActiveReferences(t *testing.T) {
	s := characterServiceFixture()
	_, _ = s.UseLibraryCharacter("owner-test", "source-test", "book-test")
	if err := s.DeleteLibraryCharacter("owner-test", "source-test"); err == nil {
		t.Fatal("引用中的角色可删除")
	}
	s.books["book-test"].Characters = nil
	s.jobsByID = map[string]*ai.Job{"job-test": {Capability: ai.CapCharacter, Status: ai.JobRunning, Input: map[string]any{"parameters": map[string]any{"characterId": "source-test"}}}}
	_, err := s.UpdateLibraryCharacter("owner-test", "source-test", content.LibraryCharacterInput{Name: "未提交修改"})
	var conflict *apperr.Error
	if !errors.As(err, &conflict) || conflict.Status != 409 || s.characters["source-test"].Name != "小星" {
		t.Fatal("生成中的角色被修改")
	}
	if err := s.DeleteLibraryCharacter("owner-test", "source-test"); err == nil {
		t.Fatal("生成中的角色被删除")
	}
	s.jobsByID = nil
	if err := s.DeleteLibraryCharacter("owner-test", "source-test"); err != nil {
		t.Fatal("移除实际引用后仍依赖旧计数阻止删除", err)
	}
}
