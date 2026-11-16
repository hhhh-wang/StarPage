package content

import (
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/video"
)

func TestCreativeCommandNormalizationKeepsOriginalThemeDigest(t *testing.T) {
	input := Command{Operation: "upsert_card_theme", RequestKey: "theme-original", Creative: &CreativeCommand{CardThemeInput: &cards.Theme{ID: "client-id", Name: " 原创主题 ", Prompt: " 原主题提示 ", Tags: []string{"自然", "自然"}, Version: 99, CreatedAt: time.Now(), UpdatedAt: time.Now(), Enabled: true}}}
	first, err := NormalizeCommand(input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NormalizeCommand(first)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatal("规范化没有稳定保留原请求参数", err)
	}
	a, _ := CommandDigest(first)
	b, _ := CommandDigest(second)
	if a != b || first.Creative.ThemeID != "" || first.Creative.CardThemeInput.ID != "" || first.Creative.CardThemeInput.Version != 0 || input.Creative.CardThemeInput.ID != "client-id" {
		t.Fatal("主题准备改变了原摘要或改写客户端输入")
	}
	wrong := first
	wrong.Creative = &CreativeCommand{CardThemeInput: first.Creative.CardThemeInput, VideoInput: &video.CreateProjectInput{Theme: "混入的视频", AgreementAccepted: true}}
	if _, err := NormalizeCommand(wrong); err == nil {
		t.Fatal("一个命令接受了不匹配的多个创作参数")
	}
}
