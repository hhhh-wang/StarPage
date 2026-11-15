package app

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
)

func TestReadingProgressInvalidPageDoesNotOverwriteExisting(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "work-test")
	s.publications["work-test"].Pages = []editor.Page{{ID: "one"}, {ID: "two"}}
	first, err := s.SaveReadingProgress("owner-test", "work-test", "two", 0)
	if err != nil || first.PageIndex != 1 {
		t.Fatalf("保存失败：%v", err)
	}
	if _, err := s.SaveReadingProgress("owner-test", "work-test", "foreign", 0); err == nil {
		t.Fatal("错误页面允许保存")
	}
	current, _ := s.GetReadingProgress("owner-test", "work-test")
	if !reflect.DeepEqual(first, current) {
		t.Fatal("无效保存修改了进度")
	}
	s.users["other"] = &identity.User{ID: "other", Status: identity.StatusActive}
	if _, err := s.GetReadingProgress("other", "work-test"); err == nil {
		t.Fatal("用户读取了他人进度")
	}
	now := time.Now()
	s.works["work-test"].DeletedAt = &now
	if _, err := s.GetReadingProgress("owner-test", "work-test"); err == nil {
		t.Fatal("已删除作品仍返回阅读信息")
	}
}

func TestPendingCommentsVisibleOnlyToTheirAuthor(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "work-test")
	s.comments = map[string][]*community.Comment{"work-test": {{ID: "visible", Status: "visible"}, {ID: "mine", UserID: "owner-test", Status: "pending"}, {ID: "other", UserID: "other", Status: "pending"}, {ID: "hidden", UserID: "owner-test", Status: "hidden"}}}
	anonymous, _ := s.GetPublication("", "work-test")
	owner, _ := s.GetPublication("owner-test", "work-test")
	if len(anonymous.Comments) != 1 || len(owner.Comments) != 2 {
		t.Fatal("待审核评论的可见范围错误")
	}
}

func TestReportValidationAndLookupAreOwnerScoped(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "work-test")
	s.reports = map[string]*community.Report{}
	s.assets = map[string]*media.Asset{"mine": {URL: "/my.png", OwnerID: "owner-test", MimeType: "image/png", Status: "pending"}, "audio": {URL: "/my.wav", OwnerID: "owner-test", MimeType: "audio/wav", Status: "approved"}, "other": {URL: "/other.png", OwnerID: "other", MimeType: "image/png", Status: "approved"}}
	for _, input := range []ReportInput{{PublicationID: "work-test", Reason: "原因", Evidence: []string{"/my.wav"}}, {PublicationID: "work-test", Reason: "原因", Evidence: []string{"/other.png"}}, {PublicationID: "work-test", Reason: "原因", Detail: strings.Repeat("星", 2001)}, {PublicationID: "work-test", Reason: "原因", Evidence: []string{"1", "2", "3", "4"}}} {
		if _, err := s.SubmitReport("owner-test", input); err == nil {
			t.Fatal("非法举报未拒绝")
		}
	}
	if len(s.reports) != 0 || len(s.notifications) != 0 {
		t.Fatal("失败产生举报或通知")
	}
	result, err := s.SubmitReport("owner-test", ReportInput{PublicationID: "work-test", Reason: "原因", Evidence: []string{"/my.png"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.MyReports("owner-test", "work-test")) != 1 || len(s.MyReports("other", "work-test")) != 0 || len(s.MyReports("owner-test", "other-work")) != 0 {
		t.Fatal("举报查询归属错误")
	}
	result.Evidence[0] = "changed"
	if s.MyReports("owner-test", "work-test")[0].Evidence[0] != "/my.png" {
		t.Fatal("返回证据共享状态")
	}
}

func TestSeriesAndTopicSelectLatestSnapshotOnceInConfiguredOrder(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "work-a")
	addCatalogWork(s, "work-b")
	s.series["series"] = &content.Series{ID: "series", OwnerID: "owner-test", Status: "published", WorkOrder: []string{"work-b", "work-b", "work-a"}}
	for _, publication := range s.publications {
		publication.SeriesID = "series"
	}
	newer := *s.publications["work-a"]
	newer.ID = "new-snapshot"
	newer.CreatedAt = newer.CreatedAt.Add(time.Hour)
	s.publications[newer.ID] = &newer
	s.topics["topic"] = &cms.Topic{ID: "topic", Enabled: true, WorkIDs: []string{"work-b", "work-a", "work-b"}}
	series, err := s.SeriesPage("series")
	if err != nil {
		t.Fatal(err)
	}
	items := series["items"].([]PublicationCard)
	if len(items) != 2 || items[0].WorkID != "work-b" || items[1].ID != "new-snapshot" {
		t.Fatal("系列顺序或去重错误")
	}
	topic, cards, err := s.PublicTopic("topic")
	if err != nil || len(cards) != 2 || len(topic.WorkIDs) != 2 || cards[1].ID != "new-snapshot" {
		t.Fatal("专题未按最新快照去重")
	}
}
