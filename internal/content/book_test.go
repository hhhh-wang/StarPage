package content

import (
	"reflect"
	"testing"
	"time"
)

func TestBookPatchValidationDoesNotPartiallyWriteThemeOrStory(t *testing.T) {
	before := Book{WorkID: "work-test", Step: 1, Theme: "原主题", WordTarget: 600, Story: "原故事", StoryVersion: 1, Characters: []Character{{ID: "character-test", Name: "原角色", CreatedAt: time.Now().UTC()}}}
	theme, target := "不能部分保存的新主题", 1
	if _, err := PrepareBookPatch(before, BookPatch{Theme: &theme, WordTarget: &target}, time.Now().UTC(), nil); err == nil || before.Theme != "原主题" {
		t.Fatal("目标字数后续失败已改变前置主题")
	}
	duplicate := []Character{before.Characters[0], before.Characters[0]}
	if _, err := PrepareBookPatch(before, BookPatch{Theme: &theme, Characters: &duplicate}, time.Now().UTC(), nil); err == nil || before.Theme != "原主题" {
		t.Fatal("重复角色未拒绝或留下部分更新")
	}
}

func TestBookPatchPreservesSourceTimeAndUnchangedStoryVersion(t *testing.T) {
	now := time.Now().UTC()
	before := Book{WorkID: "work-test", Story: "原故事", StoryVersion: 7, UpdatedAt: now, Characters: []Character{{ID: "character-test", SourceLibraryID: "source-test", Name: "原角色", CreatedAt: now, Actions: []string{"挥手"}}}}
	characters := []Character{{ID: "character-test", SourceLibraryID: "source-test", Name: "新名称", CreatedAt: now.Add(time.Hour), Actions: []string{"挥手"}}}
	story := before.Story
	next, err := PrepareBookPatch(before, BookPatch{Characters: &characters, Story: &story}, now.Add(-time.Second), nil)
	if err != nil || !next.Characters[0].CreatedAt.Equal(now) || next.StoryVersion != 7 || !next.UpdatedAt.After(now) {
		t.Fatal("改角色改变创建时间、故事版本或条件时间", err)
	}
	characters[0].Actions[0] = "改变请求"
	if !reflect.DeepEqual(next.Characters[0].Actions, []string{"挥手"}) {
		t.Fatal("角色请求与结果共享切片")
	}
	characters[0].SourceLibraryID = "different-source"
	if _, err := PrepareBookPatch(before, BookPatch{Characters: &characters}, now, nil); err == nil {
		t.Fatal("编辑角色绕过来源引用保护")
	}
}
