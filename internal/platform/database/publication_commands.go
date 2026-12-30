package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

var _ community.PublicationCommands = (*StateStore)(nil)

func publicationCommandDigest(value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}

func publicationCommandScope(ctx context.Context, tx pgx.Tx, kind, actor, workID string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('app.publication_command_actor',$1,true),set_config('app.publication_command_kind',$2,true),set_config('app.editor_command_work',$3,true)`, actor, kind, workID)
	return err
}

func finishPublicationCommand(ctx context.Context, tx pgx.Tx, result community.PublicationCommandResult, kind, actor, digest string, patches []compatibilityPatch) ([]compatibilityPatch, error) {
	stored := community.StoredPublicationCommand{PublicationCommandResult: result, PrincipalKind: kind, ActorID: actor, Digest: digest}
	if err := insertPublicationReceipt(ctx, tx, stored); err != nil {
		return nil, err
	}
	key := kind + ":" + actor + ":" + result.RequestKey
	return append(patches, compatibilityPatch{Path: []string{"publicationCommands", key}, Value: stored, CreateParent: true}), nil
}

func (s *StateStore) PublishWorkCommand(ctx context.Context, actor identity.Actor, workID string, options community.PublicationOptions, machineRequired bool) (*community.PublicationCommandResult, error) {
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
		key = idgen.New("publish")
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
			if saved.WorkID != workID || saved.Operation != "publish" || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他发布操作，请查询原结果")
			}
			result = &saved.PublicationCommandResult
			return nil, nil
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
		prepared, organization, err := preparePublicationInTx(ctx, tx, user, work, options, machineRequired, now)
		if err != nil {
			return nil, err
		}
		if options.RequestKey == "" {
			for _, existing := range publications {
				if existing.Status == content.StatusPending && samePendingPublication(existing, prepared.Publication) {
					var priorKey string
					if err := tx.QueryRow(ctx, `SELECT request_key FROM publication_command_receipts WHERE principal_kind='user' AND actor_id=$1 AND operation='publish' AND result->'publication'->>'id'=$2`, user.ID, existing.ID).Scan(&priorKey); err == nil {
						saved, err := loadPublicationReceipt(ctx, tx, "user", user.ID, priorKey)
						if err != nil {
							return nil, err
						}
						result = &saved.PublicationCommandResult
						return nil, nil
					} else if !errors.Is(err, pgx.ErrNoRows) {
						return nil, err
					}
				}
			}
		}
		mediaReferences, err := preparePublicationMedia(ctx, tx, user, prepared.Publication)
		if err != nil {
			return nil, err
		}
		patches, err := retirePublicationReviews(ctx, tx, workID, "superseded", "作者已提交新的发布快照", now)
		if err != nil {
			return nil, err
		}
		for _, prior := range publications {
			if prior.Status == content.StatusPending {
				prior.Status = "superseded"
				if err := setPublicationStatus(ctx, tx, prior.ID, prior.Status, prior.ReviewNote, prior.PublishedAt); err != nil {
					return nil, err
				}
				patches = append(patches, compatibilityPatch{Path: []string{"publications", prior.ID}, Value: prior, CreateParent: true})
			}
		}
		historyPatches, err := commitEditorDocumentChange(ctx, tx, user, work, prepared.Revision.Document, prepared.Revision, false)
		if err != nil {
			return nil, err
		}
		patches = append(patches, historyPatches...)
		anchors := communityProjection{Publications: map[string]*editor.Publication{}, identityProjection: identityProjection{}}
		anchors.Users = map[string]*identity.User{user.ID: user}
		anchors.Works = map[string]*content.Work{work.ID: work}
		anchors.Organizations = map[string]*identity.Organization{}
		if organization != nil {
			anchors.Organizations[organization.ID] = organization
		}
		anchors.Series = map[string]*content.Series{}
		if work.SeriesID != "" {
			var owner string
			if err := tx.QueryRow(ctx, `SELECT owner_id FROM series WHERE id=$1`, work.SeriesID).Scan(&owner); err != nil {
				return nil, err
			}
			if owner != user.ID {
				return nil, apperr.Forbidden("作品系列不属于当前作者")
			}
			anchors.Series[work.SeriesID] = &content.Series{ID: work.SeriesID}
		}
		fields, err := publicationFields(prepared.Publication, anchors)
		if err != nil {
			return nil, err
		}
		if err := upsertDomainFields(ctx, tx, "publications", "id", fields); err != nil {
			return nil, err
		}
		for index, page := range prepared.Publication.Pages {
			body, err := json.Marshal(page)
			if err != nil {
				return nil, err
			}
			objects, err := json.Marshal(page.Objects)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO publication_pages(publication_id,page_id,page_index,kind,ratio,background_url,narration,objects,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb)`, prepared.Publication.ID, page.ID, index, page.Kind, page.Ratio, page.Background, page.Narration, string(objects), string(body)); err != nil {
				return nil, err
			}
		}
		if err := addPublicationMediaReferences(ctx, tx, user, prepared.Publication, mediaReferences); err != nil {
			return nil, err
		}
		if machineRequired {
			job, err := enqueuePublicationModeration(ctx, tx, actor, prepared, now)
			if err != nil {
				return nil, err
			}
			prepared.Review.MachineTaskID = job.ID
			patches = append(patches, compatibilityPatch{Path: []string{"jobsById", job.ID}, Value: job, CreateParent: true})
		}
		if err := writePublicationReview(ctx, tx, prepared.Review); err != nil {
			return nil, err
		}
		if err := markWorkPublicationState(ctx, tx, work, content.StatusPending, work.PublishedAt, now); err != nil {
			return nil, err
		}
		notification, err := publicationNotification(ctx, tx, user.ID, "作品已提交审核", "审核通过后即可在广场展示。", "/works", now)
		if err != nil {
			return nil, err
		}
		event, err := publicationUserEvent(ctx, tx, user.ID, "publish", work.Type, now)
		if err != nil {
			return nil, err
		}
		patches = append(patches, notification, event,
			compatibilityPatch{Path: []string{"publications", prepared.Publication.ID}, Value: prepared.Publication, CreateParent: true},
			compatibilityPatch{Path: []string{"reviews", prepared.Review.ID}, Value: prepared.Review, CreateParent: true},
			compatibilityPatch{Path: []string{"works", workID}, Value: work})
		result = &community.PublicationCommandResult{RequestKey: key, WorkID: workID, Operation: "publish", Status: content.StatusPending, UpdatedAt: now, Publication: &prepared.Publication, Review: &prepared.Review, TaskID: prepared.Review.MachineTaskID, Message: "作品已提交审核，审核通过后将自动发布"}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
			return nil, err
		}
		return finishPublicationCommand(ctx, tx, *result, "user", user.ID, digest, patches)
	})
	return result, err
}

func samePendingPublication(a, b editor.Publication) bool {
	a.ID, b.ID, a.RevisionID, b.RevisionID = "", "", "", ""
	a.CreatedAt, b.CreatedAt = time.Time{}, time.Time{}
	a = publicationContent(a)
	b = publicationContent(b)
	if a.Kind == "card" && b.Kind == "card" {
		for _, value := range []*editor.Publication{&a, &b} {
			body, _ := json.Marshal(value.Pages)
			var pages []editor.Page
			_ = json.Unmarshal(body, &pages)
			for i := range pages {
				for j := range pages[i].Objects {
					pages[i].Objects[j].ID = ""
				}
			}
			value.Pages = pages
		}
	}
	return projectionEqual(a, b)
}
