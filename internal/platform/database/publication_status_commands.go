package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
	"github.com/jackc/pgx/v5"
)

func (s *StateStore) UnpublishWorkCommand(ctx context.Context, actor identity.Actor, workID string, options community.PublicationOptions) (*community.PublicationCommandResult, error) {
	options, err := community.NormalizePublicationOptions(options)
	if err != nil {
		return nil, err
	}
	digest, err := publicationCommandDigest(struct {
		WorkID  string
		Options community.PublicationOptions
	}{workID, options})
	if err != nil {
		return nil, err
	}
	key := options.RequestKey
	if key == "" {
		key = idgen.New("unpublish")
	}
	var result *community.PublicationCommandResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		user, work, err := authorizeDocumentCommand(ctx, tx, actor, workID)
		if err != nil {
			return nil, err
		}
		if err := publicationCommandScope(ctx, tx, "user", user.ID, workID); err != nil {
			return nil, err
		}
		if saved, err := loadPublicationReceipt(ctx, tx, "user", user.ID, key); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.WorkID != workID || saved.Operation != "unpublish" || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他发布操作，请查询原结果")
			}
			result = &saved.PublicationCommandResult
			return nil, nil
		}
		var expectedDocument *editor.Document
		if options.ExpectedRevision != nil {
			value, err := loadCommandDocument(ctx, tx, work.ID)
			if err != nil {
				return nil, err
			}
			expectedDocument = &value
		}
		if err := community.CheckPublicationVersion(*work, expectedDocument, options); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, err
		}
		publications, err := currentPublicationRows(ctx, tx, workID)
		if err != nil {
			return nil, err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return nil, err
		}
		now = timestamp.Next(work.UpdatedAt, now)
		patches, err := retirePublicationReviews(ctx, tx, workID, "canceled", "作者已撤回发布", now)
		if err != nil {
			return nil, err
		}
		for _, publication := range publications {
			if publication.Status == content.StatusPublished || publication.Status == content.StatusPending {
				publication.Status = "unpublished"
				if err := setPublicationStatus(ctx, tx, publication.ID, publication.Status, publication.ReviewNote, publication.PublishedAt); err != nil {
					return nil, err
				}
				patches = append(patches, compatibilityPatch{Path: []string{"publications", publication.ID}, Value: publication, CreateParent: true})
			}
		}
		if err := markWorkPublicationState(ctx, tx, work, content.StatusDraft, nil, now); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"works", workID}, Value: work})
		result = &community.PublicationCommandResult{RequestKey: key, WorkID: workID, Operation: "unpublish", Status: content.StatusDraft, UpdatedAt: now}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
			return nil, err
		}
		return finishPublicationCommand(ctx, tx, *result, "user", user.ID, digest, patches)
	})
	return result, err
}

func (s *StateStore) ReviewPublicationCommand(ctx context.Context, actor identity.Actor, reviewID string, approve bool, input community.ReviewInput) (*community.PublicationCommandResult, error) {
	options, err := community.NormalizePublicationOptions(community.PublicationOptions{RequestKey: input.RequestKey})
	if err != nil {
		return nil, err
	}
	input.RequestKey = options.RequestKey
	reason := input.Reason
	operation := "reject"
	if approve {
		reason, operation = input.Note, "approve"
	}
	reason, err = identity.AdministrationReason(reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if approve {
		input.Note = reason
	} else {
		input.Reason = reason
	}
	digest, err := publicationCommandDigest(struct {
		ReviewID, Operation string
		Input               community.ReviewInput
	}{reviewID, operation, input})
	if err != nil {
		return nil, err
	}
	key := input.RequestKey
	if key == "" {
		key = idgen.New("review")
	}
	var result *community.PublicationCommandResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		actor, err = authorizePublicationAdmin(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		review, err := readPublicationReview(ctx, tx, reviewID)
		if err != nil {
			return nil, err
		}
		if err := publicationCommandScope(ctx, tx, "admin", actor.AdminID, review.WorkID); err != nil {
			return nil, err
		}
		var ownerID string
		if err := tx.QueryRow(ctx, `SELECT owner_id FROM works WHERE id=$1 AND deleted_at IS NULL`, review.WorkID).Scan(&ownerID); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("作品不存在或已删除")
		} else if err != nil {
			return nil, err
		}
		if err := setOwnerContext(ctx, tx, ownerID, ""); err != nil {
			return nil, err
		}
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR SHARE`, ownerID).Scan(&id); err != nil {
			return nil, err
		}
		user, _, _, err := readIdentityUser(ctx, tx, ownerID)
		if err != nil {
			return nil, err
		}
		work, err := scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 FOR UPDATE OF w`, review.WorkID))
		if err != nil {
			return nil, err
		}
		if err := setOwnerContext(ctx, tx, ownerID, user.OrganizationID); err != nil {
			return nil, err
		}
		if err := publicationCommandScope(ctx, tx, "admin", actor.AdminID, work.ID); err != nil {
			return nil, err
		}
		if saved, err := loadPublicationReceipt(ctx, tx, "admin", actor.AdminID, key); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.WorkID != work.ID || saved.Operation != operation || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他审核操作，请查询原结果")
			}
			result = &saved.PublicationCommandResult
			return nil, nil
		}
		publications, err := currentPublicationRows(ctx, tx, work.ID)
		if err != nil {
			return nil, err
		}
		var publication, latest *editor.Publication
		for i := range publications {
			value := &publications[i]
			if latest == nil || value.CreatedAt.After(latest.CreatedAt) || value.CreatedAt.Equal(latest.CreatedAt) && value.ID > latest.ID {
				latest = value
			}
			if value.ID == review.PublicationID {
				publication = value
			}
		}
		if publication == nil || latest == nil {
			return nil, apperr.NotFound("发布快照不存在")
		}
		if input.PublicationID != "" && input.PublicationID != publication.ID {
			return nil, apperr.Conflict("当前审核对象与已预览快照不一致")
		}
		if err := community.ReviewReady(*review, *publication, work, latest.ID); err != nil {
			return nil, err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return nil, err
		}
		now = timestamp.Next(work.UpdatedAt, now)
		patches := []compatibilityPatch{}
		if approve {
			if review.MachineStatus != "" && review.MachineStatus != "succeeded" {
				return nil, apperr.Conflict("该快照的自动内容审核尚未成功完成，暂不能批准")
			}
			if review.MachineTaskID != "" {
				var succeeded bool
				if err := tx.QueryRow(ctx, `SELECT status='succeeded' FROM generation_jobs WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, review.MachineTaskID).Scan(&succeeded); err != nil || !succeeded {
					return nil, apperr.Conflict("该快照的自动内容审核任务未成功，请重新核对")
				}
			}
			if _, err := publicationRights(ctx, tx, user, now); err != nil {
				return nil, err
			}
			if _, err := preparePublicationMedia(ctx, tx, user, *publication); err != nil {
				return nil, err
			}
			for _, prior := range publications {
				if prior.ID != publication.ID && prior.Status == content.StatusPublished {
					prior.Status = "superseded"
					if err := setPublicationStatus(ctx, tx, prior.ID, prior.Status, prior.ReviewNote, prior.PublishedAt); err != nil {
						return nil, err
					}
					patches = append(patches, compatibilityPatch{Path: []string{"publications", prior.ID}, Value: prior, CreateParent: true})
				}
			}
			review.Status, publication.Status, publication.PublishedAt = "approved", content.StatusPublished, &now
		} else {
			review.Status, publication.Status = "rejected", content.StatusRejected
			if review.MachineTaskID != "" {
				job, err := cancelPublicationModerationJob(ctx, tx, review.MachineTaskID, now)
				if err != nil {
					return nil, err
				}
				if job != nil {
					review.MachineStatus = job.Status
					patches = append(patches, compatibilityPatch{Path: []string{"jobsById", job.ID}, Value: job, CreateParent: true})
				}
			}
		}
		review.Reason, review.ReviewedAt, review.ReviewerName = reason, &now, actor.DisplayName
		publication.ReviewNote = reason
		if err := writePublicationReview(ctx, tx, *review); err != nil {
			return nil, err
		}
		if err := setPublicationStatus(ctx, tx, publication.ID, publication.Status, reason, publication.PublishedAt); err != nil {
			return nil, err
		}
		publishedAt := work.PublishedAt
		if approve {
			publishedAt = &now
		}
		if err := markWorkPublicationState(ctx, tx, &work, publication.Status, publishedAt, now); err != nil {
			return nil, err
		}
		title, body, link, summary := "作品审核未通过", "原因："+reason, "/works", "驳回《"+publication.Title+"》："+reason
		if approve {
			title, body, link, summary = "作品审核通过", "《"+publication.Title+"》已经在广场发布。", "/read/"+publication.ID, "审核通过《"+publication.Title+"》"
		}
		notification, err := publicationNotification(ctx, tx, ownerID, title, body, link, now)
		if err != nil {
			return nil, err
		}
		audit, err := publicationAudit(ctx, tx, actor, "admin.review."+operation, publication.ID, summary, now)
		if err != nil {
			return nil, err
		}
		reviewKey, err := publicationCompatibilityKey(ctx, tx, "reviews", review.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			reviewKey = review.ID
		} else if err != nil {
			return nil, err
		}
		patches = append(patches, notification, audit,
			compatibilityPatch{Path: []string{"reviews", reviewKey}, Value: review, CreateParent: true},
			compatibilityPatch{Path: []string{"publications", publication.ID}, Value: publication, CreateParent: true},
			compatibilityPatch{Path: []string{"works", work.ID}, Value: work})
		result = &community.PublicationCommandResult{RequestKey: key, WorkID: work.ID, Operation: operation, Status: publication.Status, UpdatedAt: now, Publication: publication, Review: review}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalAdmin); err != nil {
			return nil, err
		}
		return finishPublicationCommand(ctx, tx, *result, "admin", actor.AdminID, digest, patches)
	})
	return result, err
}

func (s *StateStore) LoadPublicationCommand(ctx context.Context, actor identity.Actor, workID, requestKey string) (*community.PublicationCommandResult, error) {
	options, err := community.NormalizePublicationOptions(community.PublicationOptions{RequestKey: requestKey})
	if err != nil || options.RequestKey == "" {
		return nil, apperr.BadRequest("请提供有效的原请求标识")
	}
	var result *community.PublicationCommandResult
	read := func(tx pgx.Tx, kind, subject string) error {
		if kind == "user" {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_command_actor',$1,true),set_config('app.editor_command_work',$2,true)`, subject, workID); err != nil {
				return err
			}
			var owner string
			if err := tx.QueryRow(ctx, `SELECT owner_id FROM works WHERE id=$1 AND deleted_at IS NULL`, workID).Scan(&owner); errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound("作品不存在或已删除")
			} else if err != nil {
				return err
			}
			if owner != subject {
				return apperr.Forbidden("无权读取该作品发布操作")
			}
		}
		stored, err := loadPublicationReceipt(ctx, tx, kind, subject, options.RequestKey)
		if err != nil {
			return err
		}
		if stored != nil {
			if stored.WorkID != workID {
				return apperr.Conflict("原请求标识属于另一作品")
			}
			result = &stored.PublicationCommandResult
		}
		return nil
	}
	if actor.AdminID != "" {
		err = s.readPlatform(ctx, actor, "community", "reviews.write", func(tx pgx.Tx, _ identity.Admin) error { return read(tx, "admin", actor.AdminID) })
	} else {
		err = s.readUser(ctx, actor, func(tx pgx.Tx) error { return read(tx, "user", actor.UserID) })
	}
	return result, err
}
