package community

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
)

func TestPublicSeriesFiltersPrivateForeignAndDuplicateOrderWithoutChangingDraft(t *testing.T) {
	series := content.Series{ID: "series", OwnerID: "owner", Status: "published", WorkCount: 20, WorkOrder: []string{"private", "visible", "visible", "foreign"}, Tags: []string{"原标签"}}
	before := append([]string{}, series.WorkOrder...)
	cards := []PublicationCard{{PublicationSummary: editor.PublicationSummary{WorkID: "visible", SeriesID: "series", AuthorID: "owner"}}, {PublicationSummary: editor.PublicationSummary{WorkID: "foreign", SeriesID: "series", AuthorID: "other"}}}
	view := PublicSeries(series, cards)
	if view == nil || view.WorkCount != 1 || !reflect.DeepEqual(view.WorkOrder, []string{"visible"}) || !reflect.DeepEqual(series.WorkOrder, before) || series.WorkCount != 20 {
		t.Fatal("公开系列改变了草稿或暴露了不可见作品", view)
	}
	view.WorkOrder[0], view.Tags[0] = "changed", "changed"
	if series.WorkOrder[1] != "visible" || series.Tags[0] != "原标签" {
		t.Fatal("公开视图共享了作者草稿切片")
	}
	series.Status = "draft"
	if PublicSeries(series, cards) != nil {
		t.Fatal("草稿系列进入了公开目录")
	}
}

func TestRecommendationPrioritizesKnownInterestsAndKeepsFutureTimesFinite(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	interest := PublicationCard{PublicationSummary: editor.PublicationSummary{Tags: []string{"自然"}, PublishedAt: now.Add(-24 * time.Hour)}}
	popular := PublicationCard{PublicationSummary: editor.PublicationSummary{Tags: []string{"数学"}, LikeCount: 100, ViewCount: 1000, PublishedAt: now}}
	weights := map[string]float64{"自然": 3}
	if RecommendationScore(interest, weights, false, now) <= RecommendationScore(popular, weights, false, now) {
		t.Fatal("个人已知兴趣没有优先于无关热门内容")
	}
	interest.PublishedAt = now.Add(time.Hour)
	before := RecommendationScore(interest, weights, false, now)
	interest.Liked = true
	after := RecommendationScore(interest, weights, true, now)
	if math.IsNaN(after) || math.IsInf(after, 0) || after >= before {
		t.Fatal("未来发布时间或已有互动使推荐排序失效")
	}
}

func TestSearchTokensRetainChineseWordsDigitsAndIndependentFields(t *testing.T) {
	values := SearchTokens("校园观察 0123456789", "KaiTi 作者字体")
	present := map[string]bool{}
	for _, value := range values {
		present[value] = true
	}
	for _, value := range []string{"校园", "园观", "观察", "0123456789", "kaiti", "作者", "字体"} {
		if !present[value] {
			t.Fatal("检索词丢失中文、作者字段或数字", value)
		}
	}
	if present["观察作者"] {
		t.Fatal("独立文本字段被拼成不存在的词")
	}
}

func TestSearchTokensMatchChinesePhrasesInsideLongerTextAndMixedFields(t *testing.T) {
	index := map[string]bool{}
	for _, token := range SearchTokens("社区真实路由星页", "校园观察记录", "星页2026KaiTi作者字体") {
		index[token] = true
	}
	for _, query := range []string{"社区真实路由", "真实路由", "校园观", "校园观察", "2026KaiTi", "KaiTi作者", "作者字体"} {
		for _, token := range SearchTokens(query) {
			if !index[token] {
				t.Errorf("较长标题或中英文混排不能检索已有片段 %q，缺少词 %q", query, token)
			}
		}
	}
	if index["星页校"] || index["路由校园"] {
		t.Fatal("检索索引拼接了不同字段")
	}
}
