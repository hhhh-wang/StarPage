package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

type aiConfigurationProjection struct {
	Users     map[string]*identity.User `json:"users"`
	Providers map[string]*ai.Provider   `json:"providers"`
	Voices    map[string]ai.VoiceOption `json:"voices"`
	Music     map[string]ai.MusicOption `json:"music"`
	Styles    map[string]ai.StyleOption `json:"styles"`
	Presets   map[string]*ai.Preset     `json:"presets"`
}

type configurationRow struct {
	table, id string
	fields    map[string]any
}

func configurationRows(state aiConfigurationProjection) ([]configurationRow, error) {
	rows := []configurationRow{}
	for _, id := range sortedIDs(state.Voices) {
		v := state.Voices[id]
		if id == "" || v.ID != id {
			return nil, errors.New("voice catalog identity is invalid")
		}
		rows = append(rows, configurationRow{"voice_catalog", id, map[string]any{"id": id, "name": v.Name, "description": v.Description, "gender": v.Gender, "age": v.Age, "style": v.Style, "preview_text": v.PreviewText, "copyright_file_url": v.CopyrightFileURL, "provider_voice_id": v.ProviderVoiceID, "premium": v.Premium, "enabled": v.Enabled}})
	}
	for _, id := range sortedIDs(state.Music) {
		v := state.Music[id]
		if id == "" || v.ID != id {
			return nil, errors.New("music catalog identity is invalid")
		}
		rows = append(rows, configurationRow{"music_catalog", id, map[string]any{"id": id, "title": v.Title, "mood": v.Mood, "duration_seconds": v.Duration, "tags": v.Tags, "copyright_status": v.Copyright, "copyright_file_url": v.CopyrightFileURL, "provider_track_id": v.ProviderTrackID, "preview_url": v.PreviewURL, "premium": v.Premium, "enabled": v.Enabled}})
	}
	for _, id := range sortedIDs(state.Styles) {
		v := state.Styles[id]
		if id == "" || v.ID != id {
			return nil, errors.New("style catalog identity is invalid")
		}
		rows = append(rows, configurationRow{"style_catalog", id, map[string]any{"id": id, "name": v.Name, "category": v.Category, "prompt": v.Prompt, "preview_url": v.PreviewURL, "tags": v.Tags, "version": v.Version, "enabled": v.Enabled}})
	}
	for _, id := range sortedIDs(state.Presets) {
		v := state.Presets[id]
		if v == nil || id == "" || v.ID != id || !v.Official && state.Users[v.OwnerID] == nil || v.OwnerID != "" && state.Users[v.OwnerID] == nil {
			return nil, errors.New("tool preset identity or ownership is invalid")
		}
		rows = append(rows, configurationRow{"tool_presets", id, map[string]any{"id": id, "owner_id": nullableValue(v.OwnerID), "name": v.Name, "description": v.Description, "prompt": v.Prompt, "official": v.Official, "tool_key": v.ToolKey, "last_used_at": v.LastUsedAt, "created_at": v.CreatedAt}})
	}
	return rows, nil
}

func syncAIConfigurationProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous aiConfigurationProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	rows, err := configurationRows(current)
	if err != nil {
		return err
	}
	previousRows, err := configurationRows(previous)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	prior := map[string]map[string]any{}
	for _, row := range previousRows {
		prior[row.table+":"+row.id] = row.fields
	}
	wanted := map[string][]string{}
	wantedKeys := map[string]bool{}
	for _, row := range rows {
		wanted[row.table] = append(wanted[row.table], row.id)
		wantedKeys[row.table+":"+row.id] = true
	}
	for _, table := range []string{"voice_catalog", "music_catalog", "style_catalog", "tool_presets"} {
		if initial {
			var unmatched bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM `+pgx.Identifier{table}.Sanitize()+` WHERE NOT(id=ANY(COALESCE($1::text[],'{}'::text[]))))`, wanted[table]).Scan(&unmatched); err != nil {
				return err
			}
			if unmatched {
				return errors.New("initial AI catalog contains SQL records absent from the compatibility snapshot")
			}
		}
	}
	for _, row := range rows {
		if initial {
			if _, err := existingProjectionRow(ctx, tx, row.table, row.id, row.fields); err != nil {
				return err
			}
		} else {
			if projectionEqual(row.fields, prior[row.table+":"+row.id]) {
				continue
			}
			if row.table == "tool_presets" {
				old, next := previous.Presets[row.id], current.Presets[row.id]
				if old != nil && (old.OwnerID != next.OwnerID || old.Official != next.Official || !old.CreatedAt.Equal(next.CreatedAt)) {
					return errors.New("original tool preset ownership and creation time cannot be changed")
				}
			}
		}
		if err := upsertDomainFields(ctx, tx, row.table, "id", row.fields); err != nil {
			return err
		}
	}
	if !initial {
		for _, row := range previousRows {
			if wantedKeys[row.table+":"+row.id] {
				continue
			}
			if _, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{row.table}.Sanitize()+` WHERE id=$1`, row.id); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(current.Providers) {
		provider := current.Providers[id]
		if provider == nil || provider.ID != id {
			return errors.New("AI provider identity is invalid")
		}
		if !initial && projectionEqual(provider, previous.Providers[id]) {
			continue
		}
		fields := map[string]any{"last_checked_at": provider.LastCheckedAt}
		if initial {
			if err := backfillSourceTimestamps(ctx, tx, "ai_providers", "id", id, fields); err != nil {
				return err
			}
		} else {
			metadata, err := json.Marshal(timestampsFromFields(fields))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE ai_providers SET source_timestamps=$2::jsonb WHERE id=$1`, id, string(metadata)); err != nil {
				return err
			}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE application_state SET ai_configuration_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
