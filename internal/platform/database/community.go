package database

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ community.Repository = (*StateStore)(nil)

type communityCardRow struct {
	editor.Publication
	PageCount int  `json:"pageCount"`
	Liked     bool `json:"liked"`
	Favorited bool `json:"favorited"`
}

const latestPublicationsCTE = `WITH latest AS (SELECT DISTINCT ON (work_id) * FROM publications
 WHERE status='published' AND NOT work_deleted ORDER BY work_id,COALESCE(published_at,created_at) DESC,id)`

const communityCardJSON = `to_jsonb(p)-'snapshot'-'search_tokens'||jsonb_build_object('page_count',CASE WHEN jsonb_typeof(p.snapshot->'pages')='array' THEN jsonb_array_length(p.snapshot->'pages') ELSE 0 END,
 'series_id',p.series_ref,'liked',EXISTS(SELECT 1 FROM likes l WHERE l.publication_id=p.id AND l.user_id=$1),
 'favorited',EXISTS(SELECT 1 FROM favorites f WHERE f.publication_id=p.id AND f.user_id=$1))`

func (s *StateStore) readCommunity(ctx context.Context, userID string, required bool, fn func(pgx.Tx, string) error) error {
	return s.readIdentity(ctx, func(tx pgx.Tx) error {
		viewer := userID
		if viewer != "" {
			if err := setIdentityContext(ctx, tx, identity.PrincipalUser, viewer, ""); err != nil {
				return err
			}
			user, _, _, err := readIdentityUser(ctx, tx, viewer)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err != nil || user.Status != identity.StatusActive || user.DeletedAt != nil {
				viewer = ""
			} else if err := setOwnerContext(ctx, tx, viewer, user.OrganizationID); err != nil {
				return err
			}
		}
		if viewer == "" {
			if required {
				return apperr.Unauthorized("当前账号不可用，请重新登录")
			}
			if err := setOwnerContext(ctx, tx, "", ""); err != nil {
				return err
			}
		}
		return fn(tx, viewer)
	})
}

func loadCommunityCards(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]community.PublicationCard, error) {
	rows, err := queryDomainRows[communityCardRow](ctx, tx, query, map[string]string{"series_ref": "", "author_avatar": "authorAvatar"}, args...)
	if err != nil {
		return nil, err
	}
	result := make([]community.PublicationCard, 0, len(rows))
	for _, row := range rows {
		card := community.PublicationCard{PublicationSummary: community.PublicationSummary(row.Publication), Liked: row.Liked, Favorited: row.Favorited}
		card.PageCount = row.PageCount
		result = append(result, card)
	}
	return result, nil
}

func communityPreferenceWeights(ctx context.Context, tx pgx.Tx, userID string) (map[string]float64, error) {
	weights := map[string]float64{}
	if userID == "" {
		return weights, nil
	}
	rows, err := tx.Query(ctx, `SELECT p.tags,3::double precision FROM publications p JOIN favorites f ON f.publication_id=p.id WHERE f.user_id=$1 AND p.status='published'
 UNION ALL SELECT p.tags,2::double precision FROM publications p JOIN likes l ON l.publication_id=p.id WHERE l.user_id=$1 AND p.status='published'
 UNION ALL SELECT p.tags,1::double precision FROM publications p JOIN publication_reading_progress r ON r.publication_id=p.id WHERE r.user_id=$1 AND p.status='published'
 UNION ALL SELECT w.tags,0.5::double precision FROM works w WHERE w.owner_id=$1 AND w.deleted_at IS NULL`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var body []byte
		var weight float64
		if err := rows.Scan(&body, &weight); err != nil {
			return nil, err
		}
		var tags []string
		if err := json.Unmarshal(body, &tags); err != nil {
			return nil, err
		}
		for _, tag := range tags {
			weights[tag] += weight
		}
	}
	return weights, rows.Err()
}

func loadCommunitySeries(ctx context.Context, tx pgx.Tx, viewerID string) ([]content.Series, error) {
	values, err := queryDomainRows[content.Series](ctx, tx, `SELECT to_jsonb(s) FROM series s WHERE s.status='published' ORDER BY s.updated_at DESC,s.id`, map[string]string{"sort_order": "sort"})
	if err != nil {
		return nil, err
	}
	cards, err := loadCommunityCards(ctx, tx, latestPublicationsCTE+` SELECT `+communityCardJSON+` FROM latest p`, viewerID)
	if err != nil {
		return nil, err
	}
	result := []content.Series{}
	for _, value := range values {
		if view := community.PublicSeries(value, cards); view != nil {
			result = append(result, *view)
		}
	}
	return result, nil
}

func (s *StateStore) LoadPublications(ctx context.Context, viewerID string, filter community.PublicationFilter) (*community.PublicationList, error) {
	filter = community.NormalizePublicationFilter(filter)
	result := &community.PublicationList{Items: []community.PublicationCard{}, Topics: []community.TopicCount{}, Series: []content.Series{}, Page: filter.Page, PageSize: filter.PageSize}
	err := s.readCommunity(ctx, viewerID, false, func(tx pgx.Tx, viewer string) error {
		return loadCommunityPage(ctx, tx, viewer, filter, result)
	})
	return result, err
}

func loadCommunityPage(ctx context.Context, tx pgx.Tx, viewer string, filter community.PublicationFilter, result *community.PublicationList) error {
	const conditions = `($2='' OR p.kind=$2) AND ($3='' OR p.series_ref=$3) AND ($4='' OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(COALESCE(NULLIF(p.tags,'null'::jsonb),'[]')) tag WHERE lower(tag)=lower($4)))
 AND p.search_tokens@>$5::text[] AND ($6<>'recommended' OR $1='' OR p.author_id<>$1 AND NOT EXISTS(SELECT 1 FROM favorites f WHERE f.user_id=$1 AND f.publication_id=p.id))`
	args := []any{viewer, filter.Type, filter.SeriesID, filter.Topic, community.SearchTokens(filter.Query), filter.Sort}
	if err := tx.QueryRow(ctx, latestPublicationsCTE+` SELECT count(*) FROM latest p WHERE `+conditions, args...).Scan(&result.Total); err != nil {
		return err
	}
	_, _, start, _ := community.PageBounds(result.Total, result.Page, result.PageSize)
	result.Page, result.PageSize, _, _ = community.PageBounds(result.Total, result.Page, result.PageSize)
	order := `COALESCE(p.published_at,p.created_at) DESC,p.id`
	switch filter.Sort {
	case "hot":
		order = `(p.like_count::numeric*3+p.favorite_count::numeric*4) DESC,` + order
	case "views":
		order = `p.view_count DESC,` + order
	case "recommended":
		weights, err := communityPreferenceWeights(ctx, tx, viewer)
		if err != nil {
			return err
		}
		body, err := json.Marshal(weights)
		if err != nil {
			return err
		}
		args = append(args, string(body), time.Now().UTC())
		order = `(20*(SELECT COALESCE(sum(COALESCE(($7::jsonb->>tag)::double precision,0)),0) FROM jsonb_array_elements_text(COALESCE(NULLIF(p.tags,'null'::jsonb),'[]')) tag)
 +3*ln(1+p.like_count::double precision)+4*ln(1+p.favorite_count::double precision)+0.5*ln(1+p.view_count::double precision)
 +CASE WHEN $8::timestamptz<=COALESCE(p.published_at,p.created_at) THEN 2 ELSE greatest(0,2-extract(epoch FROM ($8::timestamptz-COALESCE(p.published_at,p.created_at)))/(86400*30)*2) END
 -CASE WHEN EXISTS(SELECT 1 FROM likes l WHERE l.user_id=$1 AND l.publication_id=p.id) THEN 3 ELSE 0 END
 -CASE WHEN EXISTS(SELECT 1 FROM publication_reading_progress r WHERE r.user_id=$1 AND r.publication_id=p.id) THEN 1 ELSE 0 END) DESC,` + order
	}
	limit, offset := len(args)+1, len(args)+2
	query := latestPublicationsCTE + ` SELECT ` + communityCardJSON + ` FROM latest p WHERE ` + conditions + ` ORDER BY ` + order + ` LIMIT $` + strconv.Itoa(limit) + ` OFFSET $` + strconv.Itoa(offset)
	var err error
	result.Items, err = loadCommunityCards(ctx, tx, query, append(args, result.PageSize, start)...)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, latestPublicationsCTE+` SELECT tag,count(*) FROM (SELECT DISTINCT p.id,tag FROM latest p CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(NULLIF(p.tags,'null'::jsonb),'[]')) tag WHERE `+conditions+`) tags GROUP BY tag ORDER BY count(*) DESC,tag`, args[:6]...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var topic community.TopicCount
		if err := rows.Scan(&topic.Name, &topic.Count); err != nil {
			rows.Close()
			return err
		}
		result.Topics = append(result.Topics, topic)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	result.Series, err = loadCommunitySeries(ctx, tx, viewer)
	return err
}

func (s *StateStore) LoadPublicOverview(ctx context.Context) (*community.PublicOverview, error) {
	result := &community.PublicOverview{Stats: map[string]int64{}, Publications: community.PublicationList{Items: []community.PublicationCard{}, Topics: []community.TopicCount{}, Series: []content.Series{}, Page: 1, PageSize: 6}}
	err := s.readCommunity(ctx, "", false, func(tx pgx.Tx, viewer string) error {
		if err := loadCommunityPage(ctx, tx, viewer, community.PublicationFilter{Sort: "hot", Page: 1, PageSize: 6}, &result.Publications); err != nil {
			return err
		}
		var works, creators, chapters, courses int64
		if err := tx.QueryRow(ctx, latestPublicationsCTE+` SELECT count(*),count(DISTINCT author_id),COALESCE(sum(CASE WHEN jsonb_typeof(snapshot->'pages')='array' THEN jsonb_array_length(snapshot->'pages') ELSE 0 END),0),
 (SELECT count(*) FROM courses WHERE status='published' AND organization_id IS NULL) FROM latest`).Scan(&works, &creators, &chapters, &courses); err != nil {
			return err
		}
		result.Stats = map[string]int64{"works": works, "creators": creators, "chapters": chapters, "courses": courses}
		return nil
	})
	return result, err
}

const publicationSnapshotJSON = `p.snapshot||jsonb_build_object('status',p.status,'reviewNote',p.review_note,'likeCount',p.like_count,'favoriteCount',p.favorite_count,'viewCount',p.view_count,'publishedAt',p.published_at,'source_timestamps',p.source_timestamps)`

func (s *StateStore) LoadKidsPublicationCandidates(ctx context.Context) ([]editor.Publication, error) {
	result := []editor.Publication{}
	err := s.readCommunity(ctx, "", false, func(tx pgx.Tx, _ string) error {
		var err error
		result, err = queryDomainRows[editor.Publication](ctx, tx, latestPublicationsCTE+` SELECT `+publicationSnapshotJSON+` FROM latest p
 WHERE EXISTS(SELECT 1 FROM jsonb_array_elements_text(COALESCE(NULLIF(p.tags,'null'::jsonb),'[]')) tag WHERE tag IN ('儿童','亲子','成长')) ORDER BY COALESCE(p.published_at,p.created_at) DESC,p.id`, nil)
		return err
	})
	return result, err
}

func loadPublicationSnapshot(ctx context.Context, tx pgx.Tx, id string, public bool) (*editor.Publication, *community.PublicOrganizationBadge, error) {
	where := `p.id=$1`
	if public {
		where += ` AND p.status='published' AND NOT p.work_deleted`
	}
	var body, badgeBody []byte
	err := tx.QueryRow(ctx, `SELECT `+publicationSnapshotJSON+`,p.public_organization FROM publications p WHERE `+where, id).Scan(&body, &badgeBody)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperr.NotFound("作品不存在或已下架")
	}
	if err != nil {
		return nil, nil, err
	}
	var result editor.Publication
	if err := decodeIdentityJSON(body, &result); err != nil {
		return nil, nil, err
	}
	var badge *community.PublicOrganizationBadge
	if len(badgeBody) > 0 && string(badgeBody) != "null" {
		if err := json.Unmarshal(badgeBody, &badge); err != nil {
			return nil, nil, err
		}
	}
	return &result, badge, nil
}

func (s *StateStore) LoadPublication(ctx context.Context, viewerID, id string) (*community.PublicationDetail, error) {
	var result *community.PublicationDetail
	err := s.readCommunity(ctx, viewerID, false, func(tx pgx.Tx, viewer string) error {
		publication, badge, err := loadPublicationSnapshot(ctx, tx, id, true)
		if err != nil {
			return err
		}
		result = &community.PublicationDetail{Publication: *publication, AuthorOrganization: badge, Comments: []community.Comment{}}
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM likes WHERE user_id=$1 AND publication_id=$2),EXISTS(SELECT 1 FROM favorites WHERE user_id=$1 AND publication_id=$2)`, viewer, id).Scan(&result.Liked, &result.Favorited); err != nil {
			return err
		}
		result.Comments, err = queryDomainRows[community.Comment](ctx, tx, `SELECT to_jsonb(c) FROM comments c WHERE publication_id=$1 AND (status='visible' OR user_id=$2 AND status='pending') ORDER BY created_at,id`, nil, id, viewer)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, latestPublicationsCTE+` SELECT count(*) FROM latest WHERE author_id=$1`, publication.AuthorID).Scan(&result.AuthorWorks); err != nil {
			return err
		}
		series, err := loadCommunitySeries(ctx, tx, viewer)
		if err != nil {
			return err
		}
		for i := range series {
			if series[i].ID == publication.SeriesID {
				result.Series = &series[i]
				break
			}
		}
		return nil
	})
	return result, err
}

func (s *StateStore) LoadPublicSeries(ctx context.Context, id string) (*community.SeriesPage, error) {
	var result *community.SeriesPage
	err := s.readCommunity(ctx, "", false, func(tx pgx.Tx, viewer string) error {
		series, err := loadCommunitySeries(ctx, tx, viewer)
		if err != nil {
			return err
		}
		for _, value := range series {
			if value.ID == id {
				result = &community.SeriesPage{Series: value}
				break
			}
		}
		if result == nil {
			return apperr.NotFound("系列不存在")
		}
		result.Items, err = loadCommunityCards(ctx, tx, latestPublicationsCTE+` SELECT `+communityCardJSON+` FROM latest p WHERE p.series_ref=$2 AND p.author_id=$3`, viewer, id, result.Series.OwnerID)
		if err != nil {
			return err
		}
		community.SortSeriesCards(result.Series, result.Items)
		result.Total = len(result.Items)
		return nil
	})
	return result, err
}

func (s *StateStore) LoadFavoritePublications(ctx context.Context, userID string) ([]community.PublicationCard, error) {
	var result []community.PublicationCard
	err := s.readCommunity(ctx, userID, true, func(tx pgx.Tx, viewer string) error {
		var err error
		result, err = loadCommunityCards(ctx, tx, `SELECT `+communityCardJSON+` FROM publications p WHERE p.status='published' AND NOT p.work_deleted AND EXISTS(SELECT 1 FROM favorites f WHERE f.publication_id=p.id AND f.user_id=$1) ORDER BY COALESCE(p.published_at,p.created_at) DESC,p.id`, viewer)
		return err
	})
	return result, err
}

func (s *StateStore) LoadReadingProgress(ctx context.Context, userID, id string) (*community.ReadingProgress, error) {
	var result *community.ReadingProgress
	err := s.readCommunity(ctx, userID, true, func(tx pgx.Tx, viewer string) error {
		if _, _, err := loadPublicationSnapshot(ctx, tx, id, true); err != nil {
			return err
		}
		values, err := queryDomainRows[community.ReadingProgress](ctx, tx, `SELECT to_jsonb(p) FROM publication_reading_progress p WHERE user_id=$1 AND publication_id=$2`, nil, viewer, id)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return apperr.NotFound("暂无阅读进度")
		}
		result = &values[0]
		return nil
	})
	return result, err
}

func (s *StateStore) LoadMyReports(ctx context.Context, userID, publicationID string) ([]community.Report, error) {
	var result []community.Report
	err := s.readCommunity(ctx, userID, true, func(tx pgx.Tx, viewer string) error {
		var err error
		result, err = queryDomainRows[community.Report](ctx, tx, `SELECT to_jsonb(r) FROM reports r WHERE reporter_id=$1 AND publication_id=$2 ORDER BY created_at DESC,id`, map[string]string{"work_ref": "workId"}, viewer, publicationID)
		return err
	})
	return result, err
}

func (s *StateStore) LoadPublicTopics(ctx context.Context) ([]cms.Topic, error) {
	var result []cms.Topic
	err := s.readCommunity(ctx, "", false, func(tx pgx.Tx, viewer string) error {
		values, err := queryDomainRows[cms.Topic](ctx, tx, `SELECT to_jsonb(t) FROM topics t WHERE enabled ORDER BY sort,title,id`, nil)
		if err != nil {
			return err
		}
		cards, err := loadCommunityCards(ctx, tx, latestPublicationsCTE+` SELECT `+communityCardJSON+` FROM latest p`, viewer)
		if err != nil {
			return err
		}
		visible := map[string]bool{}
		for _, card := range cards {
			visible[card.WorkID] = true
		}
		result = make([]cms.Topic, 0, len(values))
		for _, value := range values {
			value.WorkIDs = visibleTopicIDs(value.WorkIDs, visible)
			result = append(result, value)
		}
		return nil
	})
	return result, err
}

func visibleTopicIDs(ids []string, visible map[string]bool) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		if visible[id] && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}

func (s *StateStore) LoadPublicTopic(ctx context.Context, id string) (*cms.Topic, []community.PublicationCard, error) {
	var topic *cms.Topic
	var result []community.PublicationCard
	err := s.readCommunity(ctx, "", false, func(tx pgx.Tx, viewer string) error {
		values, err := queryDomainRows[cms.Topic](ctx, tx, `SELECT to_jsonb(t) FROM topics t WHERE id=$1 AND enabled`, nil, id)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return apperr.NotFound("专题不存在")
		}
		topic = &values[0]
		cards, err := loadCommunityCards(ctx, tx, latestPublicationsCTE+` SELECT `+communityCardJSON+` FROM latest p WHERE work_id=ANY($2::text[])`, viewer, topic.WorkIDs)
		if err != nil {
			return err
		}
		byID, visible := map[string]community.PublicationCard{}, map[string]bool{}
		for _, card := range cards {
			byID[card.WorkID], visible[card.WorkID] = card, true
		}
		topic.WorkIDs = visibleTopicIDs(topic.WorkIDs, visible)
		result = []community.PublicationCard{}
		for _, id := range topic.WorkIDs {
			result = append(result, byID[id])
		}
		return nil
	})
	return topic, result, err
}

func (s *StateStore) LoadAdminPublication(ctx context.Context, actor identity.Actor, id string) (*editor.Publication, error) {
	var result *editor.Publication
	err := s.readPlatform(ctx, actor, "community", "works.preview", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, _, err = loadPublicationSnapshot(ctx, tx, id, false)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminReviews(ctx context.Context, actor identity.Actor, status string) ([]admin.ReviewItem, error) {
	var result []admin.ReviewItem
	err := s.readPlatform(ctx, actor, "community", "reviews.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[admin.ReviewItem](ctx, tx, `SELECT to_jsonb(r) FROM publication_reviews r WHERE ($1='' OR $1='all' OR status=$1) ORDER BY submitted_at DESC,id`, nil, status)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminReports(ctx context.Context, actor identity.Actor, status string) ([]community.Report, error) {
	var result []community.Report
	err := s.readPlatform(ctx, actor, "community", "reports.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[community.Report](ctx, tx, `SELECT to_jsonb(r) FROM reports r WHERE ($1='' OR $1='all' OR status=$1) ORDER BY created_at DESC,id`, map[string]string{"work_ref": "workId"}, strings.TrimSpace(status))
		return err
	})
	return result, err
}
