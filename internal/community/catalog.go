package community

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
)

type PublicationFilter struct {
	Type, SeriesID, Query, Topic, Sort string
	Page, PageSize                     int
}

type PublicationCard struct {
	editor.PublicationSummary
	Liked     bool `json:"liked"`
	Favorited bool `json:"favorited"`
}

type TopicCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type PublicationList struct {
	Items    []PublicationCard `json:"items"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
	Topics   []TopicCount      `json:"topics"`
	Series   []content.Series  `json:"series"`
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

type PublicOrganizationBadge struct {
	Name       string `json:"name"`
	BrandColor string `json:"brandColor"`
}

type PublicationDetail struct {
	Publication        editor.Publication       `json:"publication"`
	Series             *content.Series          `json:"series,omitempty"`
	Liked              bool                     `json:"liked"`
	Favorited          bool                     `json:"favorited"`
	Comments           []Comment                `json:"comments"`
	AuthorWorks        int                      `json:"authorWorks"`
	AuthorOrganization *PublicOrganizationBadge `json:"authorOrganization,omitempty"`
}

type SeriesPage struct {
	Series content.Series    `json:"series"`
	Items  []PublicationCard `json:"items"`
	Total  int               `json:"total"`
}

type PublicOverview struct {
	Publications PublicationList
	Stats        map[string]int64
}

func PublicationSummary(publication editor.Publication) editor.PublicationSummary {
	published := publication.CreatedAt
	if publication.PublishedAt != nil {
		published = *publication.PublishedAt
	}
	return editor.PublicationSummary{ID: publication.ID, WorkID: publication.WorkID, Type: publication.Kind, Title: publication.Title, Summary: publication.Summary,
		AuthorID: publication.AuthorID, AuthorName: publication.AuthorName, CoverURL: publication.CoverURL, Ratio: publication.Ratio, Tags: append([]string{}, publication.Tags...),
		SeriesID: publication.SeriesID, Style: publication.Style, PageCount: len(publication.Pages), LikeCount: publication.LikeCount, FavoriteCount: publication.FavoriteCount,
		ViewCount: publication.ViewCount, AIGCLabel: publication.AIGCLabel, PublishedAt: published}
}

func NewerPublication(left, right PublicationCard) bool {
	if !left.PublishedAt.Equal(right.PublishedAt) {
		return left.PublishedAt.After(right.PublishedAt)
	}
	return left.ID < right.ID
}

func RecommendationScore(card PublicationCard, weights map[string]float64, read bool, now time.Time) float64 {
	affinity := 0.0
	for _, tag := range card.Tags {
		affinity += weights[tag]
	}
	engagement := math.Log1p(float64(card.LikeCount))*3 + math.Log1p(float64(card.FavoriteCount))*4 + math.Log1p(float64(card.ViewCount))*0.5
	recency := 2.0
	if age := now.Sub(card.PublishedAt).Hours(); age > 0 {
		recency = math.Max(0, 2-age/(24*30)*2)
	}
	result := affinity*20 + engagement + recency
	if card.Liked {
		result -= 3
	}
	if read {
		result--
	}
	return result
}

func PublicSeries(series content.Series, publications []PublicationCard) *content.Series {
	if series.Status != content.StatusPublished {
		return nil
	}
	visible := map[string]bool{}
	for _, publication := range publications {
		if publication.SeriesID == series.ID && publication.AuthorID == series.OwnerID {
			visible[publication.WorkID] = true
		}
	}
	if len(visible) == 0 {
		return nil
	}
	result := series
	result.Tags = append([]string{}, series.Tags...)
	result.WorkCount = len(visible)
	result.WorkOrder = []string{}
	seen := map[string]bool{}
	for _, id := range series.WorkOrder {
		if visible[id] && !seen[id] {
			result.WorkOrder = append(result.WorkOrder, id)
			seen[id] = true
		}
	}
	return &result
}

func SortSeriesCards(series content.Series, cards []PublicationCard) {
	position := map[string]int{}
	for index, id := range series.WorkOrder {
		position[id] = index
	}
	sort.SliceStable(cards, func(i, j int) bool {
		left, leftOK := position[cards[i].WorkID]
		right, rightOK := position[cards[j].WorkID]
		if leftOK != rightOK {
			return leftOK
		}
		if leftOK && left != right {
			return left < right
		}
		if !cards[i].PublishedAt.Equal(cards[j].PublishedAt) {
			return cards[i].PublishedAt.Before(cards[j].PublishedAt)
		}
		return cards[i].ID < cards[j].ID
	})
}

func NormalizePublicationFilter(filter PublicationFilter) PublicationFilter {
	filter.Query = strings.ToLower(strings.TrimSpace(filter.Query))
	filter.Topic = strings.TrimSpace(filter.Topic)
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 || filter.PageSize > 60 {
		filter.PageSize = 12
	}
	return filter
}
