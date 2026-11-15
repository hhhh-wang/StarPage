package app

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func editorialServiceFixture() *Service {
	s := publicCatalogFixture()
	addCatalogWork(s, "work-test")
	now := time.Now().UTC()
	s.activities = map[string]*cms.Activity{"activity": {ID: "activity", Title: "测试活动", Status: "published", StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour), Capacity: 1, AllowSubmissions: true}}
	s.signups = map[string]*cms.ActivitySignup{}
	s.activitySubmissions = map[string]*cms.ActivitySubmission{}
	s.articles = map[string]*cms.Article{}
	s.banners = map[string]*cms.Banner{}
	s.notices = map[string]*cms.Notice{}
	s.faqs = map[string]*cms.FAQ{}
	s.feedbacks = map[string]*cms.Feedback{}
	s.assets = map[string]*media.Asset{}
	s.tags = map[string]*admin.TagDefinition{}
	s.admins = map[string]*identity.Admin{"judge-test": {ID: "judge-test", DisplayName: "当前管理员", Role: "super_admin", Status: identity.StatusActive}}
	return s
}

func TestPublicEditorialVisibilityAndStableArticlePaging(t *testing.T) {
	s := editorialServiceFixture()
	s.activities["draft"] = &cms.Activity{ID: "draft", Status: "draft"}
	s.activities["archived"] = &cms.Activity{ID: "archived", Status: "archived"}
	if list := s.Activities(); len(list) != 1 || list[0].ID != "activity" {
		t.Fatal("公开活动泄露未发布条目")
	}
	if _, err := s.Activity("draft"); err == nil {
		t.Fatal("可读取草稿活动")
	}
	for i := 0; i < 21; i++ {
		id := fmt.Sprintf("article-%02d", i)
		s.articles[id] = &cms.Article{ID: id, Slug: id, Title: id, Type: "blog", Status: "published", Content: "<script>alert(1)</script><h2>正文</h2>", PublishedAt: time.Unix(1, 0)}
	}
	s.articles["private"] = &cms.Article{ID: "private", Status: "draft"}
	for i := 0; i < 10; i++ {
		result := s.Articles("all", "", 2, 9)
		if result.Total != 21 || result.Items[0].ID != "article-09" || result.Items[0].Content != "" {
			t.Fatal("分页不稳定或列表暴露正文")
		}
	}
	result := s.Articles("all", "", math.MaxInt, 9)
	if result.Page != 3 || len(result.Items) != 3 {
		t.Fatal("超大页码未收敛")
	}
	article, err := s.Article("article-00")
	if err != nil || strings.Contains(article.Content, "script") || !strings.Contains(article.Content, "<h2>") {
		t.Fatal("正文未净化或合法结构丢失")
	}
}

func TestActivityInvalidUpdateLeavesOriginalUntouched(t *testing.T) {
	s := editorialServiceFixture()
	before := *s.activities["activity"]
	actor := identity.Actor{AdminID: "judge-test"}
	_, err := s.UpdateActivity(actor, cms.Activity{ID: "activity", Title: "未保存标题", StartAt: before.EndAt.Add(time.Hour), Capacity: 1})
	if err == nil || !reflect.DeepEqual(before, *s.activities["activity"]) {
		t.Fatal("无效日期导致部分写入")
	}
	if _, err := s.UpdateActivity(actor, cms.Activity{ID: "missing", Title: "新标题"}); err == nil || len(s.activities) != 1 {
		t.Fatal("错误 ID 创建新活动")
	}
}

func editorialAssertStatus(t *testing.T, err error, status int) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Status != status {
		t.Fatalf("期望 HTTP %d，实际：%v", status, err)
	}
}

func TestCMSWritesRejectStaleOrForgedAdminPermissions(t *testing.T) {
	operations := map[string]func(*Service, identity.Actor) error{
		"article": func(s *Service, a identity.Actor) error {
			_, e := s.UpsertArticle(a, cms.Article{Title: "文章"})
			return e
		},
		"article-review": func(s *Service, a identity.Actor) error {
			_, e := s.ReviewArticle(a, "missing", ArticleReviewInput{Action: "approve", Note: "通过"})
			return e
		},
		"banner": func(s *Service, a identity.Actor) error {
			_, e := s.UpsertBanner(a, cms.Banner{Title: "运营位", Placement: "home-hero"})
			return e
		},
		"topic": func(s *Service, a identity.Actor) error {
			_, e := s.UpsertTopic(a, "", cms.TopicInput{Title: "专题", WorkIDs: []string{"work-test"}})
			return e
		},
		"topic-delete": func(s *Service, a identity.Actor) error { return s.DeleteTopic(a, "missing") },
		"notice": func(s *Service, a identity.Actor) error {
			_, e := s.UpsertNotice(a, cms.Notice{Title: "公告", Body: "正文"})
			return e
		},
		"faq": func(s *Service, a identity.Actor) error {
			_, e := s.UpsertFAQ(a, cms.FAQ{Category: "分类", Question: "问题", Answer: "答案"})
			return e
		},
		"activity": func(s *Service, a identity.Actor) error {
			_, e := s.UpdateActivity(a, cms.Activity{ID: "activity", Title: "活动"})
			return e
		},
		"tag": func(s *Service, a identity.Actor) error {
			_, e := s.UpsertAdminTag(a, "", AdminTagInput{Name: "标签"})
			return e
		},
		"tag-delete": func(s *Service, a identity.Actor) error { return s.DeleteAdminTag(a, "missing") },
		"signup": func(s *Service, a identity.Actor) error {
			_, e := s.ReviewActivitySignup(a, "missing", ActivitySignupReviewInput{Status: "approved", Note: "通过"})
			return e
		},
		"submission": func(s *Service, a identity.Actor) error {
			_, e := s.ReviewActivitySubmission(a, "missing", ActivitySubmissionReviewInput{Status: "approved", Note: "通过"})
			return e
		},
		"score": func(s *Service, a identity.Actor) error {
			_, e := s.ScoreActivitySubmission(a, "missing", ActivityScoreInput{Score: 0})
			return e
		},
		"feedback-reply": func(s *Service, a identity.Actor) error {
			_, e := s.ReplyFeedback(a, "missing", FeedbackReplyInput{Reply: "回复"})
			return e
		},
		"feedback-status": func(s *Service, a identity.Actor) error {
			_, e := s.UpdateFeedbackStatus(a, "missing", "processing")
			return e
		},
		"archive":         func(s *Service, a identity.Actor) error { _, e := s.ExportFeedbackArchive(a, "all"); return e },
		"roster-export":   func(s *Service, a identity.Actor) error { _, _, e := s.ActivitySignupCSV(a, "activity"); return e },
		"feedback-export": func(s *Service, a identity.Actor) error { _, _, e := s.AdminExportCSV(a, "feedback"); return e },
	}
	for name, operation := range operations {
		t.Run(name, func(t *testing.T) {
			s := editorialServiceFixture()
			actor := identity.Actor{AdminID: "judge-test", Role: "super_admin", DisplayName: "伪造身份"}
			for _, account := range []identity.Admin{
				{ID: "judge-test", Role: "admin_manager", Status: identity.StatusActive},
				{ID: "judge-test", Role: "super_admin", Status: identity.StatusDisabled},
			} {
				s.admins[actor.AdminID] = &account
				editorialAssertStatus(t, operation(s, actor), http.StatusForbidden)
			}
			delete(s.admins, actor.AdminID)
			editorialAssertStatus(t, operation(s, actor), http.StatusForbidden)
			if len(s.audits) != 0 || len(s.notifications) != 0 {
				t.Fatal("被拒绝的操作产生副作用")
			}
		})
	}
}

func TestCMSMissingUpdatesDoNotCreateOrAudit(t *testing.T) {
	s := editorialServiceFixture()
	a := identity.Actor{AdminID: "judge-test"}
	_, articleErr := s.UpsertArticle(a, cms.Article{ID: "missing", Title: "文章"})
	_, bannerErr := s.UpsertBanner(a, cms.Banner{ID: "missing", Title: "运营位", Placement: "home-hero"})
	_, topicErr := s.UpsertTopic(a, "missing", cms.TopicInput{Title: "专题", WorkIDs: []string{"work-test"}})
	_, noticeErr := s.UpsertNotice(a, cms.Notice{ID: "missing", Title: "公告", Body: "正文"})
	_, faqErr := s.UpsertFAQ(a, cms.FAQ{ID: "missing", Category: "分类", Question: "问题", Answer: "答案"})
	_, tagErr := s.UpsertAdminTag(a, "missing", AdminTagInput{Name: "标签"})
	for _, err := range []error{articleErr, bannerErr, topicErr, noticeErr, faqErr, tagErr} {
		editorialAssertStatus(t, err, http.StatusNotFound)
	}
	if len(s.articles)+len(s.banners)+len(s.topics)+len(s.notices)+len(s.faqs)+len(s.tags)+len(s.audits) != 0 {
		t.Fatal("不存在的更新创建记录或产生审计")
	}
}

func TestArticleReviewVersionScheduleAndSafeVideo(t *testing.T) {
	s := editorialServiceFixture()
	s.admins["operator"] = &identity.Admin{ID: "operator", Role: "operator", Status: identity.StatusActive}
	s.admins["reviewer"] = &identity.Admin{ID: "reviewer", Role: "reviewer", Status: identity.StatusActive}
	operator, reviewer := identity.Actor{AdminID: "operator", Role: "super_admin"}, identity.Actor{AdminID: "reviewer"}
	nextDay := time.Now().UTC().Add(24 * time.Hour)
	input := cms.Article{Title: "安全视频", Status: "review", Slug: "video-story", ScheduledAt: &nextDay, Content: `<figure><video controls playsinline preload="metadata" src="https://example.test/a.mp4" poster="javascript:alert(1)" onerror="alert(2)"><source src="/media/a.webm" type="video/webm"></video><figcaption>说明</figcaption></figure><video src="mailto:bad@example.test"></video><script>alert(3)</script><iframe src="https://example.test/embed"></iframe>`}
	created, err := s.UpsertArticle(operator, input)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"javascript:", "onerror", "mailto:", "<script", "<iframe"} {
		if strings.Contains(created.Content, forbidden) {
			t.Fatalf("正文保留危险内容：%s", forbidden)
		}
	}
	for _, expected := range []string{"<video", "controls", "playsinline", `preload="metadata"`, `src="https://example.test/a.mp4"`, `src="/media/a.webm"`, "<figcaption>说明"} {
		if !strings.Contains(created.Content, expected) {
			t.Fatalf("安全媒体结构丢失：%s", expected)
		}
	}
	if _, err := s.Article(created.Slug); err == nil {
		t.Fatal("未审文章公开可见")
	}
	stale := created.UpdatedAt.Add(-time.Second)
	_, err = s.ReviewArticle(reviewer, created.ID, ArticleReviewInput{Action: "approve", Note: "审核通过", ExpectedUpdatedAt: &stale})
	editorialAssertStatus(t, err, http.StatusConflict)
	if !reflect.DeepEqual(*created, *s.articles[created.ID]) {
		t.Fatal("过期审核修改了正文或状态")
	}
	approved, err := s.ReviewArticle(reviewer, created.ID, ArticleReviewInput{Action: "approve", Note: "审核通过", ExpectedUpdatedAt: &created.UpdatedAt})
	if err != nil || approved.Status != "scheduled" || !approved.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("审核未进入定时队列：%v", err)
	}
	input.ID, input.Status, input.ScheduledAt = approved.ID, "draft", nil
	cleared, err := s.SaveArticle(operator, cms.ArticleInput{Article: input, ExpectedUpdatedAt: &approved.UpdatedAt})
	if err != nil || cleared.ScheduledAt != nil || cleared.Status != "draft" {
		t.Fatalf("撤回草稿未清除定时：%v", err)
	}
	input.Status = "published"
	_, err = s.UpsertArticle(operator, input)
	editorialAssertStatus(t, err, http.StatusForbidden)
	input.Status = "review"
	_, err = s.SaveArticle(operator, cms.ArticleInput{Article: input, ExpectedUpdatedAt: &approved.UpdatedAt})
	editorialAssertStatus(t, err, http.StatusConflict)
}

func TestArticleResolvedSlugUniquenessAndAtomicFailure(t *testing.T) {
	s := editorialServiceFixture()
	actor := identity.Actor{AdminID: "judge-test"}
	s.articles["first_article"] = &cms.Article{ID: "first_article", Title: "原文", Slug: "original", Status: "draft"}
	s.articles["other"] = &cms.Article{ID: "other", Slug: "FIRST-ARTICLE"}
	before := copyValue(*s.articles["first_article"])
	_, err := s.UpsertArticle(actor, cms.Article{ID: "first_article", Title: "不得写入"})
	editorialAssertStatus(t, err, http.StatusConflict)
	if !reflect.DeepEqual(before, *s.articles["first_article"]) || len(s.audits) != 0 {
		t.Fatal("短链接冲突产生部分更新")
	}
	_, err = s.UpsertArticle(actor, cms.Article{Title: "新文章", Slug: "first-article"})
	editorialAssertStatus(t, err, http.StatusConflict)
}

func TestArticleTerminalReviewClearsScheduleAndAdvancesVersion(t *testing.T) {
	for _, action := range []string{"approve", "reject"} {
		t.Run(action, func(t *testing.T) {
			s := editorialServiceFixture()
			schedule := time.Now().UTC().Add(-time.Hour)
			if action == "reject" {
				schedule = schedule.Add(2 * time.Hour)
			}
			version := time.Now().UTC().Add(time.Hour)
			s.articles["article"] = &cms.Article{ID: "article", Title: "待审文章", Status: "review", ScheduledAt: &schedule, UpdatedAt: version}
			result, err := s.ReviewArticle(identity.Actor{AdminID: "judge-test"}, "article", ArticleReviewInput{Action: action, Note: "审核意见", ExpectedUpdatedAt: &version})
			if err != nil || result.ScheduledAt != nil || !result.UpdatedAt.After(version) {
				t.Fatalf("审核未清除无效排期或未推进版本：%v", err)
			}
			if action == "approve" && (result.Status != "published" || result.PublishedAt.IsZero()) || action == "reject" && result.Status != "rejected" {
				t.Fatal("审核目标状态错误")
			}
		})
	}
}

func TestArticleSaveDraftClearsScheduleAndIgnoresCallerPublicationTime(t *testing.T) {
	s := editorialServiceFixture()
	actor := identity.Actor{AdminID: "judge-test"}
	future := time.Now().UTC().Add(24 * time.Hour)
	for _, status := range []string{"draft", "rejected"} {
		input := cms.Article{Title: "排期测试", Status: status, ScheduledAt: &future, PublishedAt: future}
		created, err := s.UpsertArticle(actor, input)
		if err != nil || created.ScheduledAt != nil || !created.PublishedAt.IsZero() {
			t.Fatalf("新建 %s 保留了调用方排期或发布时间：%v", status, err)
		}
		input.ID, input.Status = created.ID, "scheduled"
		scheduled, err := s.UpsertArticle(actor, input)
		if err != nil || scheduled.ScheduledAt == nil {
			t.Fatalf("定时配置失败：%v", err)
		}
		input.Status = status
		withdrawn, err := s.UpsertArticle(actor, input)
		if err != nil || withdrawn.ScheduledAt != nil || !withdrawn.PublishedAt.IsZero() {
			t.Fatalf("撤回为 %s 未清除请求中仍保留的排期：%v", status, err)
		}
	}
	input := cms.Article{Title: "发布时间", Status: "published", PublishedAt: future}
	created, err := s.UpsertArticle(actor, input)
	if err != nil || created.PublishedAt.IsZero() || created.PublishedAt.Equal(future) {
		t.Fatalf("首次发布时间未由服务端生成：%v", err)
	}
	input.ID, input.PublishedAt = created.ID, future.Add(time.Hour)
	updated, err := s.UpsertArticle(actor, input)
	if err != nil || !updated.PublishedAt.Equal(created.PublishedAt) {
		t.Fatalf("正文编辑改变了既有发布时间：%v", err)
	}
	input.ScheduledAt = &future
	scheduled, err := s.UpsertArticle(actor, input)
	if err != nil || scheduled.Status != "scheduled" || scheduled.ScheduledAt == nil {
		t.Fatalf("published 加未来排期未保留兼容行为：%v", err)
	}
}

func TestCMSInvalidUpdatesPreserveSavedRowsAndAudit(t *testing.T) {
	s := editorialServiceFixture()
	a := identity.Actor{AdminID: "judge-test"}
	s.topics["topic"] = &cms.Topic{ID: "topic", Title: "原专题", WorkIDs: []string{"work-test"}, Enabled: true}
	s.banners["banner"] = &cms.Banner{ID: "banner", Title: "原运营位", Placement: "home-hero", Enabled: true}
	s.notices["notice"] = &cms.Notice{ID: "notice", Title: "原公告", Body: "原正文", Level: "info"}
	s.faqs["faq"] = &cms.FAQ{ID: "faq", Category: "原分类", Question: "原问题", Answer: "原答案"}
	s.tags["tag"] = &admin.TagDefinition{ID: "tag", Name: "原标签", Category: "分类"}
	s.tags["other"] = &admin.TagDefinition{ID: "other", Name: "Existing"}
	snapshot := func() map[string]any {
		return copyValue(map[string]any{"topics": s.topics, "banners": s.banners, "notices": s.notices, "faqs": s.faqs, "tags": s.tags})
	}
	before := snapshot()
	_, topicErr := s.UpsertTopic(a, "topic", cms.TopicInput{Title: "不能保存", WorkIDs: []string{"work-test", "missing"}})
	_, bannerErr := s.UpsertBanner(a, cms.Banner{ID: "banner", Title: "不能保存", Placement: "home-hero", ImageURL: "javascript:alert(1)"})
	_, noticeErr := s.UpsertNotice(a, cms.Notice{ID: "notice", Title: "不能保存", Body: "不能保存", Link: "//example.test"})
	_, faqErr := s.UpsertFAQ(a, cms.FAQ{ID: "faq", Category: "分类", Question: "不能保存", Answer: "不能保存", Sort: -1})
	_, tagErr := s.UpsertAdminTag(a, "tag", AdminTagInput{Name: "existing"})
	_, categoryErr := s.UpsertAdminTag(a, "tag", AdminTagInput{Name: "不能保存", Category: strings.Repeat("星", 21)})
	for _, err := range []error{topicErr, bannerErr, noticeErr, faqErr, categoryErr} {
		editorialAssertStatus(t, err, http.StatusBadRequest)
	}
	editorialAssertStatus(t, tagErr, http.StatusConflict)
	if !reflect.DeepEqual(before, snapshot()) || len(s.audits) != 0 {
		t.Fatal("校验失败部分修改了已保存数据或产生审计")
	}
}

func TestSignupReviewPreservesAuthorNoteVersionAndCSV(t *testing.T) {
	s := editorialServiceFixture()
	actor := identity.Actor{AdminID: "judge-test", DisplayName: "旧名字"}
	created, err := s.SignupActivity("owner-test", "activity", ActivitySignupInput{Name: "测试报名", Phone: "1" + strings.Repeat("0", 10), Note: "作者原始备注"})
	if err != nil {
		t.Fatal(err)
	}
	approved, err := s.ReviewActivitySignup(actor, created.ID, ActivitySignupReviewInput{Status: "approved", Note: "=审核备注", ExpectedUpdatedAt: &created.UpdatedAt})
	if err != nil || approved.Note != created.Note || approved.ReviewNote != "=审核备注" || !approved.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("审核备注与原始说明混淆：%v", err)
	}
	_, err = s.ReviewActivitySignup(actor, created.ID, ActivitySignupReviewInput{Status: "rejected", Note: "过期操作", ExpectedUpdatedAt: &created.UpdatedAt})
	editorialAssertStatus(t, err, http.StatusConflict)
	if !reflect.DeepEqual(*approved, *s.signups[created.ID]) || s.activities["activity"].SignupCount != 1 {
		t.Fatal("过期审核改变报名或名额")
	}
	body, _, err := s.ActivitySignupCSV(actor, "activity")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(body), "\uFEFF"))).ReadAll()
	if err != nil || rows[1][6] != created.Note || rows[1][7] != "'=审核备注" {
		t.Fatalf("导出缺少说明或公式保护：%v", err)
	}
	if s.audits[0].Action != "admin.activity.signup.export" || s.audits[0].ActorName != "当前管理员" {
		t.Fatal("导出缺少真实处理人审计")
	}
}

func TestCompetitionScoresBelongToCurrentJudgeAndRejectStaleReview(t *testing.T) {
	s := editorialServiceFixture()
	a := identity.Actor{AdminID: "judge-test"}
	s.admins["second"] = &identity.Admin{ID: "second", Role: "reviewer", Status: identity.StatusActive, DisplayName: "第二评委"}
	created, err := s.SubmitActivityWork("owner-test", "activity", ActivitySubmissionInput{WorkID: "work-test", Note: "创作说明"})
	if err != nil {
		t.Fatal(err)
	}
	approved, err := s.ReviewActivitySubmission(a, created.ID, ActivitySubmissionReviewInput{Status: "approved", Note: "审核通过", ExpectedUpdatedAt: &created.UpdatedAt})
	if err != nil {
		t.Fatal(err)
	}
	zero, err := s.ScoreActivitySubmission(a, created.ID, ActivityScoreInput{Score: 0, ExpectedUpdatedAt: &approved.UpdatedAt})
	if err != nil || zero.JudgeCount != 1 || zero.AverageScore != 0 {
		t.Fatalf("合法零分未保留：%v", err)
	}
	_, err = s.ReviewActivitySubmission(a, created.ID, ActivitySubmissionReviewInput{Status: "rejected", Note: "过期审核", ExpectedUpdatedAt: &approved.UpdatedAt})
	editorialAssertStatus(t, err, http.StatusConflict)
	_, err = s.ScoreActivitySubmission(a, created.ID, ActivityScoreInput{Score: 80, ExpectedUpdatedAt: &approved.UpdatedAt})
	editorialAssertStatus(t, err, http.StatusConflict)
	second, err := s.ScoreActivitySubmission(identity.Actor{AdminID: "second", UserID: "judge-test", DisplayName: "伪造评委"}, created.ID, ActivityScoreInput{Score: 100, ExpectedUpdatedAt: &zero.UpdatedAt})
	if err != nil || second.JudgeCount != 2 || second.AverageScore != 50 || second.Scores[0].Score != 0 || second.Scores[1].JudgeName != "第二评委" {
		t.Fatalf("独立评分归属不正确：%v", err)
	}
	s.admins[a.AdminID].DisplayName = "更新后的评委名"
	updated, err := s.ScoreActivitySubmission(a, created.ID, ActivityScoreInput{Score: 20, ExpectedUpdatedAt: &second.UpdatedAt})
	if err != nil || updated.JudgeCount != 2 || updated.AverageScore != 60 || updated.Scores[1].Score != 100 || updated.Scores[0].JudgeName != "更新后的评委名" {
		t.Fatalf("重复评分覆盖了其他评委：%v", err)
	}
	s.activitySubmissions[created.ID].UserID = "another-owner"
	_, err = s.ScoreActivitySubmission(a, created.ID, ActivityScoreInput{Score: 90})
	editorialAssertStatus(t, err, http.StatusConflict)
}

func TestFeedbackHistoryExportAndReopenAudit(t *testing.T) {
	s := editorialServiceFixture()
	actor := identity.Actor{AdminID: "judge-test", DisplayName: "旧身份"}
	s.feedbacks["feedback"] = &cms.Feedback{ID: "feedback", UserID: "owner-test", Status: "resolved", Content: "=不执行公式", Reply: "旧版首次回复", UpdatedAt: time.Now().UTC()}
	replied, err := s.ReplyFeedback(actor, "feedback", FeedbackReplyInput{Reply: "本次回复"})
	if err != nil || len(replied.Replies) != 2 || replied.Replies[0].Body != "旧版首次回复" || replied.Replies[1].ActorName != "当前管理员" {
		t.Fatalf("回复历史丢失：%v", err)
	}
	before := copyValue(*replied)
	_, err = s.ReplyFeedback(actor, "feedback", FeedbackReplyInput{Reply: strings.Repeat("星", 2001)})
	editorialAssertStatus(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(before, *s.feedbacks["feedback"]) {
		t.Fatal("无效回复修改记录")
	}
	_, err = s.UpdateFeedbackStatus(actor, "feedback", "processing")
	if err != nil || len(s.feedbacks["feedback"].Replies) != 2 || s.audits[0].Action != "admin.feedback.status" {
		t.Fatalf("重开反馈丢失历史或审计：%v", err)
	}
	audits, notices := len(s.audits), len(s.notifications)
	_, err = s.UpdateFeedbackStatus(actor, "feedback", "processing")
	if err != nil || len(s.audits) != audits || len(s.notifications) != notices {
		t.Fatal("同状态重放产生重复通知")
	}
	body, _, err := s.AdminExportCSV(actor, "feedback")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil || rows[1][5] != "'=不执行公式" || rows[1][7] != "旧版首次回复" || rows[1][8] != "2" || !strings.Contains(rows[1][9], "本次回复") {
		t.Fatalf("反馈导出混淆首次与最近回复：%v", err)
	}
}

func TestFeedbackLegacyReplyAppearsInLatestCSVWithoutChangingHistory(t *testing.T) {
	s := editorialServiceFixture()
	s.feedbacks["legacy"] = &cms.Feedback{ID: "legacy", Reply: "仅有的旧版回复", Status: "resolved"}
	body, _, err := s.AdminExportCSV(identity.Actor{AdminID: "judge-test"}, "feedback")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][7] != "仅有的旧版回复" || rows[1][9] != "仅有的旧版回复" {
		t.Fatal("旧版最近回复被导出为空")
	}
	if len(s.feedbacks["legacy"].Replies) != 0 {
		t.Fatal("只读导出改写了旧版回复历史")
	}
}

func TestArticleTwelveTagsSurviveSaveAndResponseCopy(t *testing.T) {
	s := editorialServiceFixture()
	actor := identity.Actor{AdminID: "judge-test"}
	tags := make([]string, 12)
	for index := range tags {
		tags[index] = fmt.Sprintf("主题-%02d", index)
	}
	input := cms.Article{Title: "十二标签文章", Tags: tags, Status: "draft"}
	result, err := s.UpsertArticle(actor, input)
	if err != nil || !reflect.DeepEqual(result.Tags, tags) {
		t.Fatalf("已接受的后四个标签被丢弃：%v", err)
	}
	result.Tags[0] = "调用方修改"
	if !reflect.DeepEqual(s.articles[result.ID].Tags, tags) {
		t.Fatal("响应标签与保存记录共享可变切片")
	}
	before := copyValue(*s.articles[result.ID])
	input.ID, input.Tags = result.ID, append(append([]string(nil), tags...), "超限主题")
	_, err = s.UpsertArticle(actor, input)
	editorialAssertStatus(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(before, *s.articles[result.ID]) {
		t.Fatal("超限标签请求产生部分修改")
	}
}

func TestSeriesRejectsExcessTagsAndDescriptionWithoutPartialChange(t *testing.T) {
	s := editorialServiceFixture()
	actor := identity.Actor{AdminID: "judge-test"}
	s.series = map[string]*content.Series{"series-test": {ID: "series-test", Title: "原系列", Description: "原说明", Tags: []string{"原主题"}, Status: "draft"}}
	title := "不可部分写入的名称"
	tooLong := strings.Repeat("星", 301)
	tags := make([]string, 9)
	for index := range tags {
		tags[index] = fmt.Sprintf("系列主题-%d", index)
	}
	before := copyValue(*s.series["series-test"])
	for _, request := range []AdminSeriesPatch{{Title: &title, Description: &tooLong}, {Title: &title, Tags: &tags}} {
		_, err := s.AdminPatchSeries(actor, "series-test", request)
		editorialAssertStatus(t, err, http.StatusBadRequest)
		if !reflect.DeepEqual(before, *s.series["series-test"]) {
			t.Fatal("超限系列内容产生部分修改")
		}
	}
	tags = tags[:8]
	result, err := s.AdminPatchSeries(actor, "series-test", AdminSeriesPatch{Tags: &tags})
	if err != nil || !reflect.DeepEqual(result.Tags, tags) {
		t.Fatalf("有效系列标签没有完整保存：%v", err)
	}
}

func TestFeedbackArchiveOwnershipContentsAndReadErrors(t *testing.T) {
	s := editorialServiceFixture()
	actor := identity.Actor{AdminID: "judge-test"}
	file := filepath.Join(t.TempDir(), "attachment.txt")
	if err := os.WriteFile(file, []byte("owned attachment"), 0600); err != nil {
		t.Fatal(err)
	}
	s.assets["owned"] = &media.Asset{ID: "owned", OwnerID: "owner-test", URL: "/owned", Status: "ready", StorageKey: file, Name: "attachment.txt", Size: 16}
	s.assets["other"] = &media.Asset{ID: "other", OwnerID: "different-user", URL: "/other", Status: "ready", StorageKey: file, Name: "private.txt", Size: 16}
	s.feedbacks["feedback"] = &cms.Feedback{ID: "feedback", UserID: "owner-test", UserName: "=测试", Status: "resolved", Content: "反馈说明", Images: []string{"/owned", "/other"}, Replies: []cms.FeedbackReply{{Body: "处理回复", ActorName: "处理人"}}}
	archive, err := s.ExportFeedbackArchive(actor, "resolved")
	if err != nil || archive.FeedbackCount != 1 || archive.AttachmentCount != 1 {
		t.Fatalf("归档附件归属错误：%v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive.Body), int64(len(archive.Body)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{}
	for _, entry := range zr.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[entry.Name] = string(body)
	}
	if len(entries) != 3 || !strings.Contains(entries["feedback-feedback/feedback.txt"], "处理回复") || !strings.Contains(entries["feedback-index.csv"], "'=测试") || entries["feedback-feedback/attachments/01-attachment.txt"] != "owned attachment" {
		t.Fatalf("归档内容不完整：%v", entries)
	}
	audits := len(s.audits)
	s.assets["owned"].StorageKey = filepath.Join(t.TempDir(), "missing")
	_, err = s.ExportFeedbackArchive(actor, "all")
	editorialAssertStatus(t, err, http.StatusInternalServerError)
	if len(s.audits) != audits {
		t.Fatal("附件读取失败仍记录成功归档")
	}
	s.assets["owned"].StorageKey, s.assets["owned"].Size = file, 17
	_, err = s.ExportFeedbackArchive(actor, "all")
	editorialAssertStatus(t, err, http.StatusInternalServerError)
}

func TestSignupCapacityAndReplay(t *testing.T) {
	s := editorialServiceFixture()
	s.users["other"] = &identity.User{ID: "other", Status: identity.StatusActive}
	input := ActivitySignupInput{Name: "测试报名人", Phone: "1" + strings.Repeat("0", 10)}
	var group sync.WaitGroup
	for _, user := range []string{"owner-test", "other"} {
		group.Add(1)
		go func(userID string) {
			defer group.Done()
			if _, err := s.SignupActivity(userID, "activity", input); err != nil {
				t.Error(err)
			}
		}(user)
	}
	group.Wait()
	statuses := map[string]int{}
	for _, signup := range s.signups {
		statuses[signup.Status]++
	}
	if statuses["pending"] != 1 || statuses["waitlisted"] != 1 || s.activities["activity"].SignupCount != 1 {
		t.Fatal("超额报名未候补")
	}
	s.activities["activity"].EndAt = time.Now().Add(-time.Minute)
	if _, err := s.SignupActivity("owner-test", "activity", input); err != nil || len(s.signups) != 2 {
		t.Fatal("截止后重放未返回原报名")
	}
	if len(s.MyActivitySignups("owner-test")) != 1 || len(s.MyActivitySignups("unknown")) != 0 {
		t.Fatal("报名记录归属错误")
	}
}

func TestCompetitionReplayPreservesScoreAndCreatorNote(t *testing.T) {
	s := editorialServiceFixture()
	empty := ""
	first, err := s.SubmitActivityWork("owner-test", "activity", ActivitySubmissionInput{WorkID: "work-test", Note: "创作说明", ExpectedUpdatedAt: &empty})
	if err != nil {
		t.Fatal(err)
	}
	actor := identity.Actor{AdminID: "judge-test"}
	if _, err := s.ReviewActivitySubmission(actor, first.ID, ActivitySubmissionReviewInput{Status: "approved", Note: "审核备注"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ScoreActivitySubmission(actor, first.ID, ActivityScoreInput{Score: 0}); err != nil {
		t.Fatal(err)
	}
	before := copyValue(*s.activitySubmissions[first.ID])
	replay, err := s.SubmitActivityWork("owner-test", "activity", ActivitySubmissionInput{WorkID: "work-test", Note: "创作说明", ExpectedUpdatedAt: &empty})
	if err != nil || !reflect.DeepEqual(before, *replay) || replay.JudgeCount != 1 || replay.Note != "创作说明" || replay.ReviewNote != "审核备注" {
		t.Fatal("重复投稿清除评分或审核覆盖作者说明")
	}
	expected := before.UpdatedAt.Format(time.RFC3339Nano)
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, note := range []string{"新说明一", "新说明二"} {
		group.Add(1)
		go func(note string) {
			defer group.Done()
			_, err := s.SubmitActivityWork("owner-test", "activity", ActivitySubmissionInput{WorkID: "work-test", Note: note, ExpectedUpdatedAt: &expected})
			results <- err
		}(note)
	}
	group.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else {
			var appErr *apperr.Error
			if errors.As(err, &appErr) && appErr.Status == http.StatusConflict {
				conflict++
			} else {
				t.Error(err)
			}
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("并发投稿未检查原更新时间")
	}
}

func TestCompetitionInputOwnershipAndLeaderboardVisibility(t *testing.T) {
	s := editorialServiceFixture()
	addCatalogWork(s, "other-work")
	for _, input := range []ActivitySubmissionInput{{WorkID: "work-test", PublicationID: "missing"}, {WorkID: "other-work", PublicationID: "work-test"}, {WorkID: "work-test", Note: strings.Repeat("星", 301)}} {
		if _, err := s.SubmitActivityWork("owner-test", "activity", input); err == nil {
			t.Fatal("非法作品或说明未拒绝")
		}
	}
	if len(s.activitySubmissions) != 0 {
		t.Fatal("失败创建投稿")
	}
	s.activitySubmissions["approved"] = &cms.ActivitySubmission{ID: "approved", ActivityID: "activity", UserID: "owner-test", WorkID: "work-test", PublicationID: "work-test", Status: "approved", JudgeCount: 1, AverageScore: 0}
	view, _ := s.ActivityCompetition("activity", "owner-test")
	if len(view.Leaderboard) != 1 || view.Leaderboard[0].AverageScore != 0 {
		t.Fatal("零分记录被误当未评分")
	}
	s.publications["work-test"].Status = "removed"
	view, _ = s.ActivityCompetition("activity", "")
	if len(view.Leaderboard) != 0 || view.Submission != nil {
		t.Fatal("排行榜暴露下架作品或私人投稿")
	}
}
