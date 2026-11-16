package database

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func applyCreativeThemeCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "ai.write") {
		return nil, nil, apperr.Forbidden("当前管理员无卡牌主题维护权限")
	}
	var current *cards.Theme
	if input.Creative.ThemeID != "" {
		var err error
		current, err = readCreativeCommandTheme(ctx, tx, input.Creative.ThemeID, true)
		if err != nil {
			return nil, nil, err
		}
		if err := checkContentCommandVersion(input.ExpectedUpdatedAt, current.UpdatedAt, "卡牌主题"); err != nil {
			return nil, nil, err
		}
		if err := checkCreativeThemeVersion(runtime.CreativeVersions, *current); err != nil {
			return nil, nil, err
		}
	}
	if input.Operation == "delete_card_theme" {
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM card_sets WHERE theme_id=$1)`, current.ID).Scan(&used); err != nil {
			return nil, nil, err
		}
		if used {
			return nil, nil, apperr.Conflict("主题仍被卡牌套组使用，请先停用或迁移套组")
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.creative_deleted_theme',$1,true)`, current.ID); err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM card_themes WHERE id=$1`, current.ID); err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type='cardThemes' AND resource_id=$1`, current.ID); err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type='cardThemes' AND source_id=$1`, current.ID); err != nil {
			return nil, nil, err
		}
		return &content.CommandResult{ThemeID: current.ID, Changed: true, UpdatedAt: content.NextContentTime(current.UpdatedAt, now)}, []compatibilityPatch{{Path: []string{"cardThemes", current.ID}, Delete: true}}, nil
	}
	id := input.Creative.ThemeID
	if id == "" {
		id = idgen.New("cth")
	}
	cover := input.Creative.CardThemeInput.CoverURL
	patches := []compatibilityPatch{}
	trustedArtworkID := ""
	if cover == "" {
		var err error
		cover, patches, err = registerGlobalCardThemeArtwork(ctx, tx, actor, runtime)
		if err != nil {
			return nil, nil, err
		}
		trustedArtworkID = runtime.Artwork.ID
	}
	next, err := cards.PrepareTheme(current, *input.Creative.CardThemeInput, id, cover, now)
	if err != nil {
		return nil, nil, apperr.BadRequest(err.Error())
	}
	if err := syncGlobalCardThemeMedia(ctx, tx, actor, "cardThemes", next.ID, next, next.Enabled, true, trustedArtworkID); err != nil {
		return nil, nil, err
	}
	if err := upsertDomainFields(ctx, tx, "card_themes", "id", map[string]any{"id": next.ID, "name": next.Name, "faction": next.Faction, "description": next.Description, "cover_url": next.CoverURL, "color": next.Color, "tags": next.Tags, "prompt": next.Prompt, "version": next.Version, "enabled": next.Enabled, "created_at": next.CreatedAt, "updated_at": next.UpdatedAt}); err != nil {
		return nil, nil, err
	}
	version := cards.ThemeVersion{ID: idgen.New("chv"), ThemeID: next.ID, Version: next.Version, Snapshot: next, CreatedAt: next.UpdatedAt}
	body, err := json.Marshal(version.Snapshot)
	if err != nil {
		return nil, nil, err
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": version.CreatedAt}))
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO card_theme_versions(id,theme_id,version,schema_version,snapshot,created_at,source_timestamps) VALUES($1,$2,$3,1,$4::jsonb,$5,$6::jsonb)`, version.ID, version.ThemeID, version.Version, string(body), version.CreatedAt, string(times)); err != nil {
		return nil, nil, err
	}
	if err := syncGlobalCardThemeMedia(ctx, tx, actor, "theme_history", version.ID, next, false, false, trustedArtworkID); err != nil {
		return nil, nil, err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"cardThemes", next.ID}, Value: next, CreateParent: true}, compatibilityPatch{Path: []string{"cardThemeVersions", next.ID}, Value: []cards.ThemeVersion{version}, Append: true, CreateParent: true})
	return &content.CommandResult{ThemeID: next.ID, CardTheme: &next, Changed: true, UpdatedAt: next.UpdatedAt}, patches, nil
}
