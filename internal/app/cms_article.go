package app

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func sanitizeAdminArticle(article *cms.Article) {
	article.Content = articleHTMLPolicy.Sanitize(article.Content)
	article.Summary = articleTextPolicy.Sanitize(article.Summary)
}

func adminArticleView(article *cms.Article) *cms.Article {
	view := copyValue(article.AdminView())
	sanitizeAdminArticle(&view)
	return &view
}

func (s *Service) AdminArticles(actor identity.Actor) []cms.Article {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.contentAdminActorLocked(actor, "cms.read"); err != nil {
		return nil
	}
	result := make([]cms.Article, 0, len(s.articles))
	for _, article := range s.articles {
		result = append(result, *adminArticleView(article))
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].UpdatedAt.Equal(result[j].UpdatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

func (s *Service) UpsertArticle(actor identity.Actor, input cms.Article) (*cms.Article, error) {
	request := cms.ArticleInput{Article: input}
	if input.ID != "" && !input.UpdatedAt.IsZero() {
		request.ExpectedUpdatedAt = &input.UpdatedAt
	}
	return s.SaveArticle(actor, request)
}

func canPublishArticle(actor identity.Actor) bool {
	return identity.HasAdminPermission(actor.Role, "cms.review") || identity.HasAdminPermission(actor.Role, "cms.publish")
}

func (s *Service) articleSlugTakenLocked(id, slug string) bool {
	for _, other := range s.articles {
		if other.ID == id {
			continue
		}
		if strings.EqualFold(other.Slug, slug) || strings.EqualFold(other.ID, slug) ||
			other.Live != nil && strings.EqualFold(other.Live.Slug, slug) {
			return true
		}
	}
	return false
}

func (s *Service) SaveArticle(actor identity.Actor, request cms.ArticleInput) (*cms.Article, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if request.WithdrawPublished {
		return s.withdrawArticleLocked(actor, request)
	}
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	input := request.Article
	if err := cms.ValidateArticle(input); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	status := strings.ToLower(strings.TrimSpace(firstNonEmpty(input.Status, "draft")))
	switch status {
	case "draft", "review":
	case "published", "scheduled":
		if !canPublishArticle(actor) {
			return nil, apperr.Forbidden("请提交审核后由其他审核员发布")
		}
	case "rejected":
		if !identity.HasAdminPermission(actor.Role, "cms.review") {
			return nil, apperr.Forbidden("驳回状态只能由审核员设置")
		}
		return nil, apperr.BadRequest("请在待审核文章的审核操作中填写驳回说明")
	default:
		return nil, apperr.BadRequest("文章状态无效")
	}

	now := time.Now().UTC()
	current := s.articles[input.ID]
	if input.ID != "" {
		if current == nil {
			return nil, apperr.NotFound("文章不存在")
		}
		if request.ExpectedUpdatedAt != nil && !timestamp.Matches(*request.ExpectedUpdatedAt, current.UpdatedAt) {
			return nil, apperr.Conflict("文章已变化，请重新读取后核对")
		}
	} else {
		input.ID = idgen.New("art")
	}
	next := cms.Article{
		ID: input.ID, Revision: 1, Status: status, CreatedAt: now,
		AuthorID: actor.AdminID, AuthorName: actor.DisplayName, RevisionEditorID: actor.AdminID,
		Title: strings.TrimSpace(input.Title), Type: firstNonEmpty(input.Type, cms.ArticleBlog),
		Slug:    firstNonEmpty(strings.TrimSpace(input.Slug), strings.ToLower(strings.ReplaceAll(input.ID, "_", "-"))),
		Summary: strings.TrimSpace(articleTextPolicy.Sanitize(input.Summary)),
		Content: articleHTMLPolicy.Sanitize(input.Content), CoverURL: strings.TrimSpace(input.CoverURL),
		Tags: cms.NormalizeArticleTags(input.Tags), SEOKeywords: strings.TrimSpace(input.SEOKeywords),
	}
	if s.articleSlugTakenLocked(next.ID, next.Slug) {
		return nil, apperr.Conflict("文章短链接已被稿件或线上版本占用")
	}
	if status != "draft" && input.ScheduledAt != nil && input.ScheduledAt.After(now) {
		scheduledAt := input.ScheduledAt.UTC()
		next.ScheduledAt = &scheduledAt
	}
	needsSchedule := status == "scheduled" || status == "review" && input.ScheduledAt != nil
	if needsSchedule && next.ScheduledAt == nil {
		return nil, apperr.BadRequest("定时发布需要填写未来时间")
	}
	unchanged := current != nil && current.SameContent(next)
	if current != nil {
		next.CreatedAt, next.UpdatedAt = current.CreatedAt, current.UpdatedAt
		next.AuthorID, next.AuthorName = current.AuthorID, current.AuthorName
		next.Live = current.Publication()
		if next.Live != nil {
			next.PublishedAt = next.Live.PublishedAt
		}
		next.Revision = current.CurrentRevision()
		if unchanged {
			next.RevisionEditorID = current.RevisionEditorID
			next.SubmittedBy = current.SubmittedBy
		} else {
			next.Revision++
		}
	}
	if status == "published" || status == "scheduled" {
		// 有发布权限也不能边改边批，送审中的稿件必须经过带说明的审核入口。
		if !unchanged || current.IsContributor(actor.AdminID) {
			return nil, apperr.Forbidden("作者、编辑人和送审人不能发布自己的稿件，请交由其他审核员处理")
		}
		if request.ExpectedUpdatedAt == nil {
			return nil, apperr.BadRequest("发布前请提供稿件更新时间")
		}
		if current.Status != "draft" && current.Status != "scheduled" {
			return nil, apperr.Conflict("请先保存为草稿，待审核文章请使用审核操作")
		}
		if current.Status == "scheduled" {
			next.SubmittedAt = current.SubmittedAt
			next.ReviewedAt, next.ReviewedBy, next.ReviewNote = current.ReviewedAt, current.ReviewedBy, current.ReviewNote
		} else {
			next.ReviewedAt, next.ReviewedBy = &now, firstNonEmpty(actor.DisplayName, actor.AdminID)
		}
		next.Approve(now)
	} else {
		if status == "review" {
			next.SubmittedAt, next.SubmittedBy = &now, actor.AdminID
		}
		next.UpdatedAt = timestamp.Next(next.UpdatedAt, now)
	}
	s.recordArticleLocked(actor, current, &next, "admin.cms.article.save", "保存文章")
	return adminArticleView(&next), nil
}

func (s *Service) withdrawArticleLocked(actor identity.Actor, request cms.ArticleInput) (*cms.Article, error) {
	actor, err := s.contentAdminActorLocked(actor, "cms.read")
	if err != nil {
		return nil, err
	}
	if !canPublishArticle(actor) {
		return nil, apperr.Forbidden("当前管理员无权撤下线上版本")
	}
	if request.ID == "" || request.ExpectedUpdatedAt == nil {
		return nil, apperr.BadRequest("撤下线上版本需要文章标识和稿件更新时间")
	}
	if !request.SameContent(cms.Article{}) || request.Status != "" || request.ScheduledAt != nil {
		return nil, apperr.BadRequest("撤下线上版本时不能同时编辑文章")
	}
	current := s.articles[request.ID]
	if current == nil {
		return nil, apperr.NotFound("文章不存在")
	}
	if !timestamp.Matches(*request.ExpectedUpdatedAt, current.UpdatedAt) || current.Publication() == nil {
		return nil, apperr.Conflict("线上版本已变化或已撤下，请重新读取后核对")
	}
	next := *current
	next.Withdraw(time.Now().UTC())
	s.recordArticleLocked(actor, current, &next, "admin.cms.article.withdraw", "撤下文章线上版本")
	return adminArticleView(&next), nil
}

type ArticleReviewInput struct {
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
	ExpectedRevision  *int       `json:"expectedRevision,omitempty"`
	Action            string     `json:"action"`
	Note              string     `json:"note"`
}

func (input *ArticleReviewInput) UnmarshalJSON(body []byte) error {
	type reviewInput ArticleReviewInput
	var decoded struct {
		reviewInput
		Revision json.RawMessage `json:"expectedRevision"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}
	// 省略版号可兼容旧客户端，显式 null 与 0 同样不满足正整数约束。
	if decoded.Revision != nil {
		var revision int
		if err := json.Unmarshal(decoded.Revision, &revision); err != nil {
			return err
		}
		decoded.ExpectedRevision = &revision
	}
	*input = ArticleReviewInput(decoded.reviewInput)
	return nil
}

func (s *Service) ReviewArticle(actor identity.Actor, articleID string, input ArticleReviewInput) (*cms.Article, error) {
	action := strings.ToLower(strings.TrimSpace(input.Action))
	if action != "approve" && action != "reject" {
		return nil, apperr.BadRequest("审核动作需为 approve 或 reject")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.review")
	if err != nil {
		return nil, err
	}
	note, err := identity.AdministrationReason(input.Note)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if input.ExpectedUpdatedAt == nil || input.ExpectedRevision != nil && *input.ExpectedRevision <= 0 {
		return nil, apperr.BadRequest("审核需要稿件更新时间，版号须为正整数")
	}
	current := s.articles[articleID]
	if current == nil {
		return nil, apperr.NotFound("文章不存在")
	}
	if current.Status != "review" && current.Status != "pending" {
		return nil, apperr.Conflict("只有待审核文章可以审核")
	}
	if !timestamp.Matches(*input.ExpectedUpdatedAt, current.UpdatedAt) ||
		input.ExpectedRevision != nil && *input.ExpectedRevision != current.CurrentRevision() {
		return nil, apperr.Conflict("稿件已更新，请重新预览后审核")
	}
	if current.IsContributor(actor.AdminID) {
		return nil, apperr.Forbidden("作者、编辑人和送审人不能审核自己的稿件")
	}
	now := time.Now().UTC()
	next := *current
	next.Revision = current.CurrentRevision()
	if action == "approve" {
		if s.articleSlugTakenLocked(current.ID, current.Slug) {
			return nil, apperr.Conflict("文章短链接已被稿件或线上版本占用")
		}
		next.Approve(now)
	} else {
		next.Status, next.ScheduledAt, next.ScheduledRevision = "rejected", nil, 0
		next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	}
	next.ReviewedAt = &now
	next.ReviewedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	next.ReviewNote = note
	s.recordArticleLocked(actor, current, &next, "admin.cms.article.review", "审核文章")
	return adminArticleView(&next), nil
}

func articleAuditState(article *cms.Article) map[string]any {
	if article == nil {
		return nil
	}
	state := map[string]any{"status": article.Status, "revision": article.CurrentRevision()}
	if live := article.Publication(); live != nil {
		state["liveRevision"] = live.Revision
	}
	if article.ScheduledAt != nil {
		state["scheduledAt"] = article.ScheduledAt
	}
	return state
}

func (s *Service) recordArticleLocked(actor identity.Actor, current, next *cms.Article, action, summary string) {
	after := articleAuditState(next)
	if action == "admin.cms.article.review" {
		after["note"] = next.ReviewNote
	}
	s.articles[next.ID] = next
	s.auditChangeLocked(actor, action, "article", next.ID, summary+"《"+next.Title+"》", articleAuditState(current), after)
	s.markDirtyLocked()
}
