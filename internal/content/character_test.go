package content

import (
	"testing"
	"time"
)

func TestApplyCharacterInputPreservesIdentityAndImage(t *testing.T) {
	now := time.Now().UTC()
	current := LibraryCharacter{ID: "character-test", OwnerID: "owner-test", Name: "旧名", ImageURL: "image-current", UseCount: 2, Version: 3, CreatedAt: now.Add(-time.Hour), Actions: []string{"站立"}}
	input := LibraryCharacterInput{Name: " 新名 ", Actions: []string{"奔跑"}, RefImageURL: " reference-test "}
	next, err := ApplyCharacterInput(current, input, now)
	if err != nil {
		t.Fatal(err)
	}
	if next.ID != current.ID || next.OwnerID != current.OwnerID || next.ImageURL != current.ImageURL || next.UseCount != 2 || next.Version != 4 || !next.CreatedAt.Equal(current.CreatedAt) {
		t.Fatal("可编辑字段更新覆盖了身份/形象或版本")
	}
	if next.Name != "新名" || next.RefImageURL != "reference-test" {
		t.Fatal("没有规范化输入")
	}
	next.Actions[0] = "挥手"
	if input.Actions[0] != "奔跑" || current.Actions[0] != "站立" {
		t.Fatal("共享可变动作数组")
	}
	if _, err := ApplyCharacterInput(current, LibraryCharacterInput{Name: "  "}, now); err == nil {
		t.Fatal("空名称未拒绝")
	}
}

func TestReuseCharacterCopiesImageAndIndependentSelections(t *testing.T) {
	input := LibraryCharacter{ID: "source", Name: "角色", ImageURL: "portrait", RefImageURL: "reference", Actions: []string{"阅读"}, Expressions: []string{"开心"}}
	got := ReuseLibraryCharacter(input, "book-character", time.Now())
	if got.ID != "book-character" || got.SourceLibraryID != "source" || got.ImageURL != "portrait" || got.RefImageURL != "reference" {
		t.Fatal("复用丢失原图或来源")
	}
	got.Actions[0] = "站立"
	got.Expressions[0] = "沉思"
	if input.Actions[0] != "阅读" || input.Expressions[0] != "开心" {
		t.Fatal("复用共享源角色切片")
	}
}
