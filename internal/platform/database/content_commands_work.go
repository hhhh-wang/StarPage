package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func applyContentWorkCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, user *identity.User, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if input.Operation == "create_work" {
		if input.WorkInput.SeriesID != "" {
			if _, err := readContentCommandSeries(ctx, tx, user.ID, input.WorkInput.SeriesID, true); err != nil {
				return nil, nil, err
			}
		}
		cover, patches, err := registerContentCommandArtwork(ctx, tx, user, runtime)
		if err != nil {
			return nil, nil, err
		}
		state, err := content.PrepareCreatedWork(*input.WorkInput, *user, idgen.New("wrk"), cover, now, idgen.New)
		if err != nil {
			return nil, nil, err
		}
		changed, err := insertContentWorkState(ctx, tx, user, state, "创建星页")
		if err != nil {
			return nil, nil, err
		}
		patches = append(patches, changed...)
		if state.Work.SeriesID != "" {
			series, err := refreshContentCommandSeries(ctx, tx, user.ID, state.Work.SeriesID, now)
			if err != nil {
				return nil, nil, err
			}
			state.Series = series
			patches = append(patches, compatibilityPatch{Path: []string{"series", series.ID}, Value: *series, CreateParent: true})
		}
		event := admin.UserEvent{ID: idgen.New("evt"), UserID: user.ID, Kind: "create_work", Source: state.Work.Type, OccurredAt: now}
		if _, err := tx.Exec(ctx, `INSERT INTO user_activity_events(id,user_id,kind,source,occurred_at) VALUES($1,$2,$3,$4,$5)`, event.ID, event.UserID, event.Kind, event.Source, event.OccurredAt); err != nil {
			return nil, nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"userEvents"}, Value: []admin.UserEvent{event}, Append: true})
		return contentCommandResultForState(state), patches, nil
	}
	includeDeleted := input.Operation == "restore_work" || input.Operation == "purge_work"
	owner, work, err := readContentCommandWork(ctx, tx, actor, input.WorkID, includeDeleted, true)
	if err != nil {
		return nil, nil, err
	}
	if err := checkContentCommandVersion(contentCommandExpected(input), work.UpdatedAt, "作品"); err != nil {
		return nil, nil, err
	}
	now = content.NextContentTime(work.UpdatedAt, now)
	if input.Operation == "duplicate_work" {
		state, err := readContentWorkStateInTx(ctx, tx, owner, work)
		if err != nil {
			return nil, nil, err
		}
		library, err := readContentCommandLibraryMap(ctx, tx, owner.ID)
		if err != nil {
			return nil, nil, err
		}
		copy, err := content.PrepareDuplicatedWork(*state, library, idgen.New("wrk"), now, idgen.New)
		if err != nil {
			return nil, nil, err
		}
		patches, err := insertContentWorkState(ctx, tx, owner, copy, "复制作品")
		if err != nil {
			return nil, nil, err
		}
		if copy.Work.SeriesID != "" {
			series, err := refreshContentCommandSeries(ctx, tx, owner.ID, copy.Work.SeriesID, now)
			if err != nil {
				return nil, nil, err
			}
			copy.Series = series
			patches = append(patches, compatibilityPatch{Path: []string{"series", series.ID}, Value: *series, CreateParent: true})
		}
		return contentCommandResultForState(copy), patches, nil
	}
	if input.Operation == "purge_work" {
		return applyContentPurgeCommand(ctx, tx, actor, owner, work, input, now)
	}
	patches := []compatibilityPatch{}
	workWritten := false
	priorSeries := work.SeriesID
	if input.Operation == "patch_work" {
		next, err := content.PrepareWorkPatch(*work, *input.WorkPatch, now)
		if err != nil {
			return nil, nil, apperr.BadRequest(err.Error())
		}
		if next.SeriesID != "" {
			if _, err := readContentCommandSeries(ctx, tx, owner.ID, next.SeriesID, true); err != nil {
				return nil, nil, err
			}
		}
		titleChanged := next.Title != work.Title
		*work = next
		if titleChanged {
			document, err := readCommittedEditorDocument(ctx, tx, work.ID, true)
			if err != nil && work.Type == content.WorkTypeBook {
				return nil, nil, err
			}
			var unavailable *apperr.Error
			if err != nil && (!errors.As(err, &unavailable) || unavailable.Status != 404) {
				return nil, nil, err
			}
			if err == nil {
				work.UpdatedAt = content.NextContentTime(document.UpdatedAt, work.UpdatedAt)
				document.Meta.Title, document.UpdatedAt = work.Title, work.UpdatedAt
				document.Revision++
				if err := writeContentCommandWork(ctx, tx, *work); err != nil {
					return nil, nil, err
				}
				history := editor.Revision{ID: idgen.New("rev"), WorkID: work.ID, Revision: document.Revision, Label: "修改作品标题", Document: document, CreatedAt: document.UpdatedAt}
				changed, err := commitEditorDocumentChange(ctx, tx, owner, work, document, history, true)
				if err != nil {
					return nil, nil, err
				}
				patches = append(patches, changed...)
				workWritten = true
			}
		}
	} else if input.Operation == "delete_work" || input.Operation == "restore_work" {
		if input.Operation == "restore_work" && work.DeletedAt == nil {
			return nil, nil, apperr.Conflict("作品不在回收站中")
		}
		publications, err := currentPublicationRows(ctx, tx, work.ID)
		if err != nil {
			return nil, nil, err
		}
		if input.Operation == "delete_work" {
			work.DeletedAt, work.Status = &now, content.StatusArchived
			retired, err := retirePublicationReviews(ctx, tx, work.ID, "canceled", "作品已移入回收站", now)
			if err != nil {
				return nil, nil, err
			}
			patches = append(patches, retired...)
		} else {
			work.DeletedAt, work.PublishedAt, work.Status = nil, nil, content.StatusDraft
		}
		work.UpdatedAt = now
		for _, publication := range publications {
			deleted := input.Operation == "delete_work"
			if deleted {
				publication.Status = "archived"
			}
			if _, err := tx.Exec(ctx, `UPDATE publications SET status=$2,work_deleted=$3 WHERE id=$1`, publication.ID, publication.Status, deleted); err != nil {
				return nil, nil, err
			}
			key, err := publicationCompatibilityKey(ctx, tx, "publications", publication.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				key = publication.ID
			} else if err != nil {
				return nil, nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"publications", key}, Value: publication, CreateParent: true})
		}
	}
	if !workWritten {
		if err := writeContentCommandWork(ctx, tx, *work); err != nil {
			return nil, nil, err
		}
	}
	hasWorkPatch := false
	for _, patch := range patches {
		hasWorkPatch = hasWorkPatch || len(patch.Path) == 2 && patch.Path[0] == "works" && patch.Path[1] == work.ID
	}
	if !hasWorkPatch {
		patches = append(patches, compatibilityPatch{Path: []string{"works", work.ID}, Value: *work, CreateParent: true})
	}
	if priorSeries != work.SeriesID || input.Operation != "patch_work" {
		ids := []string{priorSeries}
		if work.SeriesID != priorSeries {
			ids = append(ids, work.SeriesID)
		}
		for _, id := range ids {
			if id == "" {
				continue
			}
			series, err := refreshContentCommandSeries(ctx, tx, owner.ID, id, now)
			if err != nil {
				return nil, nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"series", id}, Value: *series, CreateParent: true})
		}
	}
	if err := syncContentCommandMedia(ctx, tx, owner, "works", work.ID, work); err != nil {
		return nil, nil, err
	}
	return &content.CommandResult{WorkID: work.ID, Work: work, Changed: true, UpdatedAt: work.UpdatedAt}, patches, nil
}

func contentCommandResultForState(state *content.WorkState) *content.CommandResult {
	return &content.CommandResult{WorkID: state.Work.ID, Work: &state.Work, Book: state.Book, Document: state.Document, Series: state.Series, Video: state.Video, CardSet: state.CardSet, Changed: true, UpdatedAt: state.Work.UpdatedAt}
}

func insertContentWorkState(ctx context.Context, tx pgx.Tx, user *identity.User, state *content.WorkState, label string) ([]compatibilityPatch, error) {
	if err := writeContentCommandWork(ctx, tx, state.Work); err != nil {
		return nil, err
	}
	patches := []compatibilityPatch{{Path: []string{"works", state.Work.ID}, Value: state.Work, CreateParent: true}}
	if state.Book != nil {
		if err := writeContentCommandBook(ctx, tx, *state.Book); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"books", state.Work.ID}, Value: *state.Book, CreateParent: true})
		if err := syncContentCommandMedia(ctx, tx, user, "books", state.Work.ID, state.Book); err != nil {
			return nil, err
		}
	}
	if state.Document != nil {
		changed, err := insertContentCommandDocument(ctx, tx, user, *state.Document, label)
		if err != nil {
			return nil, err
		}
		patches = append(patches, changed...)
	}
	if state.Video != nil {
		if err := writeContentCommandVideo(ctx, tx, *state.Video); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"videos", state.Work.ID}, Value: *state.Video, CreateParent: true})
		if err := syncContentCommandMedia(ctx, tx, user, "videos", state.Work.ID, state.Video); err != nil {
			return nil, err
		}
	}
	if state.CardSet != nil {
		if err := writeContentCommandCardSet(ctx, tx, *state.CardSet); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"cardSets", state.Work.ID}, Value: state.CardSet.Set, CreateParent: true})
		for _, card := range state.CardSet.Cards {
			patches = append(patches, compatibilityPatch{Path: []string{"cardsById", card.ID}, Value: card, CreateParent: true})
			if err := syncContentCommandMedia(ctx, tx, user, "cardsById", card.ID, card); err != nil {
				return nil, err
			}
		}
	}
	if err := syncContentCommandMedia(ctx, tx, user, "works", state.Work.ID, state.Work); err != nil {
		return nil, err
	}
	return patches, nil
}

func readContentWorkStateInTx(ctx context.Context, tx pgx.Tx, user *identity.User, work *content.Work) (*content.WorkState, error) {
	state := &content.WorkState{Work: *work}
	if work.Type == content.WorkTypeBook {
		book, err := readContentCommandBook(ctx, tx, work.ID, true)
		if err != nil {
			return nil, err
		}
		state.Book = book
	}
	document, err := readCommittedEditorDocument(ctx, tx, work.ID, true)
	if err == nil {
		state.Document = &document
	} else {
		var unavailable *apperr.Error
		if work.Type == content.WorkTypeBook || !errors.As(err, &unavailable) || unavailable.Status != 404 {
			return nil, err
		}
	}
	if work.Type == content.WorkTypeVideo {
		project, err := loadVideoProjectInTx(ctx, tx, user.ID, work.ID)
		if err != nil {
			return nil, err
		}
		state.Video = project
	}
	if work.Type == content.WorkTypeCard {
		var present bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM card_sets WHERE work_id=$1)`, work.ID).Scan(&present); err != nil {
			return nil, err
		}
		if present {
			project, err := loadCardProjectInTx(ctx, tx, user.ID, work.ID)
			if err != nil {
				return nil, err
			}
			state.CardSet = project
		}
	}
	return state, nil
}

func refreshContentCommandSeries(ctx context.Context, tx pgx.Tx, ownerID, seriesID string, now time.Time) (*content.Series, error) {
	series, err := readContentCommandSeries(ctx, tx, ownerID, seriesID, true)
	if err != nil {
		return nil, err
	}
	series.UpdatedAt = content.NextContentTime(series.UpdatedAt, now)
	if err := writeContentCommandSeries(ctx, tx, *series); err != nil {
		return nil, err
	}
	return series, nil
}
