package database

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func applyContentSeriesCommand(ctx context.Context, tx pgx.Tx, user *identity.User, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	patches := []compatibilityPatch{}
	var series *content.Series
	if input.Operation == "create_series" {
		cover, registered, err := registerContentCommandArtwork(ctx, tx, user, runtime)
		if err != nil {
			return nil, nil, err
		}
		patches = append(patches, registered...)
		series = &content.Series{ID: idgen.New("ser"), OwnerID: user.ID, Title: input.SeriesInput.Title, Description: input.SeriesInput.Description, CoverURL: cover, Tags: content.NormalizeSeriesCreatedTags(input.SeriesInput.Tags), Status: "draft", CreatedAt: now, UpdatedAt: now}
	} else {
		current, err := readContentCommandSeries(ctx, tx, user.ID, input.SeriesID, true)
		if err != nil {
			return nil, nil, err
		}
		if err := checkContentCommandVersion(contentCommandExpected(input), current.UpdatedAt, "系列"); err != nil {
			return nil, nil, err
		}
		patch := content.SeriesPatch{WorkOrder: &input.WorkOrder}
		if input.Operation == "patch_series" {
			patch = *input.SeriesPatch
		}
		prepared, err := content.PrepareSeriesPatch(*current, patch, now)
		if err != nil {
			return nil, nil, apperr.BadRequest(err.Error())
		}
		if patch.WorkOrder != nil || patch.Status != nil && prepared.Status == "published" {
			rows, err := tx.Query(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.owner_id=$1 AND w.series_id=$2 AND w.deleted_at IS NULL ORDER BY w.created_at,w.id FOR SHARE OF w`, user.ID, prepared.ID)
			if err != nil {
				return nil, nil, err
			}
			works := []content.Work{}
			for rows.Next() {
				work, err := scanOwnedWork(rows)
				if err != nil {
					rows.Close()
					return nil, nil, err
				}
				works = append(works, work)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return nil, nil, err
			}
			if patch.Status != nil && prepared.Status == "published" && len(works) == 0 {
				return nil, nil, apperr.BadRequest("系列至少需要一部作品才能发布")
			}
			if patch.WorkOrder != nil {
				prepared.WorkOrder, err = content.PrepareSeriesOrder(prepared, works, *patch.WorkOrder)
				if err != nil {
					return nil, nil, err
				}
			}
		}
		series = &prepared
	}
	if err := writeContentCommandSeries(ctx, tx, *series); err != nil {
		return nil, nil, err
	}
	if err := syncContentCommandMedia(ctx, tx, user, "series", series.ID, series); err != nil {
		return nil, nil, err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"series", series.ID}, Value: *series, CreateParent: true})
	return &content.CommandResult{SeriesID: series.ID, Series: series, Changed: true, UpdatedAt: series.UpdatedAt}, patches, nil
}
