package content

import (
	"strings"
	"time"
)

func PrepareCreatedCharacter(input CreateCharacterInput, work Work, id, imageURL string, now time.Time) Character {
	style, category := strings.TrimSpace(input.Style), strings.TrimSpace(input.Category)
	if style == "" {
		style = work.Style
	}
	if category == "" {
		category = "主角"
	}
	return Character{ID: id, Name: strings.TrimSpace(input.Name), Category: category, Role: strings.TrimSpace(input.Role), Age: strings.TrimSpace(input.Age), Gender: strings.TrimSpace(input.Gender), Appearance: strings.TrimSpace(input.Appearance), Style: style, Prompt: strings.TrimSpace(input.Prompt), RefImageURL: strings.TrimSpace(input.RefImageURL), ImageURL: imageURL, Actions: selectCharacterMotion(input.Actions, []string{"站立", "奔跑", "伸手", "拥抱", "回头", "坐下", "跳跃", "挥手", "阅读", "沉思"}), Expressions: selectCharacterMotion(input.Expressions, []string{"微笑", "惊喜", "难过", "生气", "好奇", "害羞", "坚定", "困倦", "大笑", "担忧"}), Status: "ready", CreatedAt: now.UTC().Truncate(time.Microsecond)}
}

func selectCharacterMotion(values, options []string) []string {
	allowed, seen, result := map[string]bool{}, map[string]bool{}, []string{}
	for _, value := range options {
		allowed[value] = true
	}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if allowed[value] && !seen[value] && len(result) < 4 {
			seen[value], result = true, append(result, value)
		}
	}
	return result
}
