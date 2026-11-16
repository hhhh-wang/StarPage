package content

import (
	"reflect"
	"testing"
	"time"
)

func TestLibraryCommandInputKeepsEditableContractAndOwnsSelections(t *testing.T) {
	input := LibraryCharacterInput{Name: " 作者角色 ", Actions: []string{" 站立 ", "奔跑", "站立", "未支持动作", "伸手", "拥抱", "阅读"}, Expressions: []string{" 微笑 ", "未知表情"}}
	command, err := NormalizeCommand(Command{Operation: "create_library_character", RequestKey: "library-input", LibraryInput: &input})
	if err != nil {
		t.Fatal(err)
	}
	if command.LibraryInput.Name != "作者角色" || !reflect.DeepEqual(command.LibraryInput.Actions, []string{"站立", "奔跑", "伸手", "拥抱"}) || !reflect.DeepEqual(command.LibraryInput.Expressions, []string{"微笑"}) {
		t.Fatal("角色输入没有遵守已有动作和表情规则")
	}
	command.LibraryInput.Actions[0] = "阅读"
	if input.Actions[0] != " 站立 " {
		t.Fatal("规范化改变了调用方的原输入")
	}
	for _, invalid := range []Command{{Operation: "patch_library_character", LibraryInput: &input}, {Operation: "restore_library_character", CharacterID: "character"}, {Operation: "create_library_character"}, {Operation: "create_library_character", WorkID: "unrelated-work", LibraryInput: &input}} {
		if _, err := NormalizeCommand(invalid); err == nil {
			t.Fatal("缺失角色操作参数没有被拒绝")
		}
	}
}

func TestLibraryRestoreAndDuplicatePreserveAuthorContentWithoutAliasing(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond).Add(123 * time.Nanosecond)
	current := LibraryCharacter{ID: "character", OwnerID: "author", Name: "当前角色", Version: 8, UseCount: 3, CreatedAt: now.Add(-time.Hour), UpdatedAt: now, ImageURL: "current-image", Actions: []string{"站立"}}
	snapshot := current
	snapshot.Name, snapshot.ImageURL, snapshot.RefImageURL, snapshot.Style = "作者旧名称", "original-image", "reference-image", "作者自定义画风"
	snapshot.Appearance, snapshot.Prompt, snapshot.Actions, snapshot.Expressions = "旧外形", "旧提示词", []string{"保留历史自定义动作"}, []string{"保留历史自定义表情"}
	snapshot.Version, snapshot.UseCount, snapshot.CreatedAt = 2, 99, now.Add(-2*time.Hour)
	restored, err := RestoreLibraryCharacterVersion(current, CharacterVersion{ID: "version", CharacterID: current.ID, Version: 2, Snapshot: snapshot}, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != current.ID || restored.OwnerID != current.OwnerID || restored.Version != 9 || restored.UseCount != 3 || !restored.CreatedAt.Equal(current.CreatedAt) || !restored.UpdatedAt.After(current.UpdatedAt) {
		t.Fatal("恢复覆盖了当前身份、引用或版本证据")
	}
	if restored.Name != snapshot.Name || restored.ImageURL != snapshot.ImageURL || restored.RefImageURL != snapshot.RefImageURL || restored.Style != snapshot.Style || restored.Prompt != snapshot.Prompt {
		t.Fatal("恢复没有保留作者历史内容")
	}
	restored.Actions[0] = "changed"
	if snapshot.Actions[0] != "保留历史自定义动作" {
		t.Fatal("恢复结果与历史共用了动作切片")
	}
	duplicate := DuplicateLibraryCharacter(snapshot, "copy", now)
	if duplicate.ID == snapshot.ID || duplicate.OwnerID != snapshot.OwnerID || duplicate.UseCount != 0 || duplicate.Version != 1 || duplicate.ImageURL != snapshot.ImageURL || duplicate.Prompt != snapshot.Prompt || duplicate.RefImageURL != snapshot.RefImageURL {
		t.Fatal("副本没有保留作者内容或重置独立资源身份")
	}
	duplicate.Expressions[0] = "changed"
	if snapshot.Expressions[0] != "保留历史自定义表情" {
		t.Fatal("副本与历史共用了表情切片")
	}
	for _, invalid := range []CharacterVersion{{CharacterID: "other", Version: 2, Snapshot: snapshot}, {CharacterID: current.ID, Version: 3, Snapshot: snapshot}} {
		if _, err := RestoreLibraryCharacterVersion(current, invalid, now); err == nil {
			t.Fatal("不属于当前角色的历史被恢复")
		}
	}
}
