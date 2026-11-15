package database

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func (s *StateStore) LoadUserActivitySignups(ctx context.Context, actor identity.Actor) ([]cms.ActivitySignup, error) {
	var result []cms.ActivitySignup
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[cms.ActivitySignup](ctx, tx, `SELECT to_jsonb(a) FROM activity_signups a WHERE user_id=$1`, nil, actor.UserID)
		if err == nil {
			sort.Slice(result, func(i, j int) bool {
				a, b := result[i], result[j]
				return a.CreatedAt.After(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID
			})
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadCompetition(ctx context.Context, actor identity.Actor, activityID string) (*cms.CompetitionView, error) {
	result := &cms.CompetitionView{Leaderboard: []cms.ActivityLeaderboardEntry{}}
	query := func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.activity_competition_read','1',true)`); err != nil {
			return err
		}
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(a) FROM activities a WHERE id=$1 AND status='published'`, activityID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("活动不存在")
		} else if err != nil {
			return err
		}
		activity, err := decodeDomainRow[cms.Activity](body, nil)
		if err != nil {
			return err
		}
		result.Activity = activity
		if actor.UserID != "" {
			rows, err := queryDomainRows[cms.ActivitySubmission](ctx, tx, `SELECT to_jsonb(s)||jsonb_build_object('scores',COALESCE((SELECT jsonb_agg(jsonb_build_object('judgeId',j.judge_id,'judgeName',j.judge_name,'score',j.score,'comment',j.comment,'createdAt',j.created_at,'updatedAt',j.updated_at) ORDER BY j.created_at,j.judge_id) FROM activity_judge_scores j WHERE j.submission_id=s.id),'[]'::jsonb)) FROM activity_submissions s WHERE activity_id=$1 AND user_id=$2`, nil, activityID, actor.UserID)
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				result.Submission = &rows[0]
			}
		}
		rows, err := queryDomainRows[struct {
			ID            string    `json:"id"`
			PublicationID string    `json:"publicationId"`
			UserName      string    `json:"userName"`
			Title         string    `json:"title"`
			CoverURL      string    `json:"coverUrl"`
			AverageScore  float64   `json:"averageScore"`
			JudgeCount    int       `json:"judgeCount"`
			CreatedAt     time.Time `json:"createdAt"`
		}](ctx, tx, `SELECT jsonb_build_object('id',s.id,'publicationId',s.publication_id,'userName',s.user_name,'title',s.title,'coverUrl',s.cover_url,'averageScore',s.average_score,'judgeCount',s.judge_count,'createdAt',s.created_at,'source_timestamps',s.source_timestamps) FROM activity_submissions s JOIN publications p ON p.id=s.publication_id AND p.author_id=s.user_id AND p.work_id=s.work_id JOIN works w ON w.id=p.work_id AND w.owner_id=p.author_id WHERE s.activity_id=$1 AND s.status='approved' AND s.judge_count>0 AND p.status='published' AND NOT p.work_deleted AND w.deleted_at IS NULL`, nil, activityID)
		if err != nil {
			return err
		}
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a.AverageScore != b.AverageScore {
				return a.AverageScore > b.AverageScore
			}
			if a.JudgeCount != b.JudgeCount {
				return a.JudgeCount > b.JudgeCount
			}
			return a.CreatedAt.Before(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID
		})
		for i, row := range rows {
			result.Leaderboard = append(result.Leaderboard, cms.ActivityLeaderboardEntry{Rank: i + 1, SubmissionID: row.ID, PublicationID: row.PublicationID, UserName: row.UserName, Title: row.Title, CoverURL: row.CoverURL, AverageScore: row.AverageScore, JudgeCount: row.JudgeCount})
		}
		return nil
	}
	var err error
	if actor.UserID != "" {
		err = s.readUser(ctx, actor, query)
	} else {
		err = s.readIdentity(ctx, func(tx pgx.Tx) error {
			if err := setOwnerContext(ctx, tx, "", ""); err != nil {
				return err
			}
			return query(tx)
		})
	}
	return result, err
}
