package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func moderationWorkSource(ctx context.Context, tx pgx.Tx, actor identity.Actor, workID string) (*content.Work, *identity.User, []editor.Publication, error) {
	if err := publicationCommandScope(ctx, tx, "admin", actor.AdminID, workID); err != nil {
		return nil, nil, nil, err
	}
	var ownerID, id string
	if err := tx.QueryRow(ctx, `SELECT owner_id FROM works WHERE id=$1 AND deleted_at IS NULL`, workID).Scan(&ownerID); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, apperr.NotFound("作品不存在或已删除")
	} else if err != nil {
		return nil, nil, nil, err
	}
	if err := setOwnerContext(ctx, tx, ownerID, ""); err != nil {
		return nil, nil, nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR SHARE`, ownerID).Scan(&id); err != nil {
		return nil, nil, nil, err
	}
	user, _, _, err := readIdentityUser(ctx, tx, ownerID)
	if err != nil {
		return nil, nil, nil, err
	}
	work, err := scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 FOR UPDATE OF w`, workID))
	if err != nil {
		return nil, nil, nil, err
	}
	if err := setOwnerContext(ctx, tx, ownerID, user.OrganizationID); err != nil {
		return nil, nil, nil, err
	}
	publications, err := currentPublicationRows(ctx, tx, workID)
	return &work, user, publications, err
}

func requireRestoreReview(ctx context.Context, tx pgx.Tx, user *identity.User, target editor.Publication, now time.Time) error {
	if _, err := publicationRights(ctx, tx, user, now); err != nil {
		return err
	}
	risk, reason := community.PublicationRisk(*user, community.PublicationText(target))
	if (user.Minor || user.KidMode) && ai.ModerationRiskRank(risk) >= ai.ModerationRiskRank("high") {
		return apperr.Forbidden("儿童安全审核未通过：" + reason)
	}
	reviews, err := queryDomainRows[admin.ReviewItem](ctx, tx, `SELECT to_jsonb(r) FROM publication_reviews r WHERE publication_id=$1 FOR SHARE`, nil, target.ID)
	if err != nil {
		return err
	}
	for _, review := range reviews {
		if review.Status != "approved" || review.Risk == "blocked" {
			return apperr.Conflict("原快照未通过有效审核，请作者重新发布")
		}
		if err := requireSuccessfulPublicationModeration(ctx, tx, review, target); err != nil {
			return err
		}
	}
	references, err := preparePublicationMedia(ctx, tx, user, target)
	if err != nil {
		return err
	}
	return addPublicationMediaReferences(ctx, tx, user, target, references)
}

func applyWorkModeration(ctx context.Context, tx pgx.Tx, actor identity.Actor, input community.ModerationCommand, now time.Time) (*content.Work, []compatibilityPatch, []string, error) {
	current, user, publications, err := moderationWorkSource(ctx, tx, actor, input.WorkID)
	if err != nil {
		return nil, nil, nil, err
	}
	work, updates, targetID, err := community.PrepareWorkModeration(*current, publications, input, now)
	if err != nil {
		return nil, nil, nil, err
	}
	patches := []compatibilityPatch{}
	if input.Operation == "restore" {
		if err := requireRestoreReview(ctx, tx, user, updates[0], now); err != nil {
			return nil, nil, nil, err
		}
	} else {
		patches, err = retirePublicationReviews(ctx, tx, work.ID, "canceled", input.Reason, work.UpdatedAt)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	for _, publication := range updates {
		if err := setPublicationStatus(ctx, tx, publication.ID, publication.Status, publication.ReviewNote, publication.PublishedAt); err != nil {
			return nil, nil, nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"publications", publication.ID}, Value: publication, CreateParent: true})
	}
	if err := markWorkPublicationState(ctx, tx, work, work.Status, work.PublishedAt, work.UpdatedAt); err != nil {
		return nil, nil, nil, err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"works", work.ID}, Value: work, CreateParent: true})
	title, body, link, action := "作品已被下架", "《"+work.Title+"》已下架："+input.Reason, "/works", "admin.work.takedown"
	if input.Operation == "restore" {
		title, body, link, action = "作品已恢复公开", "《"+work.Title+"》已重新上架。", "/read/"+targetID, "admin.work.restore"
	} else if input.Operation == "report_takedown" {
		title, action = "作品已下架", "admin.work.report_takedown"
	}
	notifications, err := moderationNotification(ctx, tx, work.OwnerID, "review", title, body, link, work.UpdatedAt)
	if err != nil {
		return nil, nil, nil, err
	}
	audit, err := moderationAudit(ctx, tx, actor, action, "work", work.ID, title+"《"+work.Title+"》："+input.Reason, map[string]any{"status": current.Status}, map[string]any{"status": work.Status, "reason": input.Reason, "publicationId": targetID}, work.UpdatedAt)
	if err != nil {
		return nil, nil, nil, err
	}
	patches = append(patches, notifications...)
	patches = append(patches, audit)
	return work, patches, []string{work.OwnerID}, nil
}
