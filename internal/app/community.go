package app

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type PublicationFilter struct {
	Type     string
	SeriesID string
	Query    string
	Topic    string
	Sort     string
	Page     int
	PageSize int
}

type ReadingProgress struct {
	UserID          string    `json:"userId"`
	PublicationID   string    `json:"publicationId"`
	PageID          string    `json:"pageId"`
	PageIndex       int       `json:"pageIndex"`
	TotalPages      int       `json:"totalPages"`
	ProgressPercent float64   `json:"progressPercent"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

func (s *Service) GetReadingProgress(userID, publicationID string) (*ReadingProgress, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if user := s.users[userID]; user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("请先登录")
	}
	progress := s.readingProgress[userID][publicationID]
	if progress == nil {
		return nil, apperr.NotFound("暂无阅读进度")
	}
	result := copyValue(*progress)
	return &result, nil
}

func (s *Service) SaveReadingProgress(userID, publicationID string, pageID string, pageIndex int) (*ReadingProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("请先登录")
	}
	publication := s.publications[publicationID]
	if publication == nil || publication.Status != content.StatusPublished {
		return nil, apperr.NotFound("公开作品不存在")
	}
	if len(publication.Pages) == 0 {
		return nil, apperr.BadRequest("作品没有可阅读页面")
	}
	if pageIndex < 0 {
		pageIndex = 0
	}
	if pageIndex >= len(publication.Pages) {
		pageIndex = len(publication.Pages) - 1
	}
	if strings.TrimSpace(pageID) == "" {
		pageID = publication.Pages[pageIndex].ID
	} else {
		found := false
		for index, page := range publication.Pages {
			if page.ID == pageID {
				pageIndex = index
				found = true
				break
			}
		}
		if !found {
			return nil, apperr.BadRequest("阅读页不属于该作品")
		}
	}
	if s.readingProgress == nil {
		s.readingProgress = map[string]map[string]*ReadingProgress{}
	}
	if s.readingProgress[userID] == nil {
		s.readingProgress[userID] = map[string]*ReadingProgress{}
	}
	progress := &ReadingProgress{
		UserID: userID, PublicationID: publicationID, PageID: pageID, PageIndex: pageIndex,
		TotalPages:      len(publication.Pages),
		ProgressPercent: math.Round(float64(pageIndex+1)/float64(len(publication.Pages))*1000) / 10,
		UpdatedAt:       time.Now().UTC(),
	}
	s.readingProgress[userID][publicationID] = progress
	s.recordUserEventLocked(userID, "read", publicationID)
	s.markDirtyLocked()
	result := copyValue(*progress)
	return &result, nil
}

type PublicationCard struct {
	editor.PublicationSummary
	Liked     bool `json:"liked"`
	Favorited bool `json:"favorited"`
}

type PublicationList struct {
	Items    []PublicationCard `json:"items"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
	Topics   []TopicCount      `json:"topics"`
	Series   []content.Series  `json:"series"`
}

type TopicCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type PublicationDetail struct {
	Publication        editor.Publication       `json:"publication"`
	Series             *content.Series          `json:"series,omitempty"`
	Liked              bool                     `json:"liked"`
	Favorited          bool                     `json:"favorited"`
	Comments           []community.Comment      `json:"comments"`
	AuthorWorks        int                      `json:"authorWorks"`
	AuthorOrganization *PublicOrganizationBadge `json:"authorOrganization,omitempty"`
}

type PublicOrganizationBadge struct {
	Name       string `json:"name"`
	BrandColor string `json:"brandColor"`
}

type ReportInput struct {
	PublicationID string   `json:"publicationId"`
	Reason        string   `json:"reason"`
	Detail        string   `json:"detail"`
	Evidence      []string `json:"evidence"`
}

type CommentInput struct {
	Content string `json:"content"`
}

func (s *Service) ListPublications(viewerID string, filter PublicationFilter) *PublicationList {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 || filter.PageSize > 60 {
		filter.PageSize = 12
	}
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	topic := strings.TrimSpace(filter.Topic)
	s.mu.RLock()
	defer s.mu.RUnlock()
	var searchIndex map[string]searchTokenSet
	if query != "" {
		searchIndex = s.publicationSearchIndexLocked()
	}
	cards := make([]PublicationCard, 0)
	topicCounts := map[string]int{}
	for _, publication := range s.publications {
		if publication.Status != content.StatusPublished {
			continue
		}
		if filter.Sort == "recommended" && viewerID != "" && publication.AuthorID == viewerID {
			continue
		}
		if filter.Sort == "recommended" && viewerID != "" && !s.favorites[publication.ID][viewerID].IsZero() {
			continue
		}
		work := s.works[publication.WorkID]
		if work == nil || work.DeletedAt != nil {
			continue
		}
		if filter.Type != "" && filter.Type != "all" && work.Type != filter.Type {
			continue
		}
		if filter.SeriesID != "" && publication.SeriesID != filter.SeriesID {
			continue
		}
		if topic != "" && !containsFold(publication.Tags, topic) {
			continue
		}
		if query != "" {
			if !matchesSearchIndex(searchIndex, publication.ID, query) {
				continue
			}
		}
		for _, tag := range publication.Tags {
			topicCounts[tag]++
		}
		cards = append(cards, PublicationCard{
			PublicationSummary: publicationSummary(publication),
			Liked:              viewerID != "" && s.likes[publication.ID][viewerID].IsZero() == false,
			Favorited:          viewerID != "" && s.favorites[publication.ID][viewerID].IsZero() == false,
		})
	}
	switch filter.Sort {
	case "hot":
		sort.SliceStable(cards, func(i, j int) bool {
			return cards[i].LikeCount*3+cards[i].FavoriteCount*4 > cards[j].LikeCount*3+cards[j].FavoriteCount*4
		})
	case "recommended":
		weights := s.recommendationTagWeightsLocked(viewerID)
		sort.SliceStable(cards, func(i, j int) bool {
			return s.recommendationScoreLocked(cards[i], viewerID, weights) > s.recommendationScoreLocked(cards[j], viewerID, weights)
		})
	case "views":
		sort.SliceStable(cards, func(i, j int) bool { return cards[i].ViewCount > cards[j].ViewCount })
	default:
		sort.SliceStable(cards, func(i, j int) bool { return cards[i].PublishedAt.After(cards[j].PublishedAt) })
	}
	total := len(cards)
	start := (filter.Page - 1) * filter.PageSize
	if start > total {
		start = total
	}
	end := start + filter.PageSize
	if end > total {
		end = total
	}
	topics := make([]TopicCount, 0, len(topicCounts))
	for name, count := range topicCounts {
		topics = append(topics, TopicCount{Name: name, Count: count})
	}
	sort.SliceStable(topics, func(i, j int) bool {
		if topics[i].Count == topics[j].Count {
			return topics[i].Name < topics[j].Name
		}
		return topics[i].Count > topics[j].Count
	})
	series := make([]content.Series, 0)
	for _, item := range s.series {
		if item.WorkCount > 0 {
			series = append(series, copyValue(*item))
		}
	}
	sort.SliceStable(series, func(i, j int) bool { return series[i].UpdatedAt.After(series[j].UpdatedAt) })
	return &PublicationList{
		Items:    cards[start:end],
		Total:    total,
		Page:     filter.Page,
		PageSize: filter.PageSize,
		Topics:   topics,
		Series:   series,
	}
}

func (s *Service) recommendationTagWeightsLocked(userID string) map[string]float64 {
	weights := map[string]float64{}
	if userID == "" {
		return weights
	}
	add := func(publicationID string, weight float64) {
		publication := s.publications[publicationID]
		if publication == nil || publication.Status != content.StatusPublished {
			return
		}
		for _, tag := range publication.Tags {
			weights[tag] += weight
		}
	}
	for publicationID, users := range s.favorites {
		if !users[userID].IsZero() {
			add(publicationID, 3)
		}
	}
	for publicationID, users := range s.likes {
		if !users[userID].IsZero() {
			add(publicationID, 2)
		}
	}
	for publicationID := range s.readingProgress[userID] {
		add(publicationID, 1)
	}
	for _, work := range s.works {
		if work.OwnerID != userID || work.DeletedAt != nil {
			continue
		}
		for _, tag := range work.Tags {
			weights[tag] += 0.5
		}
	}
	return weights
}

func (s *Service) recommendationScoreLocked(card PublicationCard, userID string, weights map[string]float64) float64 {
	affinity := 0.0
	for _, tag := range card.Tags {
		affinity += weights[tag]
	}
	engagement := math.Log1p(float64(card.LikeCount))*3 +
		math.Log1p(float64(card.FavoriteCount))*4 +
		math.Log1p(float64(card.ViewCount))*0.5
	ageHours := time.Since(card.PublishedAt).Hours()
	recency := 2.0
	if ageHours > 0 {
		recency = math.Max(0, 2-ageHours/(24*30)*2)
	}
	score := affinity*20 + engagement + recency
	if userID != "" && !s.likes[card.ID][userID].IsZero() {
		score -= 3
	}
	if userID != "" && s.readingProgress[userID][card.ID] != nil {
		score -= 1
	}
	return score
}

func (s *Service) GetPublication(viewerID, publicationID string) (*PublicationDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	publication := s.publications[publicationID]
	if publication == nil || publication.Status != content.StatusPublished {
		return nil, apperr.NotFound("作品不存在或已下架")
	}
	var series *content.Series
	if item := s.series[publication.SeriesID]; item != nil {
		seriesCopy := copyValue(*item)
		series = &seriesCopy
	}
	comments := make([]community.Comment, 0)
	for _, comment := range s.comments[publicationID] {
		if comment.Status == "visible" {
			comments = append(comments, copyValue(*comment))
		}
	}
	sort.SliceStable(comments, func(i, j int) bool { return comments[i].CreatedAt.Before(comments[j].CreatedAt) })
	authorWorks := 0
	for _, item := range s.publications {
		if item.AuthorID == publication.AuthorID && item.Status == content.StatusPublished {
			authorWorks++
		}
	}
	return &PublicationDetail{
		Publication:        copyValue(*publication),
		Series:             series,
		Liked:              viewerID != "" && !s.likes[publicationID][viewerID].IsZero(),
		Favorited:          viewerID != "" && !s.favorites[publicationID][viewerID].IsZero(),
		Comments:           comments,
		AuthorWorks:        authorWorks,
		AuthorOrganization: s.publicOrganizationBadgeLocked(publication.AuthorID),
	}, nil
}

// publicOrganizationBadgeLocked exposes only the institution name and brand
// color to readers. Internal organization IDs, contacts and quota never leave
// the server, and disabled institutions are treated as personal works.
func (s *Service) publicOrganizationBadgeLocked(authorID string) *PublicOrganizationBadge {
	author := s.users[authorID]
	if author == nil || strings.TrimSpace(author.OrganizationID) == "" {
		return nil
	}
	organization := s.organizations[author.OrganizationID]
	if organization == nil || organization.Status != identity.StatusActive {
		return nil
	}
	return &PublicOrganizationBadge{
		Name:       truncateRunes(strings.TrimSpace(organization.Name), 40),
		BrandColor: strings.TrimSpace(organization.BrandColor),
	}
}

func (s *Service) RecordView(publicationID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	publication := s.publications[publicationID]
	if publication == nil || publication.Status != content.StatusPublished {
		return
	}
	publication.ViewCount++
	if work := s.works[publication.WorkID]; work != nil {
		work.ViewCount++
	}
}

func (s *Service) ToggleLike(userID, publicationID string) (*community.ToggleResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	publication, appErr := s.publishedLocked(publicationID)
	if appErr != nil {
		return nil, appErr
	}
	if s.likes[publicationID] == nil {
		s.likes[publicationID] = map[string]time.Time{}
	}
	active := false
	if _, exists := s.likes[publicationID][userID]; exists {
		delete(s.likes[publicationID], userID)
		publication.LikeCount--
		if publication.LikeCount < 0 {
			publication.LikeCount = 0
		}
	} else {
		s.likes[publicationID][userID] = time.Now().UTC()
		publication.LikeCount++
		active = true
	}
	if work := s.works[publication.WorkID]; work != nil {
		work.LikeCount = publication.LikeCount
	}
	s.recordUserEventLocked(userID, "like", publicationID)
	return &community.ToggleResult{Active: active, Count: publication.LikeCount}, nil
}

func (s *Service) ToggleFavorite(userID, publicationID string) (*community.ToggleResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	publication, appErr := s.publishedLocked(publicationID)
	if appErr != nil {
		return nil, appErr
	}
	if s.favorites[publicationID] == nil {
		s.favorites[publicationID] = map[string]time.Time{}
	}
	active := false
	if _, exists := s.favorites[publicationID][userID]; exists {
		delete(s.favorites[publicationID], userID)
		publication.FavoriteCount--
		if publication.FavoriteCount < 0 {
			publication.FavoriteCount = 0
		}
	} else {
		s.favorites[publicationID][userID] = time.Now().UTC()
		publication.FavoriteCount++
		active = true
	}
	if work := s.works[publication.WorkID]; work != nil {
		work.FavoriteCount = publication.FavoriteCount
	}
	s.recordUserEventLocked(userID, "favorite", publicationID)
	return &community.ToggleResult{Active: active, Count: publication.FavoriteCount}, nil
}

func (s *Service) FavoritePublications(userID string) []PublicationCard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]PublicationCard, 0)
	for publicationID, users := range s.favorites {
		if users[userID].IsZero() {
			continue
		}
		publication := s.publications[publicationID]
		if publication == nil || publication.Status != content.StatusPublished {
			continue
		}
		result = append(result, PublicationCard{
			PublicationSummary: publicationSummary(publication),
			Liked:              !s.likes[publicationID][userID].IsZero(),
			Favorited:          true,
		})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].PublishedAt.After(result[j].PublishedAt) })
	return result
}

func (s *Service) SubmitReport(userID string, input ReportInput) (*community.Report, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, apperr.BadRequest("请选择举报原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	publication, appErr := s.publishedLocked(input.PublicationID)
	if appErr != nil {
		return nil, appErr
	}
	now := time.Now().UTC()
	evidence := normalizeReportEvidence(input.Evidence)
	for _, url := range evidence {
		found := false
		for _, asset := range s.assets {
			if asset.OwnerID == userID && asset.URL == url && asset.Status != "rejected" && asset.Status != "deleted" {
				found = true
				break
			}
		}
		if !found {
			return nil, apperr.BadRequest("举报证据必须是当前账号上传的有效素材")
		}
	}
	report := &community.Report{
		ID:               idgen.New("rpt"),
		ReporterID:       userID,
		ReporterName:     user.Nickname,
		PublicationID:    publication.ID,
		PublicationTitle: publication.Title,
		WorkID:           publication.WorkID,
		Reason:           reason,
		Detail:           strings.TrimSpace(input.Detail),
		Evidence:         evidence,
		Status:           community.ReportPending,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	s.reports[report.ID] = report
	s.addNotificationLocked(userID, "report", "举报已提交", "我们会尽快核验并处理，感谢你维护社区环境。", "")
	result := copyValue(*report)
	return &result, nil
}

func normalizeReportEvidence(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, min(3, len(values)))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
		if len(result) >= 3 {
			break
		}
	}
	return result
}

func (s *Service) AddComment(userID, publicationID string, input CommentInput) (*community.Comment, error) {
	contentText := strings.TrimSpace(input.Content)
	if len([]rune(contentText)) < 2 || len([]rune(contentText)) > 300 {
		return nil, apperr.BadRequest("评论长度需在 2-300 个字符之间")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	if _, appErr := s.publishedLocked(publicationID); appErr != nil {
		return nil, appErr
	}
	risk, _ := assessRiskForUser(user, contentText)
	status := "visible"
	if risk == "high" {
		status = "pending"
	}
	comment := &community.Comment{
		ID:            idgen.New("cmt"),
		PublicationID: publicationID,
		UserID:        userID,
		UserName:      user.Nickname,
		UserAvatar:    user.AvatarURL,
		Content:       contentText,
		Status:        status,
		CreatedAt:     time.Now().UTC(),
	}
	s.comments[publicationID] = append(s.comments[publicationID], comment)
	result := copyValue(*comment)
	return &result, nil
}

func (s *Service) SeriesPage(seriesID string) (map[string]any, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	series := s.series[seriesID]
	if series == nil {
		return nil, apperr.NotFound("系列不存在")
	}
	items := make([]PublicationCard, 0)
	for _, publication := range s.publications {
		if publication.SeriesID == seriesID && publication.Status == content.StatusPublished {
			items = append(items, PublicationCard{PublicationSummary: publicationSummary(publication)})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].PublishedAt.Before(items[j].PublishedAt) })
	if len(series.WorkOrder) > 0 {
		position := make(map[string]int, len(series.WorkOrder))
		for index, workID := range series.WorkOrder {
			position[workID] = index
		}
		sort.SliceStable(items, func(i, j int) bool {
			left, leftOK := position[items[i].WorkID]
			right, rightOK := position[items[j].WorkID]
			switch {
			case leftOK && rightOK:
				return left < right
			case leftOK:
				return true
			case rightOK:
				return false
			default:
				return items[i].PublishedAt.Before(items[j].PublishedAt)
			}
		})
	}
	return map[string]any{
		"series": copyValue(*series),
		"items":  items,
		"total":  len(items),
	}, nil
}

func (s *Service) publishedLocked(publicationID string) (*editor.Publication, *apperr.Error) {
	publication := s.publications[publicationID]
	if publication == nil || publication.Status != content.StatusPublished {
		return nil, apperr.NotFound("作品不存在或已下架")
	}
	return publication, nil
}

func publicationSummary(publication *editor.Publication) editor.PublicationSummary {
	publishedAt := publication.CreatedAt
	if publication.PublishedAt != nil {
		publishedAt = *publication.PublishedAt
	}
	return editor.PublicationSummary{
		ID:            publication.ID,
		WorkID:        publication.WorkID,
		Type:          publication.Kind,
		Title:         publication.Title,
		Summary:       publication.Summary,
		AuthorID:      publication.AuthorID,
		AuthorName:    publication.AuthorName,
		CoverURL:      publication.CoverURL,
		Ratio:         publication.Ratio,
		Tags:          append([]string(nil), publication.Tags...),
		SeriesID:      publication.SeriesID,
		Style:         publication.Style,
		PageCount:     len(publication.Pages),
		LikeCount:     publication.LikeCount,
		FavoriteCount: publication.FavoriteCount,
		ViewCount:     publication.ViewCount,
		AIGCLabel:     publication.AIGCLabel,
		PublishedAt:   publishedAt,
	}
}
