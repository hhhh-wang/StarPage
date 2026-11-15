package content

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

func PrepareBookPatch(book Book, patch BookPatch, now time.Time, newID func(string) string) (Book, error) {
	body, err := json.Marshal(book)
	if err != nil {
		return book, errors.New("星页设定包含不可保存的数据")
	}
	var next Book
	if err := json.Unmarshal(body, &next); err != nil {
		return book, err
	}
	if patch.Step != nil {
		if *patch.Step < 1 || *patch.Step > 4 {
			return book, errors.New("创作步骤必须在 1–4 之间")
		}
		next.Step = *patch.Step
	}
	if patch.WordTarget != nil {
		if *patch.WordTarget < 100 || *patch.WordTarget > 10000 {
			return book, errors.New("目标字数需在 100–10000 之间")
		}
		next.WordTarget = *patch.WordTarget
	}
	for _, field := range []struct {
		input *string
		value *string
		name  string
		limit int
	}{
		{patch.Theme, &next.Theme, "创作主题", 2000}, {patch.Genre, &next.Genre, "故事类型", 40},
		{patch.AgeRange, &next.AgeRange, "适龄说明", 20}, {patch.Language, &next.Language, "内容语言", 20},
		{patch.Perspective, &next.Perspective, "叙事视角", 40}, {patch.Story, &next.Story, "故事正文", 100000},
		{patch.Synopsis, &next.Synopsis, "故事摘要", 3000}, {patch.Moral, &next.Moral, "故事寓意", 1000},
	} {
		if field.input == nil {
			continue
		}
		*field.value = strings.TrimSpace(*field.input)
		if utf8.RuneCountInString(*field.value) > field.limit {
			return book, errors.New(field.name + "超出允许长度")
		}
	}
	if patch.DeepThink != nil {
		next.DeepThink = *patch.DeepThink
	}
	if patch.WebSearch != nil {
		next.WebSearch = *patch.WebSearch
	}
	if patch.Personification != nil {
		next.Personification = *patch.Personification
	}
	if patch.Characters != nil {
		if len(*patch.Characters) > 100 {
			return book, errors.New("星页角色超出允许数量")
		}
		body, err := json.Marshal(*patch.Characters)
		var characters []Character
		if err != nil || json.Unmarshal(body, &characters) != nil {
			return book, errors.New("角色包含不可保存的数据")
		}
		next.Characters = characters
		seen := map[string]bool{}
		existing := map[string]Character{}
		for _, character := range book.Characters {
			existing[character.ID] = character
		}
		for index := range next.Characters {
			character := &next.Characters[index]
			if character.ID == "" {
				if newID == nil {
					return book, errors.New("无法分配新的角色标识")
				}
				character.ID = newID("chr")
			}
			if seen[character.ID] {
				return book, errors.New("角色标识不能重复")
			}
			seen[character.ID] = true
			if original, exists := existing[character.ID]; exists {
				if character.SourceLibraryID != original.SourceLibraryID {
					return book, errors.New("已有角色的来源不能通过编辑更换")
				}
				character.CreatedAt = original.CreatedAt
			} else {
				character.CreatedAt = now
			}
			if strings.TrimSpace(character.Name) == "" || utf8.RuneCountInString(character.Name) > 80 {
				return book, errors.New("角色名称需为 1–80 个字符")
			}
			character.Name = strings.TrimSpace(character.Name)
			if len(character.Actions) > 4 || len(character.Expressions) > 4 {
				return book, errors.New("每个角色最多选择四个动作和表情")
			}
		}
	}
	if patch.Shots != nil {
		if len(*patch.Shots) > 200 {
			return book, errors.New("分镜超出允许数量")
		}
		next.Shots = append([]Shot(nil), (*patch.Shots)...)
		seen := map[string]bool{}
		for index := range next.Shots {
			shot := &next.Shots[index]
			if shot.ID == "" {
				if newID == nil {
					return book, errors.New("无法分配新的分镜标识")
				}
				shot.ID = newID("sht")
			}
			if seen[shot.ID] {
				return book, errors.New("分镜标识不能重复")
			}
			seen[shot.ID] = true
			shot.Index = index + 1
		}
	}
	if next.Story != book.Story {
		next.StoryVersion++
	}
	next.UpdatedAt = NextContentTime(book.UpdatedAt, now)
	return next, nil
}
