package database

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
)

var _ video.Repository = (*StateStore)(nil)
var _ cards.Repository = (*StateStore)(nil)

func loadVideoProjectInTx(ctx context.Context, tx pgx.Tx, ownerID, workID string) (*video.Project, error) {
	return loadVideoProjectState(ctx, tx, ownerID, workID, false)
}

func loadVideoProjectState(ctx context.Context, tx pgx.Tx, ownerID, workID string, includeDeleted bool) (*video.Project, error) {
	values, err := queryDomainRows[video.Project](ctx, tx, `SELECT to_jsonb(v) FROM video_projects v JOIN works w ON w.id=v.work_id WHERE v.work_id=$1 AND v.owner_id=$2 AND w.owner_id=$2 AND w.type='video' AND ($3 OR w.deleted_at IS NULL)`, map[string]string{"duration_seconds": "duration"}, workID, ownerID, includeDeleted)
	if err != nil || len(values) == 0 {
		return nil, err
	}
	result := &values[0]
	result.Shots, err = queryDomainRows[video.Shot](ctx, tx, `SELECT to_jsonb(s) FROM video_shots s WHERE work_id=$1 ORDER BY (to_jsonb(s)->>'source_position')::integer NULLS LAST,shot_index,id`, map[string]string{"shot_index": "index", "duration_seconds": "duration"}, workID)
	if err == nil && len(result.Shots) == 0 {
		var present bool
		if err = tx.QueryRow(ctx, `SELECT source_shots_present FROM video_projects WHERE work_id=$1`, workID).Scan(&present); err == nil && !present {
			result.Shots = nil
		}
	}
	return result, err
}

func (s *StateStore) LoadVideoProject(ctx context.Context, ownerID, workID string) (*video.Project, error) {
	var result *video.Project
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		var err error
		result, err = loadVideoProjectInTx(ctx, tx, ownerID, workID)
		if err == nil && result == nil {
			return apperr.NotFound("视频项目不存在")
		}
		return err
	})
	return result, err
}

func loadCardProjectInTx(ctx context.Context, tx pgx.Tx, ownerID, workID string) (*cards.Project, error) {
	return loadCardProjectState(ctx, tx, ownerID, workID, false)
}

func loadCardProjectState(ctx context.Context, tx pgx.Tx, ownerID, workID string, includeDeleted bool) (*cards.Project, error) {
	values, err := queryDomainRows[cards.Set](ctx, tx, `SELECT to_jsonb(s) FROM card_sets s JOIN works w ON w.id=s.work_id WHERE s.work_id=$1 AND s.owner_id=$2 AND w.owner_id=$2 AND w.type='card' AND ($3 OR w.deleted_at IS NULL)`, nil, workID, ownerID, includeDeleted)
	if err != nil || len(values) == 0 {
		return nil, err
	}
	result := &cards.Project{Set: values[0], Cards: []cards.Card{}}
	themes, err := queryDomainRows[cards.Theme](ctx, tx, `SELECT to_jsonb(t) FROM card_themes t WHERE id=$1`, nil, result.Set.ThemeID)
	if err != nil {
		return nil, err
	}
	if len(themes) == 0 {
		return nil, apperr.NotFound("套组对应主题不存在")
	}
	result.Theme = themes[0]
	result.Cards, err = queryDomainRows[cards.Card](ctx, tx, `SELECT to_jsonb(c) FROM cards c WHERE set_id=$1 AND owner_id=$2 ORDER BY card_index,id`, map[string]string{"card_index": "index"}, result.Set.ID, ownerID)
	return result, err
}

func (s *StateStore) LoadCardProject(ctx context.Context, ownerID, workID string) (*cards.Project, error) {
	var result *cards.Project
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		var err error
		result, err = loadCardProjectInTx(ctx, tx, ownerID, workID)
		if err == nil && result == nil {
			return apperr.NotFound("卡牌套组不存在")
		}
		return err
	})
	return result, err
}

const cardThemePriority = `CASE id WHEN 'cth-shanhai' THEN 0 WHEN 'cth-starpost' THEN 1 WHEN 'cth-forest' THEN 2 ELSE 3 END`

func (s *StateStore) LoadCardThemes(ctx context.Context) ([]cards.Theme, error) {
	var result []cards.Theme
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[cards.Theme](ctx, tx, `SELECT to_jsonb(t) FROM card_themes t WHERE enabled ORDER BY `+cardThemePriority+`,name,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminCardThemes(ctx context.Context, actor identity.Actor) ([]cards.Theme, error) {
	var result []cards.Theme
	err := s.readPlatform(ctx, actor, "creative", "ai.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[cards.Theme](ctx, tx, `SELECT to_jsonb(t) FROM card_themes t ORDER BY `+cardThemePriority+`,updated_at DESC,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadCardThemeVersions(ctx context.Context, actor identity.Actor, id string) ([]cards.ThemeVersion, error) {
	var result []cards.ThemeVersion
	err := s.readPlatform(ctx, actor, "creative", "ai.read", func(tx pgx.Tx, _ identity.Admin) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM card_themes WHERE id=$1)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return apperr.NotFound("卡牌主题不存在")
		}
		var err error
		result, err = queryDomainRows[cards.ThemeVersion](ctx, tx, `SELECT to_jsonb(v) FROM card_theme_versions v WHERE theme_id=$1 ORDER BY created_at DESC,id`, nil, id)
		return err
	})
	return result, err
}
