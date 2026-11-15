package app

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/print"
)

func publicationFixture(t *testing.T) (*Service, identity.Actor) {
	s, actor := adminAccountsFixture(t)
	s.users["owner"] = &identity.User{ID: "owner", Status: identity.StatusActive, Nickname: "测试作者"}
	s.works["work"] = &content.Work{ID: "work", OwnerID: "owner", Title: "测试星页", Type: content.WorkTypeBook, Status: content.StatusPending, UpdatedAt: time.Now().UTC()}
	s.publications["current"] = &editor.Publication{ID: "current", WorkID: "work", AuthorID: "owner", Status: content.StatusPending, CreatedAt: time.Now().UTC(), Pages: []editor.Page{{ID: "page", Ratio: "4:3", Narration: "待审原文"}}}
	s.reviews["review"] = &admin.ReviewItem{ID: "review", WorkID: "work", PublicationID: "current", Status: "pending"}
	return s, actor
}

func TestReviewRejectsWithdrawnSupersededOrDeletedTargets(t *testing.T) {
	for _, kind := range []string{"withdrawn", "superseded", "deleted", "newer", "wrong-owner"} {
		t.Run(kind, func(t *testing.T) {
			s, actor := publicationFixture(t)
			switch kind {
			case "withdrawn":
				s.publications["current"].Status = "unpublished"
			case "superseded":
				s.publications["current"].Status = "superseded"
			case "deleted":
				now := time.Now()
				s.works["work"].DeletedAt = &now
			case "newer":
				s.publications["new"] = &editor.Publication{ID: "new", WorkID: "work", CreatedAt: time.Now().Add(time.Hour)}
			case "wrong-owner":
				s.publications["current"].AuthorID = "other"
			}
			before := copyValue(*s.publications["current"])
			if _, err := s.ApproveReview(actor, "review", ApproveReviewInput{Note: "复核通过"}); err == nil {
				t.Fatal("无效快照被批准")
			}
			if _, err := s.RejectReview(actor, "review", RejectReviewInput{Reason: "复核不通过"}); err == nil {
				t.Fatal("无效快照被驳回")
			}
			if !reflect.DeepEqual(before, *s.publications["current"]) || s.reviews["review"].Status != "pending" || len(s.audits) != 0 {
				t.Fatal("无效审核留下副作用")
			}
		})
	}
}

func TestReviewApprovesOnlyCurrentSnapshotAndRetiresOldPublicVersions(t *testing.T) {
	s, actor := publicationFixture(t)
	now := time.Now().Add(-time.Hour)
	s.publications["old"] = &editor.Publication{ID: "old", WorkID: "work", AuthorID: "owner", Status: content.StatusPublished, CreatedAt: now, PublishedAt: &now}
	s.assets["asset"] = &media.Asset{ID: "asset", OwnerID: "owner", URL: "https://example.invalid/image", Status: "rejected"}
	s.publications["current"].CoverURL = s.assets["asset"].URL
	_, err := s.ApproveReview(actor, "review", ApproveReviewInput{Note: "通过"})
	adminStatus(t, err, http.StatusConflict)
	s.assets["asset"].Status = "ready"
	if _, err = s.ApproveReview(actor, "review", ApproveReviewInput{Note: "完整复核通过"}); err != nil {
		t.Fatal(err)
	}
	if s.publications["old"].Status != "superseded" || s.publications["current"].Status != content.StatusPublished {
		t.Fatal("新旧公开状态错误")
	}
	_, err = s.ApproveReview(actor, "review", ApproveReviewInput{Note: "重复复核"})
	adminStatus(t, err, http.StatusConflict)
	copy, err := s.AdminPublication("current")
	if err != nil {
		t.Fatal(err)
	}
	copy.Pages[0].Narration = "修改返回值"
	if s.publications["current"].Pages[0].Narration != "待审原文" {
		t.Fatal("快照读取返回共享数据")
	}
}

func TestRestoreRequiresReviewedSnapshotAndSelectsLatest(t *testing.T) {
	s, actor := publicationFixture(t)
	s.works["work"].Status = content.StatusDraft
	s.publications["current"].Status = "unpublished"
	_, err := s.AdminRestoreWork(actor, "work", "恢复复核")
	adminStatus(t, err, http.StatusConflict)
	for _, id := range []string{"a", "b"} {
		now := time.Now().Add(-time.Hour)
		s.publications[id] = &editor.Publication{ID: id, WorkID: "work", AuthorID: "owner", Status: "unpublished", CreatedAt: time.Unix(10, 0), PublishedAt: &now}
	}
	for i := 0; i < 20; i++ {
		if s.restorablePublicationLocked("work").ID != "b" {
			t.Fatal("恢复选择不稳定")
		}
	}
	if _, err = s.AdminRestoreWork(actor, "work", "复核后恢复"); err != nil {
		t.Fatal(err)
	}
	if s.publications["b"].Status != content.StatusPublished || s.publications["current"].Status == content.StatusPublished {
		t.Fatal("恢复了未经审核的内容")
	}
}

func TestReportTakeDownRemovesEveryPublicVersionAndPendingReview(t *testing.T) {
	s, actor := publicationFixture(t)
	now := time.Now()
	for _, id := range []string{"old", "other"} {
		s.publications[id] = &editor.Publication{ID: id, WorkID: "work", AuthorID: "owner", Status: content.StatusPublished, PublishedAt: &now}
	}
	s.reports["report"] = &community.Report{ID: "report", WorkID: "work", PublicationID: "old", Status: community.ReportPending, ReporterID: "owner"}
	_, err := s.ResolveReport(actor, "report", ResolveReportInput{Action: "unexpected", Resolution: "说明"})
	adminStatus(t, err, http.StatusBadRequest)
	if _, err = s.ResolveReport(actor, "report", ResolveReportInput{Action: "take_down", Resolution: "举报复核下架"}); err != nil {
		t.Fatal(err)
	}
	for _, publication := range s.publications {
		if publication.Status == content.StatusPublished || publication.Status == content.StatusPending {
			t.Fatal("仍存在可读或待审版本")
		}
	}
	if s.reviews["review"].Status != "canceled" || s.reports["report"].Status != community.ReportResolved {
		t.Fatal("审核或举报状态未同步")
	}
	_, err = s.ApproveReview(actor, "review", ApproveReviewInput{Note: "迟到审核"})
	adminStatus(t, err, http.StatusConflict)
}

func TestCurationOwnershipAndInvalidInputAreAtomic(t *testing.T) {
	s, actor := publicationFixture(t)
	before := copyValue(*s.works["work"])
	tags, series := []string{"新标签"}, "foreign"
	s.series[series] = &content.Series{ID: series, OwnerID: "other"}
	_, err := s.AdminPatchWork(actor, "work", AdminWorkPatch{Tags: &tags, SeriesID: &series})
	adminStatus(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(before, *s.works["work"]) || len(s.audits) != 0 {
		t.Fatal("无效系列导致部分修改")
	}
	old := time.Unix(1, 0)
	_, err = s.AdminPatchWork(actor, "work", AdminWorkPatch{ExpectedUpdatedAt: &old, Tags: &tags})
	adminStatus(t, err, http.StatusConflict)
	_, err = s.AdminPatchWork(identity.Actor{AdminID: "missing", Role: "super_admin"}, "work", AdminWorkPatch{Tags: &tags})
	adminStatus(t, err, http.StatusForbidden)
}

func TestModerationRejectsDeletedAssetAndRequiresExplanation(t *testing.T) {
	s, actor := publicationFixture(t)
	s.assets["asset"] = &media.Asset{ID: "asset", OwnerID: "owner", Status: "deleted"}
	s.moderation["item"] = &admin.ModerationItem{ID: "item", AssetID: "asset", OwnerID: "owner", Status: "pending"}
	if _, err := s.ApproveModeration(actor, "item", ApproveModerationInput{Note: "已检查"}); err == nil {
		t.Fatal("已删除素材被恢复")
	}
	s.assets["asset"].Status = "pending"
	_, err := s.ApproveModeration(actor, "item", ApproveModerationInput{Note: strings.Repeat("长", 201)})
	adminStatus(t, err, http.StatusBadRequest)
	if s.assets["asset"].Status != "pending" || s.moderation["item"].Status != "pending" {
		t.Fatal("失败仍改变状态")
	}
}

func TestPurgeProtectsOrdersNotariesAndRunningJobs(t *testing.T) {
	for _, kind := range []string{"order", "notary", "job"} {
		t.Run(kind, func(t *testing.T) {
			s, actor := publicationFixture(t)
			now := time.Now()
			s.works["work"].DeletedAt = &now
			switch kind {
			case "order":
				s.printOrders["order-id"] = &print.Order{WorkID: "work"}
			case "notary":
				s.notaries["notary"] = &notary.Record{WorkID: "work"}
			case "job":
				s.jobsByID["job"] = &ai.Job{WorkID: "work", Status: ai.JobRunning}
			}
			if err := s.AdminPurgeWork(actor, "work"); err == nil {
				t.Fatal("引用中的作品被彻底删除")
			}
			if s.works["work"] == nil || s.publications["current"] == nil {
				t.Fatal("拒绝前删除了内容")
			}
		})
	}
}

func TestAuthorResubmissionWithdrawalAndDeletionRetirePendingReviews(t *testing.T) {
	s, _ := publicationFixture(t)
	s.documents["work"] = &editor.Document{SchemaVersion: 1, WorkID: "work", Revision: 1, Meta: editor.Meta{Title: "测试星页", Ratio: "4:3"}, Pages: []editor.Page{{ID: "page", Ratio: "4:3", Narration: "安全测试内容"}}}
	first, err := s.PublishWork("owner", "work")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.PublishWork("owner", "work")
	if err != nil {
		t.Fatal(err)
	}
	if s.reviews[first.Review.ID].Status != "superseded" || s.publications[first.Publication.ID].Status != "superseded" {
		t.Fatal("新发布未替代旧审核")
	}
	if err = s.UnpublishWork("owner", "work"); err != nil {
		t.Fatal(err)
	}
	if s.reviews[second.Review.ID].Status != "canceled" {
		t.Fatal("撤回未取消审核")
	}
	third, err := s.PublishWork("owner", "work")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteWork("owner", "work"); err != nil {
		t.Fatal(err)
	}
	if s.reviews[third.Review.ID].Status != "canceled" || s.publications[third.Publication.ID].Status != "archived" {
		t.Fatal("删除未归档并取消审核")
	}
}
