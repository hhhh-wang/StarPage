package cms

import (
	"strings"
	"testing"
)

func TestEditorialLinksRejectUnsafeSchemesAndControls(t *testing.T) {
	for _, value := range []string{"", "/", "/blog/story?from=home#intro"} {
		if !LocalLink(value) || !MediaURL(value) {
			t.Fatalf("合法站内路径被拒绝：%q", value)
		}
	}
	for _, value := range []string{"https://example.test/image.png", "http://example.test/video.mp4"} {
		if LocalLink(value) || !MediaURL(value) {
			t.Fatalf("媒体与导航路径边界错误：%q", value)
		}
	}
	for _, value := range []string{"//example.test", "/\\example.test", "/\x00evil", "/\vevil", "/bad%zz", "javascript:alert(1)", "data:image/svg+xml,test", "https://user@example.test/a", "/" + strings.Repeat("a", 2048)} {
		if LocalLink(value) || MediaURL(value) {
			t.Fatalf("无效地址被接受：%q", value)
		}
	}
}

func TestArticleValidationRejectsOversizedMetadata(t *testing.T) {
	for _, input := range []Article{
		{Title: "文章", Tags: make([]string, 13)},
		{Title: "文章", Tags: []string{strings.Repeat("星", 21)}},
		{Title: "文章", Slug: "invalid/slug"},
		{Title: "文章", Type: "unknown"},
	} {
		if err := ValidateArticle(input); err == nil {
			t.Fatalf("无效文章字段未拒绝：%+v", input)
		}
	}
}
