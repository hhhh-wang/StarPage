package app

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
)

func publicCatalogFixture() *Service {
	s := profileServiceFixture()
	s.works = map[string]*content.Work{}
	s.publications = map[string]*editor.Publication{}
	s.series = map[string]*content.Series{}
	s.likes = map[string]map[string]time.Time{}
	s.favorites = map[string]map[string]time.Time{}
	s.topics = map[string]*cms.Topic{}
	return s
}

func addCatalogWork(s *Service, id string) {
	s.works[id] = &content.Work{ID: id, Type: "book", OwnerID: "owner-test"}
	s.publications[id] = &editor.Publication{ID: id, WorkID: id, AuthorID: "owner-test", Kind: "book", Status: content.StatusPublished, Tags: []string{"成长", "成长"}, Pages: []editor.Page{{ID: "page"}}, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func TestCatalogPaginationIsStableAndOverflowSafe(t *testing.T) {
	s := publicCatalogFixture()
	for i := 0; i < 25; i++ {
		addCatalogWork(s, fmt.Sprintf("work-%02d", i))
	}
	for _, sort := range []string{"latest", "hot", "views", "recommended"} {
		for repeat := 0; repeat < 10; repeat++ {
			first := s.ListPublications("", PublicationFilter{Sort: sort, Page: 1, PageSize: 12})
			second := s.ListPublications("", PublicationFilter{Sort: sort, Page: 2, PageSize: 12})
			if first.Items[0].ID != "work-00" || second.Items[0].ID != "work-12" || first.Topics[0].Count != 25 {
				t.Fatal("同分作品排序不稳定或重复标签错误计数")
			}
		}
	}
	last := s.ListPublications("", PublicationFilter{Page: math.MaxInt, PageSize: 12})
	if last.Page != 3 || len(last.Items) != 1 {
		t.Fatal("超大页码未收敛到末页")
	}
}

func TestPublicSeriesExcludesDraftAndUnpublishedWorkIdentifiers(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "visible")
	s.publications["visible"].SeriesID = "published-series"
	s.series["published-series"] = &content.Series{ID: "published-series", OwnerID: "owner-test", Status: "published", WorkCount: 99, WorkOrder: []string{"secret-draft", "visible"}}
	s.series["private-series"] = &content.Series{ID: "private-series", OwnerID: "owner-test", Status: "draft", WorkCount: 12}
	s.series["empty-series"] = &content.Series{ID: "empty-series", OwnerID: "owner-test", Status: "published", WorkCount: 12}
	result := s.ListPublications("", PublicationFilter{})
	if len(result.Series) != 1 || result.Series[0].WorkCount != 1 || !reflect.DeepEqual(result.Series[0].WorkOrder, []string{"visible"}) {
		t.Fatal("系列目录暴露未公开内容")
	}
	if _, err := s.SeriesPage("private-series"); err == nil {
		t.Fatal("草稿系列允许匿名读取")
	}
	if _, err := s.SeriesPage("empty-series"); err == nil {
		t.Fatal("无公开作品的系列泄露元信息")
	}
	if s.series["published-series"].WorkCount != 99 || len(s.series["published-series"].WorkOrder) != 2 {
		t.Fatal("公开视图改变内部系列")
	}
}

func TestDeletedWorkExcludedAcrossCatalogDetailSeriesAndHome(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "visible")
	addCatalogWork(s, "deleted")
	deleted := time.Now()
	s.works["deleted"].DeletedAt = &deleted
	s.publications["deleted"].AuthorID = "hidden-author"
	s.topics["topic"] = &cms.Topic{ID: "topic", Enabled: true, WorkIDs: []string{"visible", "deleted", "private"}}
	s.courses = map[string]*education.Course{"public": {Status: "published"}, "private": {Status: "published", SchoolID: "org"}}
	result := s.ListPublications("", PublicationFilter{})
	if result.Total != 1 {
		t.Fatal("目录包含已删除作品")
	}
	if _, err := s.GetPublication("", "deleted"); err == nil {
		t.Fatal("详情绕过了目录可见性")
	}
	if _, err := s.ToggleLike("owner-test", "deleted"); err == nil {
		t.Fatal("已删除作品仍可点赞")
	}
	if _, err := s.ToggleFavorite("missing-user", "visible"); err == nil {
		t.Fatal("不存在的用户可收藏")
	}
	home := s.HomePage()
	if home.Stats["works"] != 1 || home.Stats["creators"] != 1 || home.Stats["chapters"] != 1 || home.Stats["courses"] != 1 {
		t.Fatal("首页统计包括不可公开内容")
	}
	topics := s.PublicTopics()
	if len(topics) != 1 || !reflect.DeepEqual(topics[0].WorkIDs, []string{"visible"}) {
		t.Fatal("专题列表暴露未公开作品编号")
	}
	topic, cards, err := s.PublicTopic("topic")
	if err != nil || len(cards) != 1 || !reflect.DeepEqual(topic.WorkIDs, []string{"visible"}) {
		t.Fatal("专题详情与目录可见范围不一致")
	}
}
