package cards

import (
	"reflect"
	"testing"
	"time"
)

func TestCardCommandCreationAndDeleteKeepOriginalFields(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	serial := 0
	newID := func(string) string { serial++; return string(rune('a' + serial)) }
	theme := Theme{ID: "theme", Name: "作者主题", Faction: "自然", Prompt: "原创", Enabled: true, Color: "#346873"}
	project, err := PrepareCreatedSet(CreateSetInput{ThemeID: theme.ID, CardCount: 6}, theme, "work", "owner", now, newID)
	if err != nil || project.Set.CardCount != 6 || project.Cards[0].Rarity != "SSR" || project.Cards[0].ImageURL != "" {
		t.Fatal("初始套组字段与原业务不一致", err)
	}
	before := project
	before.Cards = append([]Card(nil), project.Cards...)
	theme.Enabled = false
	project.Theme = theme
	added, card, err := PrepareAddedCard(project, now, newID)
	if err != nil || card.ImageURL != "" || card.Index != 7 || !added.Set.UpdatedAt.After(now) || !reflect.DeepEqual(project.Cards, before.Cards) {
		t.Fatal("新增卡牌改变原卡面或为已有套组增加启用门槛", err)
	}
	deleted, err := PrepareDeletedCard(added, added.Cards[1].ID, now)
	if err != nil || len(deleted.Cards) != 6 || deleted.Cards[1].ID != added.Cards[2].ID || deleted.Cards[1].Index != 2 || !deleted.Cards[1].CreatedAt.Equal(added.Cards[2].CreatedAt) {
		t.Fatal("删除没有重排索引或改变了剩余卡面原时间", err)
	}
	last := deleted
	last.Cards, last.Set.CardCount = last.Cards[:1], 1
	if _, err := PrepareDeletedCard(last, last.Cards[0].ID, now); err == nil {
		t.Fatal("删除了套组最后一张卡牌")
	}
}
