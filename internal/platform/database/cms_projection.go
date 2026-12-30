package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/jackc/pgx/v5"
)

type cmsProjection struct {
	identityProjection
	Articles    map[string]*cms.Article            `json:"articles"`
	Banners     map[string]*cms.Banner             `json:"banners"`
	Topics      map[string]*cms.Topic              `json:"topics"`
	Activities  map[string]*cms.Activity           `json:"activities"`
	Signups     map[string]*cms.ActivitySignup     `json:"signups"`
	Submissions map[string]*cms.ActivitySubmission `json:"activitySubmissions"`
	FAQs        map[string]*cms.FAQ                `json:"faqs"`
	Notices     map[string]*cms.Notice             `json:"notices"`
	Feedback    map[string]*cms.Feedback           `json:"feedbacks"`
}

func syncCMSProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous cmsProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Articles) {
		value := current.Articles[id]
		if value == nil || value.ID != id {
			return errors.New("CMS article is invalid")
		}
		if !initial && projectionEqual(value, previous.Articles[id]) {
			continue
		}
		var scheduledRevision any
		if value.Status == "scheduled" {
			scheduledRevision = value.BoundRevision()
		}
		fields := map[string]any{
			"id": id, "type": value.Type, "title": value.Title, "slug": value.Slug,
			"summary": value.Summary, "content": value.Content, "cover_url": value.CoverURL, "tags": value.Tags,
			"status": value.Status, "revision": value.CurrentRevision(), "seo_keywords": value.SEOKeywords,
			"created_by": nullableValue(value.AuthorID), "author_name": value.AuthorName,
			"scheduled_at": value.ScheduledAt, "scheduled_revision": scheduledRevision, "submitted_at": value.SubmittedAt,
			"reviewed_at": value.ReviewedAt, "reviewed_by": value.ReviewedBy, "review_note": value.ReviewNote,
			"published_at": value.PublishedAt, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt,
		}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "articles", id, fields, map[string]any{"author_name": "", "scheduled_at": nil, "submitted_at": nil, "reviewed_at": nil, "reviewed_by": "", "review_note": ""}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "articles", "id", fields); err != nil {
			return err
		}
		if err := syncArticlePublication(ctx, tx, value, previous.Articles[id], initial); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Banners) {
		value := current.Banners[id]
		if value == nil || value.ID != id {
			return errors.New("CMS banner is invalid")
		}
		if !initial && projectionEqual(value, previous.Banners[id]) {
			continue
		}
		fields := map[string]any{"id": id, "title": value.Title, "subtitle": value.Subtitle, "image_url": value.ImageURL, "link": value.Link, "placement": value.Placement, "sort": value.Sort, "enabled": value.Enabled}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "banners", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "banners", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Activities) {
		value := current.Activities[id]
		if value == nil || value.ID != id {
			return errors.New("CMS activity is invalid")
		}
		if !initial && projectionEqual(value, previous.Activities[id]) {
			continue
		}
		fields := map[string]any{"id": id, "title": value.Title, "cover_url": value.CoverURL, "level": value.Level, "kind": value.Kind, "summary": value.Summary, "content": value.Content, "location": value.Location, "start_at": value.StartAt, "end_at": value.EndAt, "signup_count": value.SignupCount, "capacity": value.Capacity, "status": value.Status, "featured": value.Featured, "allow_submissions": value.AllowSubmissions, "judging_criteria": value.JudgingCriteria}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "activities", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "activities", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Signups) {
		value := current.Signups[id]
		if value == nil || value.ID != id || current.Activities[value.ActivityID] == nil {
			return errors.New("CMS signup is invalid")
		}
		if !initial && projectionEqual(value, previous.Signups[id]) {
			continue
		}
		fields := map[string]any{"id": id, "activity_id": value.ActivityID, "user_id": nullableValue(value.UserID), "name": value.Name, "school": value.School, "contact": value.Contact, "phone": value.Phone, "status": value.Status, "note": value.Note, "review_note": value.ReviewNote, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "activity_signups", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "activity_signups", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Submissions) {
		value := current.Submissions[id]
		if value == nil || value.ID != id || current.Activities[value.ActivityID] == nil || current.Users[value.UserID] == nil {
			return errors.New("CMS activity submission is invalid")
		}
		if !initial && projectionEqual(value, previous.Submissions[id]) {
			continue
		}
		fields := map[string]any{"id": id, "activity_id": value.ActivityID, "user_id": value.UserID, "user_name": value.UserName, "publication_id": value.PublicationID, "work_id": value.WorkID, "title": value.Title, "cover_url": value.CoverURL, "status": value.Status, "note": value.Note, "review_note": value.ReviewNote, "average_score": value.AverageScore, "judge_count": value.JudgeCount, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "activity_submissions", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "activity_submissions", "id", fields); err != nil {
			return err
		}
		for _, score := range value.Scores {
			if initial {
				var body []byte
				err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM activity_judge_scores source WHERE submission_id=$1 AND judge_id=$2`, id, score.JudgeID).Scan(&body)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if err == nil {
					var saved map[string]any
					if err := json.Unmarshal(body, &saved); err != nil {
						return err
					}
					if err := compareProjectionFields("activity_judge_scores", saved, map[string]any{"judge_name": score.JudgeName, "score": score.Score, "comment": score.Comment, "created_at": score.CreatedAt, "updated_at": score.UpdatedAt}); err != nil {
						return err
					}
				}
			}
			if _, err := tx.Exec(ctx, `INSERT INTO activity_judge_scores(submission_id,judge_id,judge_name,score,comment,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7)
 ON CONFLICT(submission_id,judge_id) DO UPDATE SET judge_name=EXCLUDED.judge_name,score=EXCLUDED.score,comment=EXCLUDED.comment,updated_at=EXCLUDED.updated_at`, id, score.JudgeID, score.JudgeName, score.Score, score.Comment, score.CreatedAt, score.UpdatedAt); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(current.FAQs) {
		value := current.FAQs[id]
		if value == nil || value.ID != id {
			return errors.New("CMS FAQ is invalid")
		}
		if !initial && projectionEqual(value, previous.FAQs[id]) {
			continue
		}
		fields := map[string]any{"id": id, "category": value.Category, "question": value.Question, "answer": value.Answer, "sort": value.Sort}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "faqs", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "faqs", "id", fields); err != nil {
			return err
		}
	}
	noticeIDs := map[string]bool{}
	for _, key := range sortedIDs(current.Notices) {
		value := current.Notices[key]
		if value == nil || value.ID == "" || noticeIDs[value.ID] {
			return errors.New("CMS notice is invalid")
		}
		noticeIDs[value.ID] = true
		id := value.ID
		if !initial && projectionEqual(value, previous.Notices[key]) {
			continue
		}
		fields := map[string]any{"id": id, "title": value.Title, "body": value.Body, "level": value.Level, "link": value.Link, "created_at": value.CreatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "notices", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "notices", "id", fields); err != nil {
			return err
		}
	}
	feedbackIDs := map[string]bool{}
	for _, key := range sortedIDs(current.Feedback) {
		value := current.Feedback[key]
		if value == nil || value.ID == "" || feedbackIDs[value.ID] || current.Users[value.UserID] == nil {
			return errors.New("CMS feedback ownership is invalid")
		}
		feedbackIDs[value.ID] = true
		id := value.ID
		if initial || !projectionEqual(value, previous.Feedback[key]) {
			fields := map[string]any{"id": id, "user_id": value.UserID, "user_name": value.UserName, "content": value.Content, "contact": value.Contact, "images": value.Images, "status": value.Status, "reply": value.Reply, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
			if initial {
				if err := validateIdentityInitial(ctx, tx, "feedback", id, fields, map[string]any{"user_name": ""}, false); err != nil {
					return err
				}
			}
			if err := upsertDomainFields(ctx, tx, "feedback", "id", fields); err != nil {
				return err
			}
		}
		for index, reply := range value.Replies {
			var body []byte
			err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM feedback_replies source WHERE feedback_id=$1 AND reply_index=$2`, id, index).Scan(&body)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil {
				var saved map[string]any
				if err := json.Unmarshal(body, &saved); err != nil {
					return err
				}
				if err := compareProjectionFields("feedback_replies", saved, map[string]any{"body": reply.Body, "actor_name": reply.ActorName, "created_at": reply.CreatedAt}); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO feedback_replies(feedback_id,reply_index,body,actor_name,created_at) VALUES($1,$2,$3,$4,$5)`, id, index, reply.Body, reply.ActorName, reply.CreatedAt); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(current.Topics) {
		value := current.Topics[id]
		if value == nil || value.ID != id {
			return errors.New("CMS topic is invalid")
		}
		if !initial && projectionEqual(value, previous.Topics[id]) {
			continue
		}
		fields := map[string]any{"id": id, "title": value.Title, "description": value.Description, "cover_url": value.CoverURL, "work_ids": value.WorkIDs, "sort": value.Sort, "enabled": value.Enabled, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "topics", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "topics", "id", fields); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM topic_work_links WHERE topic_id=$1`, id); err != nil {
			return err
		}
		for index, workID := range value.WorkIDs {
			if current.Works[workID] == nil {
				return errors.New("CMS topic references a missing work")
			}
			if _, err := tx.Exec(ctx, `INSERT INTO topic_work_links(topic_id,work_id,sort_order) VALUES($1,$2,$3)`, id, workID, index); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(previous.Topics) {
		if current.Topics[id] != nil {
			continue
		}
		if _, err := tx.Exec(ctx, `DELETE FROM topics WHERE id=$1`, id); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET cms_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func syncArticlePublication(ctx context.Context, tx pgx.Tx, article, previous *cms.Article, initial bool) error {
	live := article.Publication()
	if article.Live != nil && (live == nil || article.Status == "published" || live.Revision > article.CurrentRevision()) {
		return errors.New("CMS article publication is invalid")
	}
	if !initial && projectionEqual(live, previous.Publication()) {
		return nil
	}
	if live == nil {
		_, err := tx.Exec(ctx, `DELETE FROM article_publications WHERE id=$1`, article.ID)
		return err
	}
	tags, err := json.Marshal(live.Tags)
	if err != nil {
		return err
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{
		"created_at": live.CreatedAt, "published_at": live.PublishedAt, "updated_at": live.UpdatedAt,
	}))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO article_publications(id,revision,type,title,slug,summary,content,cover_url,tags,seo_keywords,
			author_name,published_at,created_at,updated_at,source_timestamps)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12,$13,$14,$15::jsonb)
		ON CONFLICT(id) DO UPDATE SET revision=EXCLUDED.revision,type=EXCLUDED.type,title=EXCLUDED.title,slug=EXCLUDED.slug,
			summary=EXCLUDED.summary,content=EXCLUDED.content,cover_url=EXCLUDED.cover_url,tags=EXCLUDED.tags,
			seo_keywords=EXCLUDED.seo_keywords,author_name=EXCLUDED.author_name,published_at=EXCLUDED.published_at,
			created_at=EXCLUDED.created_at,updated_at=EXCLUDED.updated_at,source_timestamps=EXCLUDED.source_timestamps`,
		live.ID, live.Revision, live.Type, live.Title, live.Slug, live.Summary, live.Content, live.CoverURL, string(tags),
		live.SEOKeywords, live.AuthorName, live.PublishedAt, live.CreatedAt, live.UpdatedAt, string(times))
	return err
}
