package database

import (
	"context"
	"errors"
	"strings"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ cms.Repository = (*StateStore)(nil)
var cmsArticleRenames = map[string]string{"created_by": "authorId"}

const adminArticleSelect = `SELECT (to_jsonb(source)-'scheduled_revision') ||
	jsonb_build_object('status',CASE WHEN source.status='pending' THEN 'review' ELSE source.status END,
		'live_revision',live.revision,'live_slug',live.slug,'live_title',live.title)
	FROM articles source LEFT JOIN article_publications live ON live.id=source.id`

func (s *StateStore) LoadAdminArticle(ctx context.Context, actor identity.Actor, id string) (*cms.Article, error) {
	var result cms.Article
	err := s.readPlatform(ctx, actor, "cms", "cms.read", func(tx pgx.Tx, _ identity.Admin) error {
		var body []byte
		if err := tx.QueryRow(ctx, adminArticleSelect+` WHERE source.id=$1`, id).Scan(&body); err != nil {
			return err
		}
		var err error
		result, err = decodeDomainRow[cms.Article](body, cmsArticleRenames)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("文章不存在")
	}
	return &result, err
}

func (s *StateStore) LoadArticles(ctx context.Context, query cms.ArticleQuery) (*cms.ArticlePage, error) {
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.PageSize <= 0 || query.PageSize > 50 {
		query.PageSize = 9
	}
	query.Query = strings.ToLower(strings.TrimSpace(query.Query))
	result := &cms.ArticlePage{Items: []cms.Article{}, Page: query.Page, PageSize: query.PageSize}
	const where = `($1='' OR $1='all' OR type=$1) AND ($2='' OR strpos(lower(title||' '||summary||' '||
		array_to_string(ARRAY(SELECT jsonb_array_elements_text(COALESCE(NULLIF(tags,'null'::jsonb),'[]'::jsonb))), ' ')),$2)>0)`
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM article_publications WHERE `+where, query.Type, query.Query).Scan(&result.Total); err != nil {
			return err
		}
		last := 1
		if result.Total > 0 {
			last = (result.Total-1)/query.PageSize + 1
		}
		if result.Page > last {
			result.Page = last
		}
		var err error
		result.Items, err = queryDomainRows[cms.Article](ctx, tx, `SELECT (to_jsonb(source)-'revision')||'{"status":"published","content":""}'::jsonb
			FROM article_publications source WHERE `+where+` ORDER BY published_at DESC NULLS LAST,id LIMIT $3 OFFSET $4`,
			nil, query.Type, query.Query, result.PageSize, (result.Page-1)*result.PageSize)
		return err
	})
	return result, err
}

func (s *StateStore) LoadArticle(ctx context.Context, slug string) (*cms.Article, error) {
	var result cms.Article
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT (to_jsonb(source)-'revision')||'{"status":"published"}'::jsonb
			FROM article_publications source WHERE id=$1 OR slug=$1::text::citext ORDER BY (id=$1) DESC LIMIT 1`, slug).Scan(&body); err != nil {
			return err
		}
		var err error
		result, err = decodeDomainRow[cms.Article](body, nil)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("文章不存在")
	}
	return &result, err
}

func (s *StateStore) LoadActivities(ctx context.Context) ([]cms.Activity, error) {
	var result []cms.Activity
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[cms.Activity](ctx, tx, `SELECT to_jsonb(source) FROM activities source WHERE status='published' ORDER BY start_at,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadActivity(ctx context.Context, id string) (*cms.Activity, error) {
	var result cms.Activity
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM activities source WHERE id=$1 AND status='published'`, id).Scan(&body); err != nil {
			return err
		}
		var err error
		result, err = decodeDomainRow[cms.Activity](body, nil)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("活动不存在")
	}
	return &result, err
}

func (s *StateStore) LoadFAQs(ctx context.Context) ([]cms.FAQ, error) {
	var result []cms.FAQ
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[cms.FAQ](ctx, tx, `SELECT to_jsonb(source) FROM faqs source WHERE enabled ORDER BY sort,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadBanners(ctx context.Context) ([]cms.Banner, error) {
	var result []cms.Banner
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[cms.Banner](ctx, tx, `SELECT to_jsonb(source) FROM banners source WHERE enabled AND (starts_at IS NULL OR starts_at<=now()) AND (ends_at IS NULL OR ends_at>now()) ORDER BY sort,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadNotices(ctx context.Context) ([]cms.Notice, error) {
	var result []cms.Notice
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[cms.Notice](ctx, tx, `SELECT to_jsonb(source) FROM notices source WHERE enabled ORDER BY created_at DESC,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadTopics(ctx context.Context) ([]cms.Topic, error) {
	var result []cms.Topic
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[cms.Topic](ctx, tx, `SELECT to_jsonb(source) FROM topics source WHERE enabled ORDER BY sort,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadTopic(ctx context.Context, id string) (*cms.Topic, error) {
	var result cms.Topic
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM topics source WHERE id=$1 AND enabled`, id).Scan(&body); err != nil {
			return err
		}
		var err error
		result, err = decodeDomainRow[cms.Topic](body, nil)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("专题不存在")
	}
	return &result, err
}

func (s *StateStore) LoadAdminCatalog(ctx context.Context, actor identity.Actor) (*cms.AdminCatalog, error) {
	result := &cms.AdminCatalog{}
	err := s.readPlatform(ctx, actor, "cms", "cms.read", func(tx pgx.Tx, admin identity.Admin) error {
		var err error
		result.Articles, err = queryDomainRows[cms.Article](ctx, tx, adminArticleSelect+` ORDER BY source.updated_at DESC,source.id`, cmsArticleRenames)
		if err != nil {
			return err
		}
		result.Banners, err = queryDomainRows[cms.Banner](ctx, tx, `SELECT to_jsonb(source) FROM banners source ORDER BY sort,id`, nil)
		if err != nil {
			return err
		}
		result.FAQs, err = queryDomainRows[cms.FAQ](ctx, tx, `SELECT to_jsonb(source) FROM faqs source ORDER BY sort,id`, nil)
		if err != nil {
			return err
		}
		result.Notices, err = queryDomainRows[cms.Notice](ctx, tx, `SELECT to_jsonb(source) FROM notices source ORDER BY created_at DESC,id`, nil)
		if err != nil {
			return err
		}
		result.Topics, err = queryDomainRows[cms.Topic](ctx, tx, `SELECT to_jsonb(source) FROM topics source ORDER BY sort,id`, nil)
		if err != nil {
			return err
		}
		if identity.HasAdminPermission(admin.Role, "activities.read") {
			result.Activities, err = queryDomainRows[cms.Activity](ctx, tx, `SELECT to_jsonb(source) FROM activities source ORDER BY start_at,id`, nil)
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminActivities(ctx context.Context, actor identity.Actor) ([]cms.Activity, error) {
	var result []cms.Activity
	err := s.readPlatform(ctx, actor, "cms", "activities.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[cms.Activity](ctx, tx, `SELECT to_jsonb(source) FROM activities source ORDER BY start_at,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadFeedback(ctx context.Context, actor identity.Actor) ([]cms.Feedback, error) {
	var result []cms.Feedback
	err := s.readPlatform(ctx, actor, "cms", "cms.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[cms.Feedback](ctx, tx, `SELECT to_jsonb(source)||jsonb_build_object('replies',COALESCE((SELECT jsonb_agg(jsonb_build_object('body',r.body,'actorName',r.actor_name,'createdAt',r.created_at) ORDER BY r.reply_index) FROM feedback_replies r WHERE r.feedback_id=source.id),'[]'::jsonb)) FROM feedback source ORDER BY created_at DESC,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadActivitySignups(ctx context.Context, actor identity.Actor, activityID string) ([]cms.ActivitySignup, error) {
	var result []cms.ActivitySignup
	err := s.readPlatform(ctx, actor, "cms", "activities.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[cms.ActivitySignup](ctx, tx, `SELECT to_jsonb(source) FROM activity_signups source WHERE ($1='' OR activity_id=$1) ORDER BY created_at DESC,id`, nil, activityID)
		return err
	})
	return result, err
}

func (s *StateStore) LoadActivitySubmissions(ctx context.Context, actor identity.Actor, activityID string) ([]cms.ActivitySubmission, error) {
	var result []cms.ActivitySubmission
	err := s.readPlatform(ctx, actor, "cms", "activities.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[cms.ActivitySubmission](ctx, tx, `SELECT to_jsonb(source)||jsonb_build_object('scores',COALESCE((SELECT jsonb_agg(jsonb_build_object('judgeId',j.judge_id,'judgeName',j.judge_name,'score',j.score,'comment',j.comment,'createdAt',j.created_at,'updatedAt',j.updated_at) ORDER BY j.created_at,j.judge_id) FROM activity_judge_scores j WHERE j.submission_id=source.id),'[]'::jsonb)) FROM activity_submissions source WHERE ($1='' OR activity_id=$1) ORDER BY created_at DESC,id`, nil, activityID)
		return err
	})
	return result, err
}
