package database

import (
	"context"
	"errors"
	"sort"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func (s *StateStore) readCatalog(ctx context.Context, actor identity.Actor, permission string, fn func(pgx.Tx) error) error {
	return s.readPlatform(ctx, actor, "catalog", permission, func(tx pgx.Tx, _ identity.Admin) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.catalog_permission',$1,true)`, permission); err != nil {
			return err
		}
		return fn(tx)
	})
}

func (s *StateStore) LoadModerationItems(ctx context.Context, actor identity.Actor, status string) ([]admin.ModerationItem, error) {
	var result []admin.ModerationItem
	err := s.readCatalog(ctx, actor, "reviews.read", func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[admin.ModerationItem](ctx, tx, `SELECT to_jsonb(m) FROM asset_moderation_items m JOIN assets a ON a.id=m.asset_id AND a.owner_id=m.owner_id WHERE ($1='' OR $1='all' OR m.status=$1) AND (m.status<>'pending' OR a.status<>'deleted' AND a.deleted_at IS NULL)`, map[string]string{"size_bytes": "size"}, status)
		if err == nil {
			sort.Slice(result, func(i, j int) bool {
				a, b := result[i], result[j]
				return a.CreatedAt.After(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID
			})
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadTags(ctx context.Context, actor identity.Actor) ([]admin.TagDefinition, error) {
	var result []admin.TagDefinition
	err := s.readCatalog(ctx, actor, "cms.read", func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[admin.TagDefinition](ctx, tx, `SELECT to_jsonb(t)||jsonb_build_object('usage_count',(SELECT count(*) FROM works w WHERE w.deleted_at IS NULL AND w.tags @> jsonb_build_array(t.name))) FROM admin_tags t ORDER BY category,sort,name,id`, nil)
		if err == nil {
			sort.Slice(result, func(i, j int) bool {
				a, b := result[i], result[j]
				if a.Category != b.Category {
					return a.Category < b.Category
				}
				if a.Sort != b.Sort {
					return a.Sort < b.Sort
				}
				return a.Name < b.Name || a.Name == b.Name && a.ID < b.ID
			})
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadTagSuggestedWorks(ctx context.Context, actor identity.Actor, tagID string, limit int) ([]content.Work, error) {
	if limit <= 0 || limit > 30 {
		limit = 8
	}
	var result []content.Work
	err := s.readCatalog(ctx, actor, "cms.read", func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM admin_tags WHERE id=$1`, tagID).Scan(&name); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("标签不存在")
		} else if err != nil {
			return err
		}
		var err error
		result, err = queryDomainRows[content.Work](ctx, tx, latestPublicationsCTE+` SELECT to_jsonb(w)||jsonb_build_object('status','published','like_count',p.like_count,'favorite_count',p.favorite_count,'view_count',p.view_count) FROM works w JOIN latest p ON p.work_id=w.id AND p.author_id=w.owner_id WHERE w.deleted_at IS NULL AND w.tags @> jsonb_build_array($1::text)`, nil, name)
		if err != nil {
			return err
		}
		sort.Slice(result, func(i, j int) bool {
			a, b := result[i], result[j]
			left := int64(a.LikeCount)*3 + int64(a.FavoriteCount)*4 + int64(a.ViewCount)
			right := int64(b.LikeCount)*3 + int64(b.FavoriteCount)*4 + int64(b.ViewCount)
			if left != right {
				return left > right
			}
			return a.UpdatedAt.After(b.UpdatedAt) || a.UpdatedAt.Equal(b.UpdatedAt) && a.ID < b.ID
		})
		if len(result) > limit {
			result = result[:limit]
		}
		return nil
	})
	return result, err
}
