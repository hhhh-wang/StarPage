package cards

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func NormalizeCreateSetInput(input CreateSetInput) (CreateSetInput, error) {
	input.ThemeID, input.Name, input.Description = strings.TrimSpace(input.ThemeID), strings.TrimSpace(input.Name), strings.TrimSpace(input.Description)
	if input.ThemeID == "" {
		return input, fmt.Errorf("卡牌主题不存在")
	}
	if input.CardCount <= 0 {
		input.CardCount = 12
	}
	if input.CardCount < 6 || input.CardCount > 16 {
		return input, fmt.Errorf("卡组数量需在 6-16 张之间")
	}
	input.Mode = strings.ToLower(strings.TrimSpace(input.Mode))
	if input.Mode == "" {
		input.Mode = "preset"
	}
	if input.Mode != "preset" && input.Mode != "custom" {
		return input, fmt.Errorf("不支持的卡组模式")
	}
	return input, nil
}

func PrepareCreatedSet(input CreateSetInput, theme Theme, workID, ownerID string, now time.Time, newID func(string) string) (Project, error) {
	input, err := NormalizeCreateSetInput(input)
	if err != nil {
		return Project{}, err
	}
	if !theme.Enabled {
		return Project{}, fmt.Errorf("卡牌主题已停用")
	}
	if input.Name == "" {
		input.Name = fmt.Sprintf("%s · %d 张套组", theme.Name, input.CardCount)
	}
	if input.Description == "" {
		input.Description = theme.Description
	}
	now = now.UTC()
	result := Project{Set: Set{ID: workID, WorkID: workID, OwnerID: ownerID, ThemeID: theme.ID, Name: input.Name, Description: input.Description, Mode: input.Mode, CardCount: input.CardCount, Step: StepSet, CreatedAt: now, UpdatedAt: now}, Theme: theme, Cards: []Card{}}
	for index := 0; index < input.CardCount; index++ {
		result.Cards = append(result.Cards, PrepareCreatedCard(ownerID, workID, theme, index, now, newID))
	}
	return result, nil
}

func PrepareCreatedCard(ownerID, setID string, theme Theme, index int, now time.Time, newID func(string) string) Card {
	kind := []string{TypeRole, TypeItem, TypeScene}[index%3]
	names := map[string][]string{TypeRole: {"巡星者", "守灯人", "山岚使者", "拾光少年", "月影祭司", "风语旅人", "云海守卫", "古籍修补师"}, TypeItem: {"未寄出的星图", "照夜灯", "旧铜钥匙", "会呼吸的种子", "山海罗盘", "月光墨水", "风铃碎片", "时间信封"}, TypeScene: {"云上邮局", "星港渡口", "月光森林", "山海裂隙", "沉睡的图书馆", "风之回廊", "雾中灯塔", "屋顶花园"}}
	roles := []string{"输出", "防御", "辅助", "干扰"}
	rarity, stats := "R", [3]int{2, 1, 3}
	if index == 0 || index%7 == 0 {
		rarity, stats = "SSR", [3]int{4, 5, 8}
	} else if index%3 == 1 {
		rarity, stats = "SR", [3]int{3, 3, 6}
	}
	role := "探索"
	if kind == TypeRole {
		role = roles[index%len(roles)]
	} else if kind == TypeScene {
		role = "驻留"
	}
	name := names[kind][index%len(names[kind])]
	if index >= len(names[kind]) {
		name = fmt.Sprintf("%s·%d", name, index/len(names[kind])+1)
	}
	return Card{ID: newID("crd"), SetID: setID, OwnerID: ownerID, Index: index + 1, Type: kind, Name: name, Title: theme.Faction + " · " + map[string]string{TypeRole: "人物", TypeItem: "道具", TypeScene: "场景"}[kind], Rarity: rarity, Role: role, Cost: stats[0], Attack: stats[1], Health: stats[2], Element: theme.Faction, SkillName: "微光共鸣", SkillDescription: "在关键时刻与同阵营卡牌共鸣，改变一次故事走向。", Backstory: theme.Description, BackColor: theme.Color, BackText: theme.Name + " · 星页原创卡牌", Status: "draft", CreatedAt: now.UTC(), UpdatedAt: now.UTC()}
}

func PrepareSetPatch(current Set, input PatchSetInput, now time.Time) (Set, error) {
	if err := ValidateSetPatch(input); err != nil {
		return current, err
	}
	next := current
	if input.Name != nil {
		next.Name = strings.TrimSpace(*input.Name)
	}
	if input.Description != nil {
		next.Description = truncateCardText(strings.TrimSpace(*input.Description), 600)
	}
	if input.Step != nil {
		next.Step = *input.Step
	}
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	return next, nil
}

func PrepareCardPatch(current Card, input PatchCardInput, now time.Time) (Card, error) {
	if err := ValidateCardPatch(input); err != nil {
		return current, err
	}
	next := current
	if input.Type != nil {
		next.Type = TypeRole
		if value := strings.TrimSpace(*input.Type); value == TypeRole || value == TypeItem || value == TypeScene {
			next.Type = value
		}
	}
	if input.Name != nil {
		next.Name = strings.TrimSpace(*input.Name)
	}
	if input.Rarity != nil {
		next.Rarity = "R"
		if value := strings.ToUpper(strings.TrimSpace(*input.Rarity)); value == "SSR" || value == "SR" || value == "R" {
			next.Rarity = value
		}
	}
	for _, field := range []struct {
		input *string
		value *string
		limit int
	}{{input.Title, &next.Title, 40}, {input.Role, &next.Role, 20}, {input.Element, &next.Element, 12}, {input.SkillName, &next.SkillName, 30}, {input.SkillDescription, &next.SkillDescription, 300}, {input.Backstory, &next.Backstory, 1000}, {input.BackText, &next.BackText, 500}} {
		if field.input != nil {
			*field.value = truncateCardText(strings.TrimSpace(*field.input), field.limit)
		}
	}
	if input.Cost != nil {
		next.Cost = max(0, min(12, *input.Cost))
	}
	if input.Attack != nil {
		next.Attack = max(0, min(30, *input.Attack))
	}
	if input.Health != nil {
		next.Health = max(0, min(40, *input.Health))
	}
	if input.BackColor != nil {
		next.BackColor = NormalizeCardColor(*input.BackColor, current.BackColor)
	}
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	return next, nil
}

func PrepareAddedCard(current Project, now time.Time, newID func(string) string) (Project, Card, error) {
	if current.Set.CardCount != len(current.Cards) {
		return current, Card{}, fmt.Errorf("套组卡牌资料不完整，请重新读取核对")
	}
	if current.Set.CardCount >= 24 {
		return current, Card{}, fmt.Errorf("单个套组最多 24 张卡牌")
	}
	next := current
	next.Cards = append([]Card(nil), current.Cards...)
	now = timestamp.Next(current.Set.UpdatedAt, now)
	card := PrepareCreatedCard(current.Set.OwnerID, current.Set.ID, current.Theme, current.Set.CardCount, now, newID)
	next.Cards = append(next.Cards, card)
	next.Set.CardCount, next.Set.UpdatedAt = len(next.Cards), now
	return next, card, nil
}

func PrepareDeletedCard(current Project, cardID string, now time.Time) (Project, error) {
	if current.Set.CardCount != len(current.Cards) {
		return current, fmt.Errorf("套组卡牌资料不完整，请重新读取核对")
	}
	if current.Set.CardCount <= 1 {
		return current, fmt.Errorf("套组至少保留一张卡牌")
	}
	next := current
	next.Cards = make([]Card, 0, len(current.Cards)-1)
	found := false
	for _, card := range current.Cards {
		if card.ID == cardID {
			found = true
			continue
		}
		card.Index = len(next.Cards) + 1
		next.Cards = append(next.Cards, card)
	}
	if !found {
		return current, fmt.Errorf("卡牌不存在")
	}
	next.Set.CardCount, next.Set.UpdatedAt = len(next.Cards), timestamp.Next(current.Set.UpdatedAt, now)
	return next, nil
}

func NormalizeThemeInput(input Theme) (Theme, error) {
	input.Name, input.Prompt = strings.TrimSpace(input.Name), strings.TrimSpace(input.Prompt)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 40 {
		return input, fmt.Errorf("卡牌主题名称需为 1-40 个字符")
	}
	if input.Prompt == "" || utf8.RuneCountInString(input.Prompt) > 500 {
		return input, fmt.Errorf("卡牌主题提示词需为 1-500 个字符")
	}
	input.Faction, input.Description, input.CoverURL = strings.TrimSpace(input.Faction), strings.TrimSpace(input.Description), strings.TrimSpace(input.CoverURL)
	if utf8.RuneCountInString(input.Faction) > 30 || utf8.RuneCountInString(input.Description) > 300 {
		return input, fmt.Errorf("主题阵营或说明超出允许长度")
	}
	input.Color = NormalizeCardColor(input.Color, "#8A5A44")
	input.ID, input.Version, input.CreatedAt, input.UpdatedAt = "", 0, time.Time{}, time.Time{}
	return input, nil
}

func PrepareTheme(current *Theme, input Theme, id, coverURL string, now time.Time) (Theme, error) {
	input, err := NormalizeThemeInput(input)
	if err != nil {
		return Theme{}, err
	}
	input.ID, input.Version, input.CreatedAt, input.UpdatedAt = id, 1, now.UTC(), now.UTC()
	if current != nil {
		input.ID, input.Version, input.CreatedAt, input.UpdatedAt = current.ID, current.Version+1, current.CreatedAt, timestamp.Next(current.UpdatedAt, now)
	}
	if input.CoverURL == "" {
		input.CoverURL = coverURL
	}
	return input, nil
}

func NormalizeCardColor(value, fallback string) string {
	if value = strings.TrimSpace(value); len(value) == 7 && strings.HasPrefix(value, "#") {
		return value
	}
	return fallback
}

func truncateCardText(value string, count int) string {
	runes := []rune(value)
	if len(runes) > count {
		return string(runes[:count])
	}
	return value
}
