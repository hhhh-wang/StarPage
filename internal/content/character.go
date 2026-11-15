package content

import (
	"errors"
	"strings"
	"time"
)

var ErrCharacterNameRequired = errors.New("角色名称不能为空")

// ApplyCharacterInput 只更新可编辑字段，保留身份、形象、使用记录和创建时间。
func ApplyCharacterInput(current LibraryCharacter, input LibraryCharacterInput, now time.Time) (LibraryCharacter, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return LibraryCharacter{}, ErrCharacterNameRequired
	}
	result := current
	result.Name = name
	if category := strings.TrimSpace(input.Category); category != "" {
		result.Category = category
	}
	if result.Category == "" {
		result.Category = "原创角色"
	}
	result.Role = strings.TrimSpace(input.Role)
	result.Age = strings.TrimSpace(input.Age)
	result.Gender = strings.TrimSpace(input.Gender)
	result.Appearance = strings.TrimSpace(input.Appearance)
	if style := strings.TrimSpace(input.Style); style != "" {
		result.Style = style
	}
	if result.Style == "" {
		result.Style = "柔光水彩"
	}
	result.Prompt = strings.TrimSpace(input.Prompt)
	result.RefImageURL = strings.TrimSpace(input.RefImageURL)
	result.Actions = append([]string{}, input.Actions...)
	result.Expressions = append([]string{}, input.Expressions...)
	result.Version = max(1, current.Version) + 1
	result.UpdatedAt = now.UTC()
	return result, nil
}

func ReuseLibraryCharacter(source LibraryCharacter, id string, now time.Time) Character {
	return Character{
		ID: id, SourceLibraryID: source.ID, Name: source.Name, Category: source.Category,
		Role: source.Role, Age: source.Age, Gender: source.Gender, Appearance: source.Appearance,
		Style: source.Style, Prompt: source.Prompt, ImageURL: source.ImageURL, RefImageURL: source.RefImageURL,
		Actions: append([]string{}, source.Actions...), Expressions: append([]string{}, source.Expressions...),
		Status: "ready", CreatedAt: now.UTC(),
	}
}
