package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func publicationRights(ctx context.Context, tx pgx.Tx, user *identity.User, now time.Time) (*identity.Organization, error) {
	var organization *identity.Organization
	if user.OrganizationID != "" {
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM organizations WHERE id=$1 FOR SHARE`, user.OrganizationID).Scan(&id); err != nil {
			return nil, err
		}
		value, _, err := readIdentityOrganization(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		organization = value
	}
	var consent *identity.GuardianConsent
	if user.Minor || user.KidMode {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(g) FROM guardian_consents g WHERE minor_user_id=$1 AND status='active' AND expires_at>$2 FOR SHARE`, user.ID, now).Scan(&body); err == nil {
			value, err := decodeDomainRow[identity.GuardianConsent](body, nil)
			if err != nil {
				return nil, err
			}
			consent = &value
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	var policy *identity.MinorPolicy
	if organization != nil {
		policy = organization.MinorPolicy
	}
	return organization, community.RequirePublicationRights(*user, consent, policy, now)
}

func publicationProcessingRights(ctx context.Context, tx pgx.Tx, user *identity.User, now time.Time) error {
	if !user.Minor && !user.KidMode {
		return nil
	}
	var permitted bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM guardian_consents WHERE minor_user_id=$1 AND status='active' AND expires_at>$2 AND scopes@>'["data_processing"]'::jsonb)`, user.ID, now).Scan(&permitted); err != nil {
		return err
	}
	if !permitted {
		return apperr.Forbidden("监护人尚未授权自动内容审核所需的数据处理")
	}
	return nil
}

func preparePublicationInTx(ctx context.Context, tx pgx.Tx, user *identity.User, work *content.Work, input community.PublicationOptions, machineRequired bool, now time.Time) (*community.PreparedPublication, *identity.Organization, error) {
	organization, err := publicationRights(ctx, tx, user, now)
	if err != nil {
		return nil, nil, err
	}
	if machineRequired {
		if err := publicationProcessingRights(ctx, tx, user, now); err != nil {
			return nil, nil, err
		}
	}
	var document editor.Document
	var title, summary, kind, extraText string
	var duration float64
	switch work.Type {
	case content.WorkTypeBook:
		document, err = loadCommandDocument(ctx, tx, work.ID)
		if err != nil {
			return nil, nil, err
		}
		var book content.Book
		err := tx.QueryRow(ctx, `SELECT story,synopsis,moral FROM books WHERE work_id=$1 FOR SHARE`, work.ID).Scan(&book.Story, &book.Synopsis, &book.Moral)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, err
		}
		extraText = strings.Join([]string{work.Title, work.Subtitle, book.Story, book.Synopsis, book.Moral}, " ")
		title, summary, kind = document.Meta.Title, community.BookPublicationSummary(&book, document), "book"
	case content.WorkTypeVideo:
		var id string
		if err := tx.QueryRow(ctx, `SELECT work_id FROM video_projects WHERE work_id=$1 FOR SHARE`, work.ID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, apperr.BadRequest("请先完成视频项目")
		} else if err != nil {
			return nil, nil, err
		}
		project, err := loadVideoProjectInTx(ctx, tx, user.ID, work.ID)
		if err != nil {
			return nil, nil, err
		}
		if project == nil || len(project.Shots) == 0 || project.AgreementAcceptedAt == nil {
			return nil, nil, apperr.BadRequest("请先同意视频协议并完成至少一个镜头")
		}
		pages := []editor.Page{}
		texts := []string{project.Script, project.Summary, project.Moral}
		for index, shot := range project.Shots {
			narration := shot.Subtitle
			if narration == "" {
				narration = shot.Narration
			}
			pages = append(pages, editor.Page{ID: shot.ID, Index: index, Kind: "video_shot", Ratio: project.Ratio, Background: shot.ImageURL, BackgroundColor: "#141426", Narration: narration, Objects: []editor.CanvasObject{}})
			texts = append(texts, shot.Title, shot.Narration, shot.Subtitle)
		}
		document = editor.Document{SchemaVersion: 1, WorkID: work.ID, Revision: 1, Meta: editor.Meta{Title: work.Title, Author: user.Nickname, Style: work.Style, Ratio: project.Ratio, Language: work.Language}, Pages: pages, UpdatedAt: now}
		title, summary, kind, duration = project.CoverTitle, project.Summary, "video", project.Duration
		if title == "" {
			title = work.Title
		}
		if summary == "" {
			summary = project.Script
			if len([]rune(summary)) > 160 {
				summary = string([]rune(summary)[:160]) + "…"
			}
		}
		extraText = strings.Join(texts, " ")
	case content.WorkTypeCard:
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM card_sets WHERE work_id=$1 FOR SHARE`, work.ID).Scan(&id); err != nil {
			return nil, nil, err
		}
		project, err := loadCardProjectInTx(ctx, tx, user.ID, work.ID)
		if err != nil {
			return nil, nil, err
		}
		if project == nil || len(project.Cards) == 0 {
			return nil, nil, apperr.BadRequest("请先完成至少一张卡牌")
		}
		document = community.CardPublicationDocument(*work, *user, *project, now, idgen.New)
		title, summary, kind = work.Title, project.Set.Description, "card"
		texts := []string{project.Set.Name, project.Set.Description}
		for _, card := range project.Cards {
			texts = append(texts, card.Name, card.Title, card.SkillDescription, card.Backstory, card.BackText)
		}
		extraText = strings.Join(texts, " ")
	default:
		return nil, nil, apperr.BadRequest("当前作品类型暂不支持发布")
	}
	if err := community.CheckPublicationVersion(*work, &document, input); err != nil {
		return nil, nil, err
	}
	prepared, err := community.PreparePublication(*work, *user, document, title, summary, kind, duration, extraText, machineRequired, now, idgen.New)
	return prepared, organization, err
}

func currentPublicationRows(ctx context.Context, tx pgx.Tx, workID string) ([]editor.Publication, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM publications WHERE work_id=$1 ORDER BY id FOR UPDATE`, workID)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	result := []editor.Publication{}
	for _, id := range ids {
		value, _, err := loadPublicationSnapshot(ctx, tx, id, false)
		if err != nil {
			return nil, err
		}
		result = append(result, *value)
	}
	return result, nil
}

func publicationCompatibilityKey(ctx context.Context, tx pgx.Tx, collection, id string) (string, error) {
	var key string
	err := tx.QueryRow(ctx, `SELECT c.key FROM application_state a,LATERAL jsonb_each(a.payload->$2) c WHERE a.id=$1 AND c.value->>'id'=$3`, applicationStateID, collection, id).Scan(&key)
	return key, err
}

func markWorkPublicationState(ctx context.Context, tx pgx.Tx, work *content.Work, status string, publishedAt *time.Time, now time.Time) error {
	metadata, err := json.Marshal(timestampsFromFields(map[string]any{"updated_at": now, "published_at": publishedAt}))
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE works SET status=$2,published_at=$3,updated_at=$4,source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($5::jsonb->'values')) WHERE id=$1`, work.ID, status, publishedAt, now, string(metadata)); err != nil {
		return err
	}
	work.Status, work.PublishedAt, work.UpdatedAt = status, publishedAt, now
	return nil
}
