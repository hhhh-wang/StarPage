package app

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

var articleHTMLPolicy = func() *bluemonday.Policy {
	policy := bluemonday.UGCPolicy()
	policy.AllowElements("video", "source", "figure", "figcaption")
	mediaURL := regexp.MustCompile(`^(?:https?://[^\\\x00-\x20]+|/(?:[^/\\\x00-\x20][^\\\x00-\x20]*)?)$`)
	// UGCPolicy validates src URLs, but does not validate video poster URLs.
	policy.AllowAttrs("src", "poster").Matching(mediaURL).OnElements("video")
	policy.AllowAttrs("src").Matching(mediaURL).OnElements("source")
	policy.AllowAttrs("controls", "playsinline").OnElements("video")
	policy.AllowAttrs("preload").Matching(regexp.MustCompile(`^(none|metadata|auto)$`)).OnElements("video")
	policy.AllowAttrs("type").Matching(regexp.MustCompile(`^video/(mp4|webm|ogg)$`)).OnElements("source")
	policy.RequireNoFollowOnLinks(true)
	return policy
}()
var articleTextPolicy = bluemonday.StrictPolicy()

type HomePage struct {
	HeroTitle      string            `json:"heroTitle"`
	HeroSubtitle   string            `json:"heroSubtitle"`
	HeroImageURL   string            `json:"heroImageUrl"`
	FeaturedWorks  []PublicationCard `json:"featuredWorks"`
	Banners        []cms.Banner      `json:"banners"`
	LatestArticles []cms.Article     `json:"latestArticles"`
	Activities     []cms.Activity    `json:"activities"`
	Plans          []billing.Plan    `json:"plans"`
	Stats          map[string]int64  `json:"stats"`
	Topics         []TopicCount      `json:"topics"`
}

type ArticleList struct {
	Items    []cms.Article `json:"items"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
}

type ConsultationInput = education.ConsultationInput

func (s *Service) HomePage() *HomePage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	publications := s.listPublicationsLocked("", PublicationFilter{Sort: "hot", Page: 1, PageSize: 6})
	banners := make([]cms.Banner, 0)
	for _, banner := range s.banners {
		if banner.Enabled {
			banners = append(banners, copyValue(*banner))
		}
	}
	sort.SliceStable(banners, func(i, j int) bool { return banners[i].Sort < banners[j].Sort })
	articles := make([]cms.Article, 0)
	for _, article := range s.articles {
		if article.Status == "published" {
			item := copyValue(*article)
			item.Content = ""
			articles = append(articles, item)
		}
	}
	sort.SliceStable(articles, func(i, j int) bool { return articles[i].PublishedAt.After(articles[j].PublishedAt) })
	if len(articles) > 3 {
		articles = articles[:3]
	}
	activities := make([]cms.Activity, 0)
	for _, activity := range s.activities {
		if activity.Featured && activity.Status == "published" {
			activities = append(activities, copyValue(*activity))
		}
	}
	sort.SliceStable(activities, func(i, j int) bool { return activities[i].StartAt.Before(activities[j].StartAt) })
	if len(activities) > 3 {
		activities = activities[:3]
	}
	plans := make([]billing.Plan, 0)
	for _, plan := range s.plans {
		if plan.Enabled {
			plans = append(plans, copyValue(*plan))
		}
	}
	sort.SliceStable(plans, func(i, j int) bool { return plans[i].Level < plans[j].Level })
	heroImage := ""
	if len(publications.Items) > 0 {
		heroImage = publications.Items[0].CoverURL
	}
	stats := map[string]int64{
		"works":    int64(publications.Total),
		"creators": 0,
		"chapters": 0,
		"courses":  0,
	}
	creators := map[string]bool{}
	for _, publication := range s.latestPublicationsLocked() {
		if s.publicationVisibleLocked(publication) {
			creators[publication.AuthorID] = true
			stats["chapters"] += int64(len(publication.Pages))
		}
	}
	stats["creators"] = int64(len(creators))
	for _, course := range s.courses {
		if course.Status == "published" && course.SchoolID == "" {
			stats["courses"]++
		}
	}
	return &HomePage{
		HeroTitle:      "让每一个孩子，把自己的故事变成一本会发光的书",
		HeroSubtitle:   "从灵感、角色、分镜到画布、配音与发布，用一套温柔而完整的 AI 创作工具，把想象变成可以翻阅的作品。",
		HeroImageURL:   heroImage,
		FeaturedWorks:  publications.Items,
		Banners:        banners,
		LatestArticles: articles,
		Activities:     activities,
		Plans:          plans,
		Stats:          stats,
		Topics:         publications.Topics,
	}
}

func (s *Service) Articles(articleType, query string, page, pageSize int) *ArticleList {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 9
	}
	query = strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]cms.Article, 0)
	for _, article := range s.articles {
		if article.Status != "published" {
			continue
		}
		if articleType != "" && articleType != "all" && article.Type != articleType {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(article.Title+" "+article.Summary+" "+strings.Join(article.Tags, " ")), query) {
			continue
		}
		item := copyValue(*article)
		item.Content = ""
		item.Summary = articleTextPolicy.Sanitize(item.Summary)
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].PublishedAt.Equal(items[j].PublishedAt) {
			return items[i].PublishedAt.After(items[j].PublishedAt)
		}
		return items[i].ID < items[j].ID
	})
	total := len(items)
	last := 1
	if total > 0 {
		last = (total-1)/pageSize + 1
	}
	if page > last {
		page = last
	}
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return &ArticleList{Items: items[start:end], Total: total, Page: page, PageSize: pageSize}
}

func (s *Service) Article(slug string) (*cms.Article, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, article := range s.articles {
		if article.Status == "published" && (article.Slug == slug || article.ID == slug) {
			result := copyValue(*article)
			result.Content = articleHTMLPolicy.Sanitize(result.Content)
			result.Summary = articleTextPolicy.Sanitize(result.Summary)
			return &result, nil
		}
	}
	return nil, apperr.NotFound("文章不存在")
}

func (s *Service) Activities() []cms.Activity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Activity, 0)
	for _, activity := range s.activities {
		if activity.Status == "published" {
			result = append(result, copyValue(*activity))
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if !result[i].StartAt.Equal(result[j].StartAt) {
			return result[i].StartAt.Before(result[j].StartAt)
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func (s *Service) Activity(id string) (*cms.Activity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	activity := s.activities[id]
	if activity == nil || activity.Status != "published" {
		return nil, apperr.NotFound("活动不存在")
	}
	result := copyValue(*activity)
	return &result, nil
}

func (s *Service) FAQs() []cms.FAQ {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.FAQ, 0)
	for _, faq := range s.faqs {
		result = append(result, copyValue(*faq))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Sort < result[j].Sort })
	return result
}

func (s *Service) Notices() []cms.Notice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Notice, 0)
	for _, notice := range s.notices {
		result = append(result, copyValue(*notice))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) CreateConsultation(input ConsultationInput) (*education.Consultation, error) {
	input, err := education.NormalizeConsultation(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if input.RequestKey != "" {
		for _, existing := range s.consultations {
			if existing.RequestKey != input.RequestKey {
				continue
			}
			if existing.School != input.School || existing.Contact != input.Contact || existing.Phone != input.Phone || existing.Needs != input.Needs {
				return nil, apperr.Conflict("同一次咨询请求不能更改内容，请使用新的请求标识")
			}
			result := copyValue(*existing)
			return &result, nil
		}
	}
	consultation := &education.Consultation{
		ID:         idgen.New("edu"),
		RequestKey: input.RequestKey,
		School:     strings.TrimSpace(input.School),
		Contact:    strings.TrimSpace(input.Contact),
		Phone:      strings.TrimSpace(input.Phone),
		Needs:      strings.TrimSpace(input.Needs),
		Status:     "new",
		CreatedAt:  time.Now().UTC(),
	}
	s.consultations[consultation.ID] = consultation
	result := copyValue(*consultation)
	return &result, nil
}

func (s *Service) KidsHome() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	works := make([]PublicationCard, 0)
	for _, publication := range s.latestPublicationsLocked() {
		text := publication.Title + " " + publication.Summary
		for _, page := range publication.Pages {
			text += " " + page.Narration
			for _, object := range page.Objects {
				if object.Type == "text" {
					if value, ok := object.Props["text"].(string); ok {
						text += " " + value
					}
				}
			}
		}
		risk, _ := assessRiskForUser(&identity.User{KidMode: true}, text)
		if containsAny(publication.Tags, "儿童", "亲子", "成长") && risk == "low" {
			works = append(works, PublicationCard{PublicationSummary: publicationSummary(publication)})
		}
	}
	sort.SliceStable(works, func(i, j int) bool { return newerPublication(works[i], works[j]) })
	if len(works) > 6 {
		works = works[:6]
	}
	courses := make([]education.Course, 0)
	for _, course := range s.courses {
		if course.Status == "published" && course.SchoolID == "" {
			courses = append(courses, education.PublishedCourse(*course, false))
		}
	}
	sort.SliceStable(courses, func(i, j int) bool {
		if !courses[i].CreatedAt.Equal(courses[j].CreatedAt) {
			return courses[i].CreatedAt.After(courses[j].CreatedAt)
		}
		return courses[i].ID < courses[j].ID
	})
	if len(courses) > 4 {
		courses = courses[:4]
	}
	tools := []map[string]string{}
	for _, key := range []string{"chat", "text-to-image", "image-to-image", "tts"} {
		if tool, ok := s.tools[key]; ok && tool.Enabled {
			tools = append(tools, map[string]string{"key": tool.Key, "name": tool.Name, "description": tool.Description})
		}
	}
	return map[string]any{
		"greeting": "今天想创造什么？",
		"works":    works,
		"courses":  courses,
		"tools":    tools,
		"policy": map[string]any{
			"mode":          "strict",
			"moderation":    "所有提示词与生成内容进入儿童安全审核",
			"dataMinimize":  true,
			"guardianGate":  true,
			"publishPolicy": "公开作品需家长或教师授权",
		},
	}
}

func (s *Service) AdminArticles(actor identity.Actor) []cms.Article {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Article, 0, len(s.articles))
	for _, article := range s.articles {
		item := copyValue(*article)
		item.Content = articleHTMLPolicy.Sanitize(item.Content)
		item.Summary = articleTextPolicy.Sanitize(item.Summary)
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

func (s *Service) UpsertArticle(actor identity.Actor, input cms.Article) (*cms.Article, error) {
	return s.SaveArticle(actor, cms.ArticleInput{Article: input})
}
func (s *Service) SaveArticle(actor identity.Actor, request cms.ArticleInput) (*cms.Article, error) {
	input := request.Article
	if err := cms.ValidateArticle(input); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "cms.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if strings.TrimSpace(input.Title) == "" {
		return nil, apperr.BadRequest("文章标题不能为空")
	}
	status := strings.ToLower(strings.TrimSpace(firstNonEmpty(input.Status, "draft")))
	switch status {
	case "draft", "review", "published", "scheduled", "rejected":
	default:
		return nil, apperr.BadRequest("文章状态需为 draft、review、published、scheduled 或 rejected")
	}
	if status == "published" || status == "scheduled" {
		if !identity.HasAdminPermission(actor.Role, "cms.review") && !identity.HasAdminPermission(actor.Role, "cms.publish") {
			return nil, apperr.Forbidden("独立审核已启用，请保存为 review 后由审核员发布")
		}
	}
	if status == "rejected" && !identity.HasAdminPermission(actor.Role, "cms.review") {
		return nil, apperr.Forbidden("驳回状态只能由审核员设置")
	}
	if status == "scheduled" && (input.ScheduledAt == nil || !input.ScheduledAt.After(time.Now().UTC())) {
		return nil, apperr.BadRequest("定时发布需要填写未来时间")
	}
	now := time.Now().UTC()
	var article *cms.Article
	if input.ID != "" {
		article = s.articles[input.ID]
		if article == nil {
			return nil, apperr.NotFound("文章不存在")
		}
		if request.ExpectedUpdatedAt != nil && !timestamp.Matches(*request.ExpectedUpdatedAt, article.UpdatedAt) {
			return nil, apperr.Conflict("文章已变化，请重新读取后核对")
		}
	}
	if article == nil {
		article = &cms.Article{
			ID: idgen.New("art"), CreatedAt: now,
			AuthorID: actor.AdminID, AuthorName: firstNonEmpty(actor.DisplayName, actor.AdminID),
		}
	}
	slug := firstNonEmpty(strings.TrimSpace(input.Slug), strings.ToLower(strings.ReplaceAll(article.ID, "_", "-")))
	for _, other := range s.articles {
		if other.ID != article.ID && strings.EqualFold(other.Slug, slug) {
			return nil, apperr.Conflict("文章短链接已存在")
		}
	}
	previousTime := article.UpdatedAt
	copy := copyValue(*article)
	article = &copy
	article.Title = strings.TrimSpace(input.Title)
	article.Type = firstNonEmpty(input.Type, cms.ArticleBlog)
	article.Slug = slug
	article.Summary = strings.TrimSpace(articleTextPolicy.Sanitize(input.Summary))
	article.Content = articleHTMLPolicy.Sanitize(input.Content)
	article.CoverURL = strings.TrimSpace(input.CoverURL)
	article.Tags = cms.NormalizeArticleTags(input.Tags)
	article.SEOKeywords = strings.TrimSpace(input.SEOKeywords)
	article.Status = status
	article.UpdatedAt = timestamp.Next(previousTime, now)
	// 定时发布：scheduled + 未来时间进入待发布，到点由调度循环转为 published。
	if input.ScheduledAt != nil && (article.Status == "review" || article.Status == "scheduled" || article.Status == "published") {
		scheduledAt := input.ScheduledAt.UTC()
		if article.Status == "published" && scheduledAt.After(now) {
			article.Status = "scheduled"
		}
		if scheduledAt.After(now) {
			article.ScheduledAt = &scheduledAt
		} else {
			article.ScheduledAt = nil
		}
	} else {
		article.ScheduledAt = nil
	}
	if article.Status == "review" {
		article.SubmittedAt = &now
		article.ReviewedAt = nil
		article.ReviewedBy = ""
		article.ReviewNote = ""
	}
	if article.Status == "published" && article.PublishedAt.IsZero() {
		article.PublishedAt = now
	}
	s.articles[article.ID] = article
	s.auditLocked(actor, "admin.cms.article.save", "article", article.ID, "保存文章《"+article.Title+"》")
	s.markDirtyLocked()
	result := copyValue(*article)
	return &result, nil
}

type ArticleReviewInput struct {
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
	Action            string     `json:"action"`
	Note              string     `json:"note"`
}

func (s *Service) ReviewArticle(actor identity.Actor, articleID string, input ArticleReviewInput) (*cms.Article, error) {
	action := strings.ToLower(strings.TrimSpace(input.Action))
	if action != "approve" && action != "reject" {
		return nil, apperr.BadRequest("审核动作需为 approve 或 reject")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "cms.review")
	if permissionErr != nil {
		return nil, permissionErr
	}
	note, err := identity.AdministrationReason(input.Note)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	article := s.articles[articleID]
	if article == nil {
		return nil, apperr.NotFound("文章不存在")
	}
	if article.Status != "review" {
		return nil, apperr.Conflict("只有待审核文章可以审核")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, article.UpdatedAt) {
		return nil, apperr.Conflict("文章正文已更新，请重新预览后审核")
	}
	now := time.Now().UTC()
	beforeStatus := article.Status
	if action == "approve" {
		if article.ScheduledAt != nil && article.ScheduledAt.After(now) {
			article.Status = "scheduled"
		} else {
			article.Status = "published"
			article.PublishedAt = now
			article.ScheduledAt = nil
		}
	} else {
		article.Status = "rejected"
		article.ScheduledAt = nil
	}
	article.ReviewedAt = &now
	article.ReviewedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	article.ReviewNote = note
	article.UpdatedAt = cms.NextSubmissionTime(article.UpdatedAt, now)
	s.auditChangeLocked(actor, "admin.cms.article.review", "article", article.ID, "审核文章《"+article.Title+"》",
		map[string]any{"status": beforeStatus},
		map[string]any{"status": article.Status, "note": article.ReviewNote})
	s.markDirtyLocked()
	result := copyValue(*article)
	return &result, nil
}

func (s *Service) AdminActivities(actor identity.Actor) []cms.Activity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Activity, 0, len(s.activities))
	for _, activity := range s.activities {
		result = append(result, copyValue(*activity))
	}
	sort.SliceStable(result, func(i, j int) bool {
		if !result[i].StartAt.Equal(result[j].StartAt) {
			return result[i].StartAt.Before(result[j].StartAt)
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func (s *Service) AdminBanners(actor identity.Actor) []cms.Banner {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Banner, 0, len(s.banners))
	for _, banner := range s.banners {
		result = append(result, copyValue(*banner))
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Placement != result[j].Placement {
			return result[i].Placement < result[j].Placement
		}
		return result[i].Sort < result[j].Sort
	})
	return result
}

// UpsertBanner keeps placement values within the slots the public home page
// actually renders, so an operator cannot publish an invisible banner.
func (s *Service) UpsertBanner(actor identity.Actor, input cms.Banner) (*cms.Banner, error) {
	title := strings.TrimSpace(input.Title)
	placement := strings.TrimSpace(input.Placement)
	if title == "" || len([]rune(title)) > 60 {
		return nil, apperr.BadRequest("请填写 1-60 个字符的 Banner 标题")
	}
	if placement != "home-hero" && placement != "home-secondary" {
		return nil, apperr.BadRequest("Banner 位置需为 home-hero 或 home-secondary")
	}
	if !cms.LocalLink(strings.TrimSpace(input.Link)) {
		return nil, apperr.BadRequest("Banner 链接必须是站内路径")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	if !cms.MediaURL(input.ImageURL) || input.Sort < 0 || input.Sort > 9999 || len([]rune(input.Subtitle)) > 120 {
		return nil, apperr.BadRequest("运营位地址、排序或副标题无效")
	}
	banner := s.banners[input.ID]
	if input.ID != "" && banner == nil {
		return nil, apperr.NotFound("运营位不存在")
	}
	action := "admin.cms.banner.update"
	if banner == nil {
		banner = &cms.Banner{ID: idgen.New("ban")}
		action = "admin.cms.banner.create"
	}
	banner.Title = title
	banner.Subtitle = truncateRunes(strings.TrimSpace(input.Subtitle), 120)
	banner.ImageURL = strings.TrimSpace(input.ImageURL)
	banner.Link = strings.TrimSpace(input.Link)
	banner.Placement = placement
	banner.Sort = input.Sort
	banner.Enabled = input.Enabled
	s.banners[banner.ID] = banner
	s.auditLocked(actor, action, "banner", banner.ID, "保存 Banner《"+banner.Title+"》")
	result := copyValue(*banner)
	return &result, nil
}

func (s *Service) PublicTopics() []cms.Topic {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Topic, 0)
	publications := s.latestPublicationsLocked()
	for _, topic := range s.topics {
		if !topic.Enabled {
			continue
		}
		item := copyValue(*topic)
		valid := make([]string, 0, len(item.WorkIDs))
		seen := map[string]bool{}
		for _, workID := range item.WorkIDs {
			if publications[workID] != nil && !seen[workID] {
				valid = append(valid, workID)
				seen[workID] = true
			}
		}
		item.WorkIDs = valid
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Sort != result[j].Sort {
			return result[i].Sort < result[j].Sort
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result
}

func (s *Service) PublicTopic(topicID string) (*cms.Topic, []PublicationCard, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	topic := s.topics[topicID]
	if topic == nil || !topic.Enabled {
		return nil, nil, apperr.NotFound("专题不存在或已下线")
	}
	item := copyValue(*topic)
	cards := make([]PublicationCard, 0)
	publications := s.latestPublicationsLocked()
	seen := map[string]bool{}
	for _, workID := range item.WorkIDs {
		publication := publications[workID]
		if publication == nil || seen[workID] {
			continue
		}
		seen[workID] = true
		cards = append(cards, PublicationCard{
			PublicationSummary: publicationSummary(publication),
		})
	}
	item.WorkIDs = []string{}
	for _, card := range cards {
		item.WorkIDs = append(item.WorkIDs, card.WorkID)
	}
	return &item, cards, nil
}

func (s *Service) AdminTopics(actor identity.Actor) []cms.Topic {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Topic, 0, len(s.topics))
	for _, topic := range s.topics {
		result = append(result, copyValue(*topic))
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Sort != result[j].Sort {
			return result[i].Sort < result[j].Sort
		}
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

func (s *Service) UpsertTopic(actor identity.Actor, topicID string, input cms.TopicInput) (*cms.Topic, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 60 {
		return nil, apperr.BadRequest("请填写 1-60 个字符的专题标题")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	if len(input.WorkIDs) > 100 || len([]rune(input.Description)) > 300 || !cms.MediaURL(input.CoverURL) || input.Sort < 0 || input.Sort > 9999 {
		return nil, apperr.BadRequest("专题内容、封面、排序或作品数超限")
	}
	now := time.Now().UTC()
	topic := s.topics[topicID]
	if topicID != "" && topic == nil {
		return nil, apperr.NotFound("专题不存在")
	}
	action := "admin.cms.topic.update"
	if topic == nil {
		topic = &cms.Topic{ID: idgen.New("tpc"), CreatedAt: now}
		action = "admin.cms.topic.create"
	}
	seen := make(map[string]bool, len(input.WorkIDs))
	workIDs := make([]string, 0, len(input.WorkIDs))
	for _, workID := range input.WorkIDs {
		workID = strings.TrimSpace(workID)
		if workID == "" || seen[workID] {
			continue
		}
		if work := s.works[workID]; work == nil || work.DeletedAt != nil {
			return nil, apperr.BadRequest("专题包含不存在或已删除的作品：" + workID)
		}
		seen[workID] = true
		workIDs = append(workIDs, workID)
	}
	if len(workIDs) == 0 {
		return nil, apperr.BadRequest("专题至少需要一部作品")
	}
	before := copyValue(*topic)
	topic.Title = title
	topic.Description = truncateRunes(strings.TrimSpace(input.Description), 300)
	topic.CoverURL = strings.TrimSpace(input.CoverURL)
	topic.WorkIDs = workIDs
	topic.Sort = input.Sort
	if input.Enabled != nil {
		topic.Enabled = *input.Enabled
	}
	topic.UpdatedAt = now
	s.topics[topic.ID] = topic
	s.auditChangeLocked(actor, action, "topic", topic.ID, "保存专题《"+topic.Title+"》",
		map[string]any{"title": before.Title, "workIds": before.WorkIDs, "enabled": before.Enabled},
		map[string]any{"title": topic.Title, "workIds": topic.WorkIDs, "enabled": topic.Enabled})
	result := copyValue(*topic)
	return &result, nil
}

func (s *Service) DeleteTopic(actor identity.Actor, topicID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return err
	}
	topic := s.topics[topicID]
	if topic == nil {
		return apperr.NotFound("专题不存在")
	}
	delete(s.topics, topicID)
	s.auditLocked(actor, "admin.cms.topic.delete", "topic", topicID, "删除专题《"+topic.Title+"》")
	return nil
}

func (s *Service) AdminNotices(actor identity.Actor) []cms.Notice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Notice, 0, len(s.notices))
	for _, notice := range s.notices {
		result = append(result, copyValue(*notice))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) UpsertNotice(actor identity.Actor, input cms.Notice) (*cms.Notice, error) {
	title := strings.TrimSpace(input.Title)
	body := strings.TrimSpace(input.Body)
	level := strings.TrimSpace(input.Level)
	if title == "" || len([]rune(title)) > 60 {
		return nil, apperr.BadRequest("请填写 1-60 个字符的公告标题")
	}
	if body == "" || len([]rune(body)) > 600 {
		return nil, apperr.BadRequest("请填写 1-600 个字符的公告内容")
	}
	if level == "" {
		level = "info"
	}
	if level != "info" && level != "warning" && level != "success" {
		return nil, apperr.BadRequest("公告级别需为 info、warning 或 success")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	if !cms.LocalLink(input.Link) {
		return nil, apperr.BadRequest("公告链接须为安全站内路径")
	}
	notice, err := legacyRecord(s.notices, input.ID, func(value *cms.Notice) string { return value.ID })
	if err != nil {
		return nil, err
	}
	if input.ID != "" && notice == nil {
		return nil, apperr.NotFound("公告不存在")
	}
	action := "admin.cms.notice.update"
	if notice == nil {
		notice = &cms.Notice{ID: idgen.New("ntc"), CreatedAt: time.Now().UTC()}
		action = "admin.cms.notice.create"
	}
	notice.Title = title
	notice.Body = body
	notice.Level = level
	notice.Link = strings.TrimSpace(input.Link)
	s.notices[notice.ID] = notice
	s.auditLocked(actor, action, "notice", notice.ID, "保存公告《"+notice.Title+"》")
	result := copyValue(*notice)
	return &result, nil
}

func (s *Service) AdminFAQs(actor identity.Actor) []cms.FAQ {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.FAQ, 0, len(s.faqs))
	for _, faq := range s.faqs {
		result = append(result, copyValue(*faq))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Sort < result[j].Sort })
	return result
}

func (s *Service) UpsertFAQ(actor identity.Actor, input cms.FAQ) (*cms.FAQ, error) {
	category := strings.TrimSpace(input.Category)
	question := strings.TrimSpace(input.Question)
	answer := strings.TrimSpace(input.Answer)
	if category == "" || len([]rune(category)) > 20 {
		return nil, apperr.BadRequest("请填写 1-20 个字符的分类")
	}
	if question == "" || len([]rune(question)) > 120 {
		return nil, apperr.BadRequest("请填写 1-120 个字符的问题")
	}
	if answer == "" || len([]rune(answer)) > 1200 {
		return nil, apperr.BadRequest("请填写 1-1200 个字符的答案")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	if input.Sort < 0 || input.Sort > 9999 {
		return nil, apperr.BadRequest("排序需为 0–9999")
	}
	faq := s.faqs[input.ID]
	if input.ID != "" && faq == nil {
		return nil, apperr.NotFound("FAQ 不存在")
	}
	action := "admin.cms.faq.update"
	if faq == nil {
		faq = &cms.FAQ{ID: idgen.New("faq")}
		action = "admin.cms.faq.create"
	}
	faq.Category = category
	faq.Question = question
	faq.Answer = answer
	faq.Sort = input.Sort
	s.faqs[faq.ID] = faq
	s.auditLocked(actor, action, "faq", faq.ID, "保存 FAQ《"+faq.Question+"》")
	result := copyValue(*faq)
	return &result, nil
}

func (s *Service) UpdateActivity(actor identity.Actor, input cms.Activity) (*cms.Activity, error) {
	if strings.TrimSpace(input.Title) == "" {
		return nil, apperr.BadRequest("活动标题不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "cms.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if !cms.MediaURL(input.CoverURL) || len([]rune(input.Summary)) > 1000 || len([]rune(input.Content)) > 100000 {
		return nil, apperr.BadRequest("活动封面或正文无效")
	}
	activity := s.activities[input.ID]
	if input.ID != "" && activity == nil {
		return nil, apperr.NotFound("活动不存在")
	}
	if activity == nil {
		activity = &cms.Activity{
			ID:      idgen.New("act"),
			Status:  "draft",
			StartAt: time.Now().UTC().AddDate(0, 1, 0),
			EndAt:   time.Now().UTC().AddDate(0, 2, 0),
		}
	}
	next, err := cms.PrepareActivity(*activity, input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	before := copyValue(*activity)
	*activity = next
	s.activities[activity.ID] = activity
	s.auditChangeLocked(actor, "admin.activity.save", "activity", activity.ID, "保存活动", map[string]any{"title": before.Title, "status": before.Status, "capacity": before.Capacity}, map[string]any{"title": next.Title, "status": next.Status, "capacity": next.Capacity})
	result := copyValue(*activity)
	return &result, nil
}

func containsAny(values []string, targets ...string) bool {
	for _, value := range values {
		for _, target := range targets {
			if strings.Contains(value, target) {
				return true
			}
		}
	}
	return false
}

func isPublished(work *content.Work) bool {
	return work != nil && work.Status == content.StatusPublished && work.DeletedAt == nil
}
