package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func authorizePublicationAdmin(ctx context.Context, tx pgx.Tx, actor identity.Actor) (identity.Actor, error) {
	return authorizeContentAdmin(ctx, tx, actor, "reviews.write")
}

func authorizeContentAdmin(ctx context.Context, tx pgx.Tx, actor identity.Actor, permission string) (identity.Actor, error) {
	if actor.AdminID == "" || actor.UserID != "" || actor.OrganizationID != "" {
		return actor, apperr.Forbidden("平台管理员身份无效")
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, actor.AdminID, ""); err != nil {
		return actor, err
	}
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM admin_users WHERE id=$1 FOR SHARE`, actor.AdminID).Scan(&id); err != nil {
		return actor, err
	}
	account, _, _, err := readIdentityAdmin(ctx, tx, actor.AdminID)
	if err != nil {
		return actor, err
	}
	if account.Status != identity.StatusActive || permission != "" && !identity.HasAdminPermission(account.Role, permission) {
		return actor, apperr.Forbidden("当前管理员无此内容操作权限")
	}
	if actor.TokenID != "" {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_jti',$1,true)`, actor.TokenID); err != nil {
			return actor, err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM sessions WHERE principal_kind='admin' AND admin_id=$1 AND access_jti=$2 FOR SHARE`, actor.AdminID, actor.TokenID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return actor, apperr.Unauthorized("登录会话已失效，请重新登录")
		} else if err != nil {
			return actor, err
		}
	}
	if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalAdmin); err != nil {
		return actor, err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.platform_read_scope','community',true)`); err != nil {
		return actor, err
	}
	actor.Role, actor.DisplayName = account.Role, account.DisplayName
	return actor, nil
}

func readPublicationReview(ctx context.Context, tx pgx.Tx, id string) (*admin.ReviewItem, error) {
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM publication_reviews r WHERE id=$1 FOR UPDATE`, id).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("审核记录不存在")
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[admin.ReviewItem](body, nil)
	return &value, err
}

func requireSuccessfulPublicationModeration(ctx context.Context, tx pgx.Tx, review admin.ReviewItem, publication editor.Publication) error {
	if review.WorkID != publication.WorkID || review.PublicationID != publication.ID || review.MachineStatus != "" && review.MachineStatus != "succeeded" {
		return apperr.Conflict("该快照的自动内容审核尚未成功完成或对象不一致")
	}
	if review.MachineTaskID == "" {
		if review.MachineStatus != "" {
			return apperr.Conflict("该快照的自动审核缺少原任务，请重新发布")
		}
		return nil
	}
	var passed bool
	if err := tx.QueryRow(ctx, `SELECT COALESCE(status='succeeded' AND capability='moderation' AND work_id=$2 AND owner_id=$5
 AND input->>'systemKind'='publication_moderation' AND input->'parameters'->>'publicationId'=$3
 AND input->'parameters'->>'reviewId'=$4,false) FROM generation_jobs WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, review.MachineTaskID, publication.WorkID, publication.ID, review.ID, publication.AuthorID).Scan(&passed); errors.Is(err, pgx.ErrNoRows) {
		return apperr.Conflict("该快照的原自动审核任务不存在，请重新发布")
	} else if err != nil {
		return err
	} else if !passed {
		return apperr.Conflict("该快照的原自动审核任务未成功或对象不一致，请重新核对")
	}
	return nil
}

func writePublicationReview(ctx context.Context, tx pgx.Tx, value admin.ReviewItem) error {
	fields := map[string]any{"id": value.ID, "publication_id": value.PublicationID, "work_id": value.WorkID, "title": value.Title, "cover_url": value.CoverURL, "author_name": value.AuthorName, "status": value.Status, "risk": value.Risk, "reason": value.Reason, "submitted_at": value.SubmittedAt, "reviewed_at": value.ReviewedAt, "reviewer_name": value.ReviewerName, "machine_status": value.MachineStatus, "machine_task_id": value.MachineTaskID}
	return upsertDomainFields(ctx, tx, "publication_reviews", "id", fields)
}

func retirePublicationReviews(ctx context.Context, tx pgx.Tx, workID, status, reason string, now time.Time) ([]compatibilityPatch, error) {
	values, err := queryDomainRows[admin.ReviewItem](ctx, tx, `SELECT to_jsonb(r) FROM publication_reviews r WHERE work_id=$1 AND status='pending' FOR UPDATE`, nil, workID)
	if err != nil {
		return nil, err
	}
	patches := []compatibilityPatch{}
	for _, value := range values {
		value.Status, value.Reason, value.ReviewedAt = status, reason, &now
		if value.MachineTaskID != "" {
			job, err := cancelPublicationModerationJob(ctx, tx, value, now)
			if err != nil {
				return nil, err
			}
			if job != nil {
				value.MachineStatus = job.Status
				patches = append(patches, compatibilityPatch{Path: []string{"jobsById", job.ID}, Value: job, CreateParent: true})
			}
		}
		if err := writePublicationReview(ctx, tx, value); err != nil {
			return nil, err
		}
		key, err := publicationCompatibilityKey(ctx, tx, "reviews", value.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			key = value.ID
		} else if err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"reviews", key}, Value: value, CreateParent: true})
	}
	return patches, nil
}

func setPublicationStatus(ctx context.Context, tx pgx.Tx, id, status, note string, publishedAt *time.Time) error {
	metadata, err := json.Marshal(timestampsFromFields(map[string]any{"published_at": publishedAt}))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE publications SET status=$2,review_note=$3,published_at=$4,source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($5::jsonb->'values')) WHERE id=$1`, id, status, note, publishedAt, string(metadata))
	return err
}
