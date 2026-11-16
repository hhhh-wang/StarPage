package content

import (
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func IsLibraryCommand(operation string) bool {
	switch operation {
	case "create_library_character", "patch_library_character", "delete_library_character", "restore_library_character", "duplicate_library_character":
		return true
	}
	return false
}

func NormalizeLibraryCommand(input Command) (Command, error) {
	if !IsLibraryCommand(input.Operation) {
		return input, apperr.BadRequest("不支持的角色库操作")
	}
	if input.WorkID != "" || input.SeriesID != "" {
		return input, apperr.BadRequest("角色库操作不能携带其他作品或系列目标")
	}
	if input.Operation != "create_library_character" && input.CharacterID == "" {
		return input, apperr.BadRequest("请提供角色标识")
	}
	if input.Operation == "restore_library_character" && input.VersionID == "" {
		return input, apperr.BadRequest("请提供角色版本标识")
	}
	if input.Operation == "create_library_character" || input.Operation == "patch_library_character" {
		if input.LibraryInput == nil {
			return input, apperr.BadRequest("请提供角色设定")
		}
		prepared, err := PrepareLibraryCharacterInput(*input.LibraryInput)
		if err != nil {
			return input, err
		}
		input.LibraryInput = &prepared
	}
	return input, nil
}

func PrepareLibraryCharacterInput(input LibraryCharacterInput) (LibraryCharacterInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return input, apperr.BadRequest(ErrCharacterNameRequired.Error())
	}
	input.Category, input.Role = strings.TrimSpace(input.Category), strings.TrimSpace(input.Role)
	input.Age, input.Gender = strings.TrimSpace(input.Age), strings.TrimSpace(input.Gender)
	input.Appearance, input.Style = strings.TrimSpace(input.Appearance), strings.TrimSpace(input.Style)
	input.Prompt, input.RefImageURL = strings.TrimSpace(input.Prompt), strings.TrimSpace(input.RefImageURL)
	input.Actions = libraryMotionSelections(input.Actions, []string{"站立", "奔跑", "伸手", "拥抱", "回头", "坐下", "跳跃", "挥手", "阅读", "沉思"})
	input.Expressions = libraryMotionSelections(input.Expressions, []string{"微笑", "惊喜", "难过", "生气", "好奇", "害羞", "坚定", "困倦", "大笑", "担忧"})
	return input, nil
}

func libraryMotionSelections(values, options []string) []string {
	allowed, seen := map[string]bool{}, map[string]bool{}
	for _, value := range options {
		allowed[value] = true
	}
	result := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if allowed[value] && !seen[value] {
			seen[value] = true
			result = append(result, value)
			if len(result) == 4 {
				break
			}
		}
	}
	return result
}

func PrepareLibraryCharacter(input LibraryCharacterInput, id, ownerID, imageURL string, now time.Time) (LibraryCharacter, error) {
	prepared, err := PrepareLibraryCharacterInput(input)
	if err != nil {
		return LibraryCharacter{}, err
	}
	category, style := prepared.Category, prepared.Style
	if category == "" {
		category = "原创角色"
	}
	if style == "" {
		style = "柔光水彩"
	}
	now = now.UTC()
	return LibraryCharacter{
		ID: id, OwnerID: ownerID, Name: prepared.Name, Category: category, Role: prepared.Role,
		Age: prepared.Age, Gender: prepared.Gender, Appearance: prepared.Appearance, Style: style,
		Prompt: prepared.Prompt, ImageURL: imageURL, RefImageURL: prepared.RefImageURL,
		Actions: prepared.Actions, Expressions: prepared.Expressions, Version: 1, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// 历史恢复只替换作者设定；当前身份、引用数量及创建时间继续来自当前记录。
func RestoreLibraryCharacterVersion(current LibraryCharacter, target CharacterVersion, now time.Time) (LibraryCharacter, error) {
	if current.ID == "" || current.OwnerID == "" || target.CharacterID != current.ID || target.Snapshot.ID != current.ID || target.Snapshot.OwnerID != current.OwnerID || target.Version < 1 || target.Snapshot.Version != target.Version {
		return LibraryCharacter{}, apperr.Conflict("角色历史与当前归属或版本不一致，不能恢复")
	}
	result := target.Snapshot
	result.ID, result.OwnerID = current.ID, current.OwnerID
	result.UseCount, result.CreatedAt = current.UseCount, current.CreatedAt
	result.Version = max(1, current.Version, target.Version) + 1
	result.UpdatedAt = NextContentTime(current.UpdatedAt, now)
	result.Actions, result.Expressions = append([]string{}, result.Actions...), append([]string{}, result.Expressions...)
	return result, nil
}

func DuplicateLibraryCharacter(current LibraryCharacter, id string, now time.Time) LibraryCharacter {
	result := current
	result.ID = id
	name := []rune(current.Name + " 副本")
	if len(name) > 30 {
		name = name[:30]
	}
	result.Name = string(name)
	result.UseCount, result.Version = 0, 1
	result.CreatedAt, result.UpdatedAt = now.UTC(), now.UTC()
	result.Actions, result.Expressions = append([]string{}, current.Actions...), append([]string{}, current.Expressions...)
	return result
}
