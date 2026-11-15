package database

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ content.AdministrationRepository = (*StateStore)(nil)

type administrationPublication struct {
	editor.Publication
	WorkDeleted bool `json:"workDeleted"`
}

func (s *StateStore) LoadAdminWorks(ctx context.Context, actor identity.Actor, query, status, kind string, deleted bool) ([]content.Work, error) {
	result := []content.Work{}
	err := s.readPlatform(ctx, actor, "content", "works.read", func(tx pgx.Tx, _ identity.Admin) error {
		rows, err := tx.Query(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE (w.deleted_at IS NOT NULL)=$1 AND ($2='' OR $2='all' OR w.status=$2) AND ($3='' OR $3='all' OR w.type=$3) AND ($4='' OR strpos(lower(w.title||' '||u.nickname||' '||w.id),$4)>0)`, deleted, status, kind, strings.ToLower(strings.TrimSpace(query)))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			work, err := scanOwnedWork(rows)
			if err != nil {
				return err
			}
			result = append(result, work)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		sort.Slice(result, func(i, j int) bool {
			return result[i].UpdatedAt.After(result[j].UpdatedAt) || result[i].UpdatedAt.Equal(result[j].UpdatedAt) && result[i].ID < result[j].ID
		})
		return nil
	})
	return result, err
}

func loadWorkDraft(ctx context.Context, tx pgx.Tx, result *content.WorkState, includeDeleted bool) error {
	work := result.Work
	if work.Type == content.WorkTypeBook {
		result.Book = &content.Book{}
		if err := loadBookInTx(ctx, tx, work.ID, result.Book); err != nil {
			return err
		}
	}
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT document FROM editor_documents WHERE work_id=$1`, work.ID).Scan(&body); err == nil {
		if err := json.Unmarshal(body, &result.Document); err != nil {
			return err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) || work.Type == content.WorkTypeBook {
		return err
	}
	var err error
	if work.Type == content.WorkTypeVideo {
		result.Video, err = loadVideoProjectState(ctx, tx, work.OwnerID, work.ID, includeDeleted)
	} else if work.Type == content.WorkTypeCard {
		result.CardSet, err = loadCardProjectState(ctx, tx, work.OwnerID, work.ID, includeDeleted)
	}
	return err
}

func (s *StateStore) LoadAdminWorkState(ctx context.Context, actor identity.Actor, id string) (*content.AdministrationWorkState, error) {
	result := &content.AdministrationWorkState{}
	err := s.readPlatform(ctx, actor, "content", "works.read", func(tx pgx.Tx, principal identity.Admin) error {
		var err error
		result.Work, err = scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("作品不存在")
		}
		if err != nil {
			return err
		}
		preview := identity.HasAdminPermission(principal.Role, "works.preview")
		if preview {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.content_preview','1',true)`); err != nil {
				return err
			}
			if err := loadWorkDraft(ctx, tx, &result.WorkState, true); err != nil {
				return err
			}
		}
		if result.Work.SeriesID != "" {
			series, err := scanOwnedSeries(tx.QueryRow(ctx, `SELECT `+ownedSeriesColumns+` FROM series s WHERE s.id=$1 AND s.owner_id=$2`, result.Work.SeriesID, result.Work.OwnerID))
			if err != nil {
				return err
			}
			result.Series = &series
		}
		publications, err := queryDomainRows[administrationPublication](ctx, tx, `SELECT jsonb_build_object('id',p.id,'work_id',p.work_id,'author_id',p.author_id,'revision',p.revision,'status',p.status,'work_deleted',p.work_deleted,'created_at',p.created_at,'published_at',p.published_at,'source_timestamps',p.source_timestamps) FROM publications p WHERE p.work_id=$1 AND p.author_id=$2`, nil, id, result.Work.OwnerID)
		if err != nil {
			return err
		}
		var latest, public, restorable *editor.Publication
		for i := range publications {
			publication := &publications[i].Publication
			if latest == nil || editor.NewerPublication(*publication, *latest) {
				latest = publication
			}
			if publication.Status == content.StatusPublished && !publications[i].WorkDeleted && result.Work.DeletedAt == nil && (public == nil || editor.NewerPublication(*publication, *public)) {
				public = publication
			}
			if publication.Status == "unpublished" && publication.PublishedAt != nil && (restorable == nil || editor.NewerPublication(*publication, *restorable)) {
				restorable = publication
			}
		}
		if public != nil {
			result.PublicPublicationID = public.ID
		}
		if restorable != nil && result.Work.Status == content.StatusDraft && result.Work.DeletedAt == nil {
			result.RestorablePublicationID = restorable.ID
		}
		if preview && latest != nil {
			result.Publication, _, err = loadPublicationSnapshot(ctx, tx, latest.ID, false)
			return err
		}
		if latest != nil {
			var body []byte
			if err := tx.QueryRow(ctx, `SELECT (p.snapshot-'pages'-'summary')||jsonb_build_object('status',p.status,'reviewNote',p.review_note,'likeCount',p.like_count,'favoriteCount',p.favorite_count,'viewCount',p.view_count,'publishedAt',p.published_at,'source_timestamps',p.source_timestamps) FROM publications p WHERE p.id=$1`, latest.ID).Scan(&body); err != nil {
				return err
			}
			return decodeIdentityJSON(body, &result.Publication)
		}
		return nil
	})
	return result, err
}

func (s *StateStore) LoadAdminSeries(ctx context.Context, actor identity.Actor) ([]content.AdministrationSeries, error) {
	result := []content.AdministrationSeries{}
	err := s.readPlatform(ctx, actor, "content", "works.read", func(tx pgx.Tx, _ identity.Admin) error {
		rows, err := tx.Query(ctx, `SELECT `+ownedSeriesColumns+`,(SELECT count(*) FROM works w WHERE w.series_id=s.id AND w.owner_id=s.owner_id AND w.deleted_at IS NULL AND EXISTS(SELECT 1 FROM publications p WHERE p.work_id=w.id AND p.author_id=w.owner_id AND p.status='published' AND NOT p.work_deleted)) FROM series s WHERE s.deleted_at IS NULL`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row content.AdministrationSeries
			series, err := scanOwnedSeries(&directorySeriesRow{row: rows, published: &row.Published})
			if err != nil {
				return err
			}
			row.Series, row.Drafts = series, series.WorkCount-row.Published
			result = append(result, row)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		sort.Slice(result, func(i, j int) bool {
			a, b := result[i].Series, result[j].Series
			if a.Sort != b.Sort {
				return a.Sort < b.Sort
			}
			return a.UpdatedAt.After(b.UpdatedAt) || a.UpdatedAt.Equal(b.UpdatedAt) && a.ID < b.ID
		})
		return nil
	})
	return result, err
}

type directorySeriesRow struct {
	row       pgx.Row
	published *int
}

func (r *directorySeriesRow) Scan(fields ...any) error {
	// 复用原系列字段及精确时间读取，末列单独接收实际公开计数。
	return r.row.Scan(append(fields, r.published)...)
}
