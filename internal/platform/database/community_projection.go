package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

type communityProjection struct {
	identityProjection
	Publications map[string]*editor.Publication                   `json:"publications"`
	Likes        map[string]map[string]time.Time                  `json:"likes"`
	Favorites    map[string]map[string]time.Time                  `json:"favorites"`
	Comments     map[string][]*community.Comment                  `json:"comments"`
	Reports      map[string]*community.Report                     `json:"reports"`
	Reviews      map[string]*admin.ReviewItem                     `json:"reviews"`
	Commands     map[string]community.StoredPublicationCommand    `json:"publicationCommands"`
	Progress     map[string]map[string]*community.ReadingProgress `json:"readingProgress"`
}

func publicationContent(value editor.Publication) editor.Publication {
	value.Status, value.ReviewNote = "", ""
	value.LikeCount, value.FavoriteCount, value.ViewCount = 0, 0, 0
	value.PublishedAt = nil
	return value
}

func publicationFields(value editor.Publication, current communityProjection) (map[string]any, error) {
	immutable := publicationContent(value)
	body, err := json.Marshal(immutable)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(body)
	var seriesID any
	if current.Series[value.SeriesID] != nil {
		seriesID = value.SeriesID
	}
	var badge *community.PublicOrganizationBadge
	if author := current.Users[value.AuthorID]; author != nil && author.OrganizationID != "" {
		if organization := current.Organizations[author.OrganizationID]; organization != nil && organization.Status == identity.StatusActive {
			name := []rune(strings.TrimSpace(organization.Name))
			if len(name) > 40 {
				name = name[:40]
			}
			badge = &community.PublicOrganizationBadge{Name: string(name), BrandColor: strings.TrimSpace(organization.BrandColor)}
		}
	}
	text := []string{value.Title, value.Summary, value.AuthorName, strings.Join(value.Tags, " ")}
	for _, page := range value.Pages {
		text = append(text, page.Narration)
		for _, object := range page.Objects {
			if object.Type == "text" {
				if value, ok := object.Props["text"].(string); ok {
					text = append(text, value)
				}
			}
		}
	}
	fields := map[string]any{"id": value.ID, "work_id": value.WorkID, "revision_id": value.RevisionID, "revision": value.Revision, "title": value.Title, "summary": value.Summary,
		"author_id": value.AuthorID, "author_name": value.AuthorName, "author_avatar": value.AuthorAvatar, "cover_url": value.CoverURL, "ratio": value.Ratio, "tags": value.Tags,
		"series_id": seriesID, "series_ref": value.SeriesID, "style": value.Style, "age_range": value.AgeRange, "kind": value.Kind, "duration": value.Duration,
		"snapshot": immutable, "schema_version": 1, "content_hash": hex.EncodeToString(digest[:]), "search_tokens": community.SearchTokens(text...), "aigc_label": value.AIGCLabel,
		"status": value.Status, "review_note": value.ReviewNote, "like_count": value.LikeCount, "favorite_count": value.FavoriteCount, "view_count": value.ViewCount,
		"published_at": value.PublishedAt, "created_at": value.CreatedAt, "work_deleted": current.Works[value.WorkID].DeletedAt != nil, "public_organization": badge}
	return fields, nil
}

func syncCommunityProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial, commands bool) error {
	var current, previous communityProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.community_backfill',$1,true)`, map[bool]string{true: "1", false: ""}[initial]); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Publications) {
		value := current.Publications[id]
		if value == nil || value.ID != id || value.WorkID == "" || current.Works[value.WorkID] == nil || current.Works[value.WorkID].OwnerID != value.AuthorID || current.Users[value.AuthorID] == nil || value.RevisionID == "" || value.Revision < 1 {
			return errors.New("publication ownership or original revision identity is invalid")
		}
		if old := previous.Publications[id]; !initial && old != nil && !projectionEqual(publicationContent(*value), publicationContent(*old)) {
			return errors.New("saved publication content cannot be rewritten")
		}
		fields, err := publicationFields(*value, current)
		if err != nil {
			return err
		}
		var snapshot []byte
		if err := tx.QueryRow(ctx, `SELECT snapshot FROM publications WHERE id=$1`, id).Scan(&snapshot); err == nil {
			var stored editor.Publication
			if err := json.Unmarshal(snapshot, &stored); err != nil {
				return err
			}
			if !projectionEqual(publicationContent(stored), publicationContent(*value)) {
				return errors.New("publication snapshot differs from the saved original content")
			}
			var preserved any
			if err := json.Unmarshal(snapshot, &preserved); err != nil {
				return err
			}
			fields["snapshot"] = preserved
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "publications", id, fields, map[string]any{"kind": "", "author_name": "", "author_avatar": "", "duration": 0, "aigc_label": "", "series_ref": "", "content_hash": "", "search_tokens": []string{}, "public_organization": nil}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "publications", "id", fields); err != nil {
			return err
		}
		seen := map[string]bool{}
		for index, page := range value.Pages {
			if page.ID == "" || seen[page.ID] {
				return errors.New("publication contains duplicate or missing page identities")
			}
			seen[page.ID] = true
			var existing []byte
			err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM publication_pages source WHERE publication_id=$1 AND page_id=$2`, id, page.ID).Scan(&existing)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil {
				var row map[string]any
				if err := json.Unmarshal(existing, &row); err != nil {
					return err
				}
				expected := map[string]any{"page_index": index, "kind": page.Kind, "ratio": page.Ratio, "background_url": page.Background, "narration": page.Narration, "objects": page.Objects}
				if row["snapshot"] != nil {
					expected["snapshot"] = page
				}
				if err := compareProjectionFields("publication_pages", row, expected); err != nil {
					return err
				}
				if row["snapshot"] == nil && initial {
					body, err := json.Marshal(page)
					if err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `UPDATE publication_pages SET snapshot=$3::jsonb WHERE publication_id=$1 AND page_id=$2`, id, page.ID, string(body)); err != nil {
						return err
					}
				}
				continue
			}
			body, err := json.Marshal(page)
			if err != nil {
				return err
			}
			objects, err := json.Marshal(page.Objects)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO publication_pages(publication_id,page_id,page_index,kind,ratio,background_url,narration,objects,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb)`, id, page.ID, index, page.Kind, page.Ratio, page.Background, page.Narration, string(objects), string(body)); err != nil {
				return err
			}
		}
		var savedPages int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM publication_pages WHERE publication_id=$1`, id).Scan(&savedPages); err != nil || savedPages != len(value.Pages) {
			return errors.New("saved publication pages differ from the original snapshot")
		}
	}
	if err := syncCommunityInteractions(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	if err := syncCommunityRecords(ctx, tx, current, previous, initial, commands); err != nil {
		return err
	}
	for _, id := range sortedIDs(previous.Publications) {
		value := previous.Publications[id]
		if current.Publications[id] != nil || value == nil {
			continue
		}
		if current.Works[value.WorkID] != nil {
			return errors.New("publication cannot disappear while its original work remains")
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.resource_removal','1',true)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM publications WHERE id=$1 AND author_id=$2`, id, value.AuthorID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.community_backfill','',true),set_config('app.resource_removal','',true)`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET publication_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func syncCommunityInteractions(ctx context.Context, tx pgx.Tx, current, previous communityProjection, initial bool) error {
	for _, entry := range []struct {
		table    string
		now, old map[string]map[string]time.Time
	}{{"likes", current.Likes, previous.Likes}, {"favorites", current.Favorites, previous.Favorites}} {
		for _, publicationID := range sortedIDs(entry.now) {
			for _, userID := range sortedIDs(entry.now[publicationID]) {
				created := entry.now[publicationID][userID]
				if current.Publications[publicationID] == nil || current.Users[userID] == nil {
					return errors.New("community interaction references an unavailable principal or publication")
				}
				var saved time.Time
				err := tx.QueryRow(ctx, `SELECT created_at FROM `+entry.table+` WHERE publication_id=$1 AND user_id=$2`, publicationID, userID).Scan(&saved)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if initial && err == nil && !saved.Equal(created.Truncate(time.Microsecond)) {
					return errors.New("initial community interaction time differs from saved SQL data")
				}
				if _, err := tx.Exec(ctx, `INSERT INTO `+entry.table+`(publication_id,user_id,created_at) VALUES($1,$2,$3) ON CONFLICT(publication_id,user_id) DO UPDATE SET created_at=EXCLUDED.created_at`, publicationID, userID, created); err != nil {
					return err
				}
			}
		}
		for publicationID, users := range entry.old {
			for userID := range users {
				if _, exists := entry.now[publicationID][userID]; exists {
					continue
				}
				if _, err := tx.Exec(ctx, `DELETE FROM `+entry.table+` WHERE publication_id=$1 AND user_id=$2`, publicationID, userID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func syncCommunityRecords(ctx context.Context, tx pgx.Tx, current, previous communityProjection, initial, commands bool) error {
	commentIDs := map[string]bool{}
	for publicationID, comments := range current.Comments {
		for _, value := range comments {
			if value == nil || value.ID == "" || value.PublicationID != publicationID || current.Publications[publicationID] == nil || current.Users[value.UserID] == nil || commentIDs[value.ID] {
				return errors.New("community comment ownership is invalid")
			}
			commentIDs[value.ID] = true
			fields := map[string]any{"id": value.ID, "publication_id": publicationID, "user_id": value.UserID, "user_name": value.UserName, "user_avatar": value.UserAvatar,
				"content": value.Content, "status": value.Status, "created_at": value.CreatedAt}
			if initial {
				if err := validateIdentityInitial(ctx, tx, "comments", value.ID, fields, map[string]any{"user_name": "", "user_avatar": ""}, false); err != nil {
					return err
				}
			}
			if err := upsertDomainFields(ctx, tx, "comments", "id", fields); err != nil {
				return err
			}
		}
	}
	for _, values := range previous.Comments {
		for _, value := range values {
			if value != nil && !commentIDs[value.ID] {
				if _, err := tx.Exec(ctx, `DELETE FROM comments WHERE id=$1 AND user_id=$2`, value.ID, value.UserID); err != nil {
					return err
				}
			}
		}
	}
	for _, id := range sortedIDs(current.Reports) {
		value := current.Reports[id]
		if value == nil || value.ID != id || current.Users[value.ReporterID] == nil {
			return errors.New("community report ownership is invalid")
		}
		fields := map[string]any{"id": id, "reporter_id": value.ReporterID, "reporter_name": value.ReporterName, "publication_id": value.PublicationID,
			"publication_title": value.PublicationTitle, "work_ref": value.WorkID, "reason": value.Reason, "detail": value.Detail, "evidence": value.Evidence,
			"status": value.Status, "resolution": value.Resolution, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "resolved_at": value.ResolvedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "reports", id, fields, map[string]any{"reporter_name": "", "publication_title": "", "work_ref": "", "evidence": []string{}}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "reports", "id", fields); err != nil {
			return err
		}
	}
	reviewIDs := map[string]bool{}
	for _, key := range sortedIDs(current.Reviews) {
		value := current.Reviews[key]
		if value == nil || value.ID == "" || reviewIDs[value.ID] {
			return errors.New("publication review identity is invalid")
		}
		reviewIDs[value.ID] = true
		fields := map[string]any{"id": value.ID, "publication_id": value.PublicationID, "work_id": value.WorkID, "title": value.Title, "cover_url": value.CoverURL,
			"author_name": value.AuthorName, "status": value.Status, "risk": value.Risk, "reason": value.Reason, "submitted_at": value.SubmittedAt, "reviewed_at": value.ReviewedAt, "reviewer_name": value.ReviewerName}
		if commands {
			fields["machine_status"], fields["machine_task_id"] = value.MachineStatus, value.MachineTaskID
		}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "publication_reviews", value.ID, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "publication_reviews", "id", fields); err != nil {
			return err
		}
	}
	for _, value := range previous.Reviews {
		if value != nil && !reviewIDs[value.ID] {
			if _, err := tx.Exec(ctx, `DELETE FROM publication_reviews WHERE id=$1`, value.ID); err != nil {
				return err
			}
		}
	}
	for userID, values := range current.Progress {
		for publicationID, value := range values {
			if value == nil || value.UserID != userID || value.PublicationID != publicationID || current.Users[userID] == nil {
				return errors.New("reading progress ownership is invalid")
			}
			fields := map[string]any{"user_id": userID, "publication_id": publicationID, "page_id": value.PageID, "page_index": value.PageIndex, "total_pages": value.TotalPages, "progress_percent": value.ProgressPercent, "updated_at": value.UpdatedAt}
			if initial {
				var body []byte
				err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM publication_reading_progress source WHERE user_id=$1 AND publication_id=$2`, userID, publicationID).Scan(&body)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if err == nil {
					var row map[string]any
					if err := json.Unmarshal(body, &row); err != nil {
						return err
					}
					if err := compareProjectionFields("publication_reading_progress", row, fields); err != nil {
						return err
					}
				}
			}
			times, err := json.Marshal(timestampsFromFields(fields))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO publication_reading_progress(user_id,publication_id,page_id,page_index,total_pages,progress_percent,updated_at,source_timestamps) VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb)
			 ON CONFLICT(user_id,publication_id) DO UPDATE SET page_id=EXCLUDED.page_id,page_index=EXCLUDED.page_index,total_pages=EXCLUDED.total_pages,progress_percent=EXCLUDED.progress_percent,updated_at=EXCLUDED.updated_at,source_timestamps=EXCLUDED.source_timestamps`, userID, publicationID, value.PageID, value.PageIndex, value.TotalPages, value.ProgressPercent, value.UpdatedAt, string(times)); err != nil {
				return err
			}
		}
	}
	for userID, values := range previous.Progress {
		for publicationID := range values {
			if current.Progress[userID][publicationID] == nil {
				if _, err := tx.Exec(ctx, `DELETE FROM publication_reading_progress WHERE user_id=$1 AND publication_id=$2`, userID, publicationID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
