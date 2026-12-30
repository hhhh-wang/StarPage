package database

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
)

type creativeProjection struct {
	editorProjection
	Videos        map[string]*video.Project        `json:"videos"`
	Themes        map[string]*cards.Theme          `json:"cardThemes"`
	ThemeVersions map[string][]*cards.ThemeVersion `json:"cardThemeVersions"`
	Sets          map[string]*cards.Set            `json:"cardSets"`
	Cards         map[string]*cards.Card           `json:"cardsById"`
}

func syncCreativeProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous creativeProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.creative_backfill',$1,true)`, map[bool]string{true: "1", false: ""}[initial]); err != nil {
		return err
	}
	if initial {
		if err := validateInitialCreativeRows(ctx, tx, current); err != nil {
			return err
		}
	}
	if err := syncCreativeParentTimestamps(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	seenShots := map[string]bool{}
	for _, workID := range sortedIDs(current.Videos) {
		value := current.Videos[workID]
		work := current.Works[workID]
		if value == nil || value.WorkID != workID || work == nil || work.Type != content.WorkTypeVideo || value.OwnerID != work.OwnerID || current.Users[value.OwnerID] == nil {
			return errors.New("video project ownership is invalid")
		}
		for _, shot := range value.Shots {
			if shot.ID == "" || seenShots[shot.ID] {
				return errors.New("video shot identities are missing or shared by different projects")
			}
			seenShots[shot.ID] = true
		}
		if !initial && projectionEqual(value, previous.Videos[workID]) {
			continue
		}
		fields := map[string]any{"work_id": workID, "owner_id": value.OwnerID, "step": value.Step, "theme": value.Theme, "genre": value.Genre,
			"script": value.Script, "summary": value.Summary, "moral": value.Moral, "style": value.Style, "ratio": value.Ratio, "duration_seconds": value.Duration,
			"voice": value.Voice, "music_id": value.MusicID, "music_title": value.MusicTitle, "subtitle_style": value.SubtitleStyle, "subtitle_font_size": value.SubtitleFontSize,
			"subtitle_position": value.SubtitlePosition, "cover_title": value.CoverTitle, "cover_subtitle": value.CoverSubtitle, "cover_url": value.CoverURL,
			"agreement_version": value.AgreementVersion, "agreement_accepted_at": value.AgreementAcceptedAt, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "source_shots_present": value.Shots != nil}
		if initial {
			if err := validateInitialCreativeRow(ctx, tx, "video_projects", "work_id", workID, fields, map[string]any{"source_shots_present": nil}); err != nil {
				return err
			}
		}
		if initial || !projectionEqual(value, previous.Videos[workID]) {
			if err := upsertDomainFields(ctx, tx, "video_projects", "work_id", fields); err != nil {
				return err
			}
		}
		ids := []string{}
		for position, shot := range value.Shots {
			ids = append(ids, shot.ID)
			fields := map[string]any{"id": shot.ID, "work_id": workID, "shot_index": shot.Index, "source_position": position, "title": shot.Title,
				"narration": shot.Narration, "visual": shot.Visual, "prompt": shot.Prompt, "image_url": shot.ImageURL, "clip_url": shot.ClipURL,
				"duration_seconds": shot.Duration, "transition": shot.Transition, "transition_duration": shot.TransitionDuration, "subtitle": shot.Subtitle, "status": shot.Status}
			if initial {
				if err := validateIdentityInitial(ctx, tx, "video_shots", shot.ID, fields, map[string]any{"source_position": nil, "transition_duration": 0.5}, false); err != nil {
					return err
				}
			}
			var oldWork string
			if err := tx.QueryRow(ctx, `SELECT work_id FROM video_shots WHERE id=$1`, shot.ID).Scan(&oldWork); err == nil && oldWork != workID {
				return errors.New("saved video shot belongs to a different project")
			} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err := upsertDomainFields(ctx, tx, "video_shots", "id", fields); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM video_shots WHERE work_id=$1 AND NOT(id=ANY($2::text[]))`, workID, ids); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Themes) {
		value := current.Themes[id]
		if value == nil || value.ID != id {
			return errors.New("card theme identity is invalid")
		}
		fields := map[string]any{"id": id, "name": value.Name, "faction": value.Faction, "description": value.Description, "cover_url": value.CoverURL,
			"color": value.Color, "tags": value.Tags, "prompt": value.Prompt, "version": value.Version, "enabled": value.Enabled, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateInitialCreativeRow(ctx, tx, "card_themes", "id", id, fields, map[string]any{"version": 0, "enabled": true}); err != nil {
				return err
			}
		}
		if initial || !projectionEqual(value, previous.Themes[id]) {
			if err := upsertDomainFields(ctx, tx, "card_themes", "id", fields); err != nil {
				return err
			}
		}
	}
	if initial || !projectionEqual(current.ThemeVersions, previous.ThemeVersions) {
		if err := syncCardThemeHistory(ctx, tx, current, initial); err != nil {
			return err
		}
	}
	setIDs := map[string]bool{}
	for _, workID := range sortedIDs(current.Sets) {
		value := current.Sets[workID]
		work := current.Works[workID]
		if value == nil || value.WorkID != workID || value.ID != workID || setIDs[value.ID] || work == nil || work.Type != content.WorkTypeCard || work.OwnerID != value.OwnerID || current.Themes[value.ThemeID] == nil {
			return errors.New("card set ownership or theme is invalid")
		}
		setIDs[value.ID] = true
		fields := map[string]any{"id": value.ID, "work_id": workID, "owner_id": value.OwnerID, "theme_id": value.ThemeID, "name": value.Name,
			"description": value.Description, "mode": value.Mode, "card_count": value.CardCount, "step": value.Step, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "card_sets", value.ID, fields, nil, false); err != nil {
				return err
			}
		}
		if initial || !projectionEqual(value, previous.Sets[workID]) {
			if err := upsertDomainFields(ctx, tx, "card_sets", "id", fields); err != nil {
				return err
			}
		}
	}
	sets := map[string]*cards.Set{}
	for _, value := range current.Sets {
		sets[value.ID] = value
	}
	for _, id := range sortedIDs(current.Cards) {
		value := current.Cards[id]
		if value == nil || value.ID != id || sets[value.SetID] == nil || sets[value.SetID].OwnerID != value.OwnerID {
			return errors.New("card ownership is invalid")
		}
		if old := previous.Cards[id]; old != nil && (old.SetID != value.SetID || old.OwnerID != value.OwnerID) {
			return errors.New("saved card identity cannot move to another set or owner")
		}
		fields := map[string]any{"id": id, "set_id": value.SetID, "owner_id": value.OwnerID, "card_index": value.Index, "type": value.Type, "name": value.Name,
			"title": value.Title, "rarity": value.Rarity, "role": value.Role, "cost": value.Cost, "attack": value.Attack, "health": value.Health, "element": value.Element,
			"skill_name": value.SkillName, "skill_description": value.SkillDescription, "backstory": value.Backstory, "image_url": value.ImageURL,
			"back_color": value.BackColor, "back_text": value.BackText, "status": value.Status, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "cards", id, fields, nil, false); err != nil {
				return err
			}
		}
		if initial || !projectionEqual(value, previous.Cards[id]) {
			var ownerID, setID string
			if err := tx.QueryRow(ctx, `SELECT owner_id,set_id FROM cards WHERE id=$1`, id).Scan(&ownerID, &setID); err == nil && (ownerID != value.OwnerID || setID != value.SetID) {
				return errors.New("saved SQL card belongs to a different set or owner")
			} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err := upsertDomainFields(ctx, tx, "cards", "id", fields); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(previous.Cards) {
		if current.Cards[id] == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM cards WHERE id=$1`, id); err != nil {
				return err
			}
		}
	}
	for _, workID := range sortedIDs(previous.Sets) {
		if current.Sets[workID] == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM card_sets WHERE work_id=$1`, workID); err != nil {
				return err
			}
		}
	}
	for _, workID := range sortedIDs(previous.Videos) {
		if current.Videos[workID] == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM video_projects WHERE work_id=$1`, workID); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(previous.Themes) {
		if current.Themes[id] == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM card_themes WHERE id=$1`, id); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.creative_backfill','',true)`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET creative_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func syncCardThemeHistory(ctx context.Context, tx pgx.Tx, current creativeProjection, initial bool) error {
	seen := map[string]bool{}
	for _, themeID := range sortedIDs(current.ThemeVersions) {
		for _, value := range current.ThemeVersions[themeID] {
			if value == nil || value.ID == "" || seen[value.ID] || value.ThemeID != themeID || value.Snapshot.ID != themeID || value.Snapshot.Version != value.Version {
				return errors.New("card theme history identity is invalid")
			}
			seen[value.ID] = true
			fields := map[string]any{"id": value.ID, "theme_id": themeID, "version": value.Version, "schema_version": 1, "snapshot": value.Snapshot, "created_at": value.CreatedAt}
			var stored []byte
			err := tx.QueryRow(ctx, `SELECT to_jsonb(v) FROM card_theme_versions v WHERE id=$1`, value.ID).Scan(&stored)
			if err == nil {
				var row map[string]any
				if err := json.Unmarshal(stored, &row); err != nil {
					return err
				}
				if err := compareProjectionFields("card_theme_versions", row, fields); err != nil {
					return err
				}
				if err := validateSourceTimestampFields("card_theme_versions", row, fields); err != nil {
					return err
				}
				if initial {
					if err := backfillSourceTimestamps(ctx, tx, "card_theme_versions", "id", value.ID, map[string]any{"created_at": value.CreatedAt}); err != nil {
						return err
					}
				}
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err := upsertDomainFields(ctx, tx, "card_theme_versions", "id", fields); err != nil {
				return err
			}
		}
	}
	return nil
}

func syncCreativeParentTimestamps(ctx context.Context, tx pgx.Tx, current, previous creativeProjection, initial bool) error {
	for _, id := range sortedIDs(current.Works) {
		value := current.Works[id]
		if value == nil || !initial && projectionEqual(value, previous.Works[id]) {
			continue
		}
		if err := writeCreativeParentTimestamps(ctx, tx, current.Users[value.OwnerID], "works", id, map[string]any{"created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "published_at": value.PublishedAt, "deleted_at": value.DeletedAt}, initial); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Series) {
		value := current.Series[id]
		if value == nil || !initial && projectionEqual(value, previous.Series[id]) {
			continue
		}
		if err := writeCreativeParentTimestamps(ctx, tx, current.Users[value.OwnerID], "series", id, map[string]any{"created_at": value.CreatedAt, "updated_at": value.UpdatedAt}, initial); err != nil {
			return err
		}
	}
	return nil
}

func writeCreativeParentTimestamps(ctx context.Context, tx pgx.Tx, owner *identity.User, table, id string, fields map[string]any, initial bool) error {
	if owner == nil || owner.ID == "" {
		return errors.New("creative timestamp owner is missing")
	}
	// Works and series keep owner-scoped row policies during projection backfills.
	if err := setOwnerContext(ctx, tx, owner.ID, owner.OrganizationID); err != nil {
		return err
	}
	if initial {
		return backfillSourceTimestamps(ctx, tx, table, "id", id, fields)
	}
	metadata := timestampsFromFields(fields)
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	query := `UPDATE ` + pgx.Identifier{table}.Sanitize() + ` SET source_timestamps=$2::jsonb WHERE id=$1`
	args := []any{id, string(encoded)}
	for _, column := range sortedIDs(fields) {
		args = append(args, fields[column])
		query += ` AND ` + pgx.Identifier{column}.Sanitize() + ` IS NOT DISTINCT FROM $` + strconv.Itoa(len(args))
	}
	command, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("creative source timestamps differ from current SQL values")
	}
	return nil
}

func creativeTableExists(ctx context.Context, tx pgx.Tx, table string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=current_schema() AND c.relname=$1 AND c.relkind='r')`, table).Scan(&exists)
	return exists, err
}

func validateInitialCreativeRow(ctx context.Context, tx pgx.Tx, table, key, id string, fields, defaults map[string]any) error {
	var body []byte
	err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM `+pgx.Identifier{table}.Sanitize()+` r WHERE `+pgx.Identifier{key}.Sanitize()+`=$1`, id).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var row map[string]any
	if err := json.Unmarshal(body, &row); err != nil {
		return err
	}
	if err := validateSourceTimestampFields(table, row, fields); err != nil {
		return err
	}
	if saved, exists := row["source_timestamps"]; exists {
		encoded, err := json.Marshal(saved)
		if err != nil {
			return err
		}
		metadata, err := readSourceTimestamps(encoded)
		if err != nil {
			return err
		}
		if len(metadata.Values) > 0 {
			defaults = nil
		}
	}
	if table == "video_shots" && row["source_position"] != nil {
		defaults = nil
	}
	expected := map[string]any{}
	for column, value := range fields {
		expected[column] = value
	}
	for column, value := range defaults {
		if projectionEqual(row[column], value) {
			delete(expected, column)
		}
	}
	return compareProjectionFields(table, row, expected)
}

func validateInitialCreativeRows(ctx context.Context, tx pgx.Tx, current creativeProjection) error {
	projects, themes, sets, cardsByID, shots := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for id, value := range current.Videos {
		projects[id] = true
		if value != nil {
			for _, shot := range value.Shots {
				shots[shot.ID] = true
			}
		}
	}
	for id := range current.Themes {
		themes[id] = true
	}
	for id := range current.Sets {
		sets[id] = true
	}
	for id := range current.Cards {
		cardsByID[id] = true
	}
	for _, source := range []struct {
		table, key string
		ids        map[string]bool
	}{{"video_projects", "work_id", projects}, {"video_shots", "id", shots}, {"card_themes", "id", themes}, {"card_sets", "work_id", sets}, {"cards", "id", cardsByID}} {
		rows, err := tx.Query(ctx, `SELECT `+pgx.Identifier{source.key}.Sanitize()+` FROM `+pgx.Identifier{source.table}.Sanitize())
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if !source.ids[id] {
				rows.Close()
				return errors.New("initial creative source omits an existing SQL record")
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
