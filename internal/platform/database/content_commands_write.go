package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
)

func writeContentCommandFields(ctx context.Context, tx pgx.Tx, table, key string, fields map[string]any) error {
	if table != "works" && table != "series" && table != "books" {
		return errors.New("unsupported content command table")
	}
	if table == "works" || table == "series" {
		addSourceTimestamps(table, fields)
	}
	columns := sortedIDs(fields)
	names, values, updates, args := []string{}, []string{}, []string{}, []any{}
	for index, name := range columns {
		quoted := pgx.Identifier{name}.Sanitize()
		names, values = append(names, quoted), append(values, fmt.Sprintf("$%d", index+1))
		value := fields[name]
		if name == "tags" || name == "work_order" || name == "source_timestamps" {
			body, err := json.Marshal(value)
			if err != nil {
				return err
			}
			value = json.RawMessage(body)
		}
		args = append(args, value)
		if name != key && name != "created_at" && name != "owner_id" && name != "type" {
			if name == "source_timestamps" {
				updates = append(updates, `source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(`+pgx.Identifier{table}.Sanitize()+`.source_timestamps->'values','{}'::jsonb)||(EXCLUDED.source_timestamps->'values'))`)
			} else {
				updates = append(updates, quoted+"=EXCLUDED."+quoted)
			}
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO `+pgx.Identifier{table}.Sanitize()+`(`+strings.Join(names, ",")+`) VALUES(`+strings.Join(values, ",")+`) ON CONFLICT(`+pgx.Identifier{key}.Sanitize()+`) DO UPDATE SET `+strings.Join(updates, ","), args...)
	return err
}

func writeContentCommandWork(ctx context.Context, tx pgx.Tx, value content.Work) error {
	return writeContentCommandFields(ctx, tx, "works", "id", map[string]any{"id": value.ID, "owner_id": value.OwnerID, "type": value.Type, "title": value.Title, "subtitle": value.Subtitle, "cover_url": value.CoverURL, "style": value.Style, "ratio": value.Ratio, "language": value.Language, "age_range": value.AgeRange, "tags": value.Tags, "status": value.Status, "series_id": nullableValue(value.SeriesID), "page_count": value.PageCount, "like_count": value.LikeCount, "favorite_count": value.FavoriteCount, "view_count": value.ViewCount, "published_at": value.PublishedAt, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "deleted_at": value.DeletedAt})
}

func writeContentCommandSeries(ctx context.Context, tx pgx.Tx, value content.Series) error {
	return writeContentCommandFields(ctx, tx, "series", "id", map[string]any{"id": value.ID, "owner_id": value.OwnerID, "title": value.Title, "description": value.Description, "cover_url": value.CoverURL, "tags": value.Tags, "status": value.Status, "featured": value.Featured, "sort_order": value.Sort, "work_order": value.WorkOrder, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt})
}

func writeContentCommandBook(ctx context.Context, tx pgx.Tx, book content.Book) error {
	if _, err := tx.Exec(ctx, `SET CONSTRAINTS book_shots_work_id_shot_index_key DEFERRED`); err != nil {
		return err
	}
	if err := writeContentCommandFields(ctx, tx, "books", "work_id", map[string]any{"work_id": book.WorkID, "step": book.Step, "theme": book.Theme, "genre": book.Genre, "age_range": book.AgeRange, "language": book.Language, "perspective": book.Perspective, "word_target": book.WordTarget, "deep_think": book.DeepThink, "web_search": book.WebSearch, "personification": book.Personification, "story": book.Story, "synopsis": book.Synopsis, "moral": book.Moral, "story_version": book.StoryVersion, "updated_at": book.UpdatedAt}); err != nil {
		return err
	}
	if err := syncBookCharacters(ctx, tx, &book, false); err != nil {
		return err
	}
	return syncBookShots(ctx, tx, &book, false)
}

func readContentCommandBook(ctx context.Context, tx pgx.Tx, workID string, lock bool) (*content.Book, error) {
	if lock {
		var id string
		if err := tx.QueryRow(ctx, `SELECT work_id FROM books WHERE work_id=$1 FOR UPDATE`, workID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("星页设定不存在")
		} else if err != nil {
			return nil, err
		}
	}
	var value content.Book
	if err := loadBookInTx(ctx, tx, workID, &value); err != nil {
		return nil, err
	}
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT payload #> $2::text[] FROM application_state WHERE id=$1`, applicationStateID, []string{"books", workID}).Scan(&body); err != nil {
		return nil, err
	}
	var original content.Book
	if len(body) > 0 && string(body) != "null" {
		if err := json.Unmarshal(body, &original); err != nil {
			return nil, err
		}
		if original.WorkID == value.WorkID && original.UpdatedAt.Truncate(time.Microsecond).Equal(value.UpdatedAt) {
			value.UpdatedAt = original.UpdatedAt.UTC()
		}
		prior := map[string]content.Character{}
		for _, character := range original.Characters {
			prior[character.ID] = character
		}
		for index := range value.Characters {
			character := &value.Characters[index]
			if at := prior[character.ID].CreatedAt; !at.IsZero() && at.Truncate(time.Microsecond).Equal(character.CreatedAt) {
				character.CreatedAt = at.UTC()
			}
		}
	}
	return &value, nil
}

func insertContentCommandDocument(ctx context.Context, tx pgx.Tx, user *identity.User, document editor.Document, label string) ([]compatibilityPatch, error) {
	body, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO editor_documents(work_id,schema_version,revision,document,updated_by,updated_at) VALUES($1,$2,$3,$4::jsonb,$5,$6)`, document.WorkID, document.SchemaVersion, document.Revision, string(body), user.ID, document.UpdatedAt); err != nil {
		return nil, err
	}
	history := editor.Revision{ID: idgen.New("rev"), WorkID: document.WorkID, Revision: document.Revision, Label: label, Document: document, CreatedAt: document.UpdatedAt}
	if _, err := tx.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,label,automatic,schema_version,document,created_by,created_at) VALUES($1,$2,$3,$4,false,$5,$6::jsonb,$7,$8)`, history.ID, document.WorkID, document.Revision, label, document.SchemaVersion, string(body), user.ID, history.CreatedAt); err != nil {
		return nil, err
	}
	references, err := prepareDocumentCommandMedia(ctx, tx, user, document)
	if err != nil {
		return nil, err
	}
	if err := syncDocumentCommandMedia(ctx, tx, user, document.WorkID, references, history.ID, true); err != nil {
		return nil, err
	}
	return []compatibilityPatch{{Path: []string{"documents", document.WorkID}, Value: document, CreateParent: true}, {Path: []string{"revisions", document.WorkID}, Value: []editor.Revision{history}, CreateParent: true}}, nil
}

func writeContentCommandVideo(ctx context.Context, tx pgx.Tx, value video.Project) error {
	fields := map[string]any{"work_id": value.WorkID, "owner_id": value.OwnerID, "step": value.Step, "theme": value.Theme, "genre": value.Genre, "script": value.Script, "summary": value.Summary, "moral": value.Moral, "style": value.Style, "ratio": value.Ratio, "duration_seconds": value.Duration, "voice": value.Voice, "music_id": value.MusicID, "music_title": value.MusicTitle, "subtitle_style": value.SubtitleStyle, "subtitle_font_size": value.SubtitleFontSize, "subtitle_position": value.SubtitlePosition, "cover_title": value.CoverTitle, "cover_subtitle": value.CoverSubtitle, "cover_url": value.CoverURL, "agreement_version": value.AgreementVersion, "agreement_accepted_at": value.AgreementAcceptedAt, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "source_shots_present": value.Shots != nil}
	if err := upsertDomainFields(ctx, tx, "video_projects", "work_id", fields); err != nil {
		return err
	}
	for position, shot := range value.Shots {
		fields = map[string]any{"id": shot.ID, "work_id": value.WorkID, "shot_index": shot.Index, "source_position": position, "title": shot.Title, "narration": shot.Narration, "visual": shot.Visual, "prompt": shot.Prompt, "image_url": shot.ImageURL, "clip_url": shot.ClipURL, "duration_seconds": shot.Duration, "transition": shot.Transition, "transition_duration": shot.TransitionDuration, "subtitle": shot.Subtitle, "status": shot.Status}
		if err := upsertDomainFields(ctx, tx, "video_shots", "id", fields); err != nil {
			return err
		}
	}
	return nil
}

func writeContentCommandCardSet(ctx context.Context, tx pgx.Tx, value cards.Project) error {
	set := value.Set
	if err := upsertDomainFields(ctx, tx, "card_sets", "id", map[string]any{"id": set.ID, "work_id": set.WorkID, "owner_id": set.OwnerID, "theme_id": set.ThemeID, "name": set.Name, "description": set.Description, "mode": set.Mode, "card_count": set.CardCount, "step": set.Step, "created_at": set.CreatedAt, "updated_at": set.UpdatedAt}); err != nil {
		return err
	}
	for _, card := range value.Cards {
		fields := map[string]any{"id": card.ID, "set_id": card.SetID, "owner_id": card.OwnerID, "card_index": card.Index, "type": card.Type, "name": card.Name, "title": card.Title, "rarity": card.Rarity, "role": card.Role, "cost": card.Cost, "attack": card.Attack, "health": card.Health, "element": card.Element, "skill_name": card.SkillName, "skill_description": card.SkillDescription, "backstory": card.Backstory, "image_url": card.ImageURL, "back_color": card.BackColor, "back_text": card.BackText, "status": card.Status, "created_at": card.CreatedAt, "updated_at": card.UpdatedAt}
		if err := upsertDomainFields(ctx, tx, "cards", "id", fields); err != nil {
			return err
		}
	}
	return nil
}

func contentCommandAudit(ctx context.Context, tx pgx.Tx, actor identity.Actor, kind, resourceID, action string, now time.Time) (compatibilityPatch, error) {
	actorType, actorID := "user", actor.UserID
	if actor.AdminID != "" {
		actorType, actorID = "admin", actor.AdminID
	}
	value := admin.AuditLog{ID: idgen.New("aud"), ActorID: actorID, ActorName: actor.DisplayName, ActorType: actorType, Action: "content." + action, ResourceType: kind, ResourceID: resourceID, Summary: "提交当前内容操作", IP: actor.IP, RequestID: actor.RequestID, CreatedAt: now}
	times, _ := json.Marshal(timestampsFromFields(map[string]any{"created_at": now}))
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs(id,actor_id,actor_type,actor_name,action,resource_type,resource_id,summary,before_value,after_value,ip,ip_text,request_id,created_at,source_timestamps) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'null'::jsonb,'null'::jsonb,$9::inet,$10,$11,$12,$13::jsonb)`, value.ID, value.ActorID, value.ActorType, value.ActorName, value.Action, kind, resourceID, value.Summary, identityInet(actor.IP), actor.IP, actor.RequestID, now, string(times))
	return compatibilityPatch{Path: []string{"audits"}, Value: []admin.AuditLog{value}, Prepend: true}, err
}

func syncContentCommandMedia(ctx context.Context, tx pgx.Tx, user *identity.User, sourceType, sourceID string, value any) error {
	publicSeries := false
	if series, ok := value.(*content.Series); ok && sourceType == "series" {
		publicSeries = series.Status == "published"
	}
	references, err := prepareDocumentCommandMedia(ctx, tx, user, editor.Document{}, value)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type=$1 AND resource_id=$2`, sourceType, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type=$1 AND source_id=$2`, sourceType, sourceID); err != nil {
		return err
	}
	for _, reference := range references {
		if reference.Kind == media.ResourceAsset && reference.Protective {
			if _, err := tx.Exec(ctx, `INSERT INTO asset_references(asset_id,resource_type,resource_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, reference.Asset.ID, sourceType, sourceID); err != nil {
				return err
			}
		}
		if !reference.Access {
			continue
		}
		for _, scope := range []string{media.AccessUser, media.AccessAdmin, media.AccessOrg, media.AccessPublic} {
			if scope == media.AccessOrg && user.OrganizationID == "" {
				continue
			}
			if scope == media.AccessPublic && (!publicSeries || reference.Asset.Status != "ready") {
				continue
			}
			subject, organization, owner, permission := user.ID, "", user.ID, ""
			if scope == media.AccessAdmin {
				subject, owner, permission = "", "", "works.preview"
			} else if scope == media.AccessOrg {
				subject, organization, permission = "", user.OrganizationID, "works.read"
			} else if scope == media.AccessPublic {
				subject = ""
			}
			if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, scope, subject, organization, owner, permission, sourceType, sourceID); err != nil {
				return err
			}
		}
	}
	return nil
}
