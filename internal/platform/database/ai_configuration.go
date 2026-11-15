package database

import (
	"context"
	"sort"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

var _ ai.ConfigurationRepository = (*StateStore)(nil)

func (s *StateStore) LoadAdminProviderCatalog(ctx context.Context, actor identity.Actor) (*ai.ProviderCatalog, error) {
	result := &ai.ProviderCatalog{}
	err := s.readPlatform(ctx, actor, "ai", "ai.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result.Providers, err = queryDomainRows[ai.Provider](ctx, tx, `SELECT jsonb_build_object('id',id,'name',name,'kind',kind,'baseUrl',base_url,'status',status,'priority',priority,'capacity',capacity,'lastCheckedAt',last_checked_at,'source_timestamps',source_timestamps,'keyConfigured',COALESCE((config->>'keyConfigured')::boolean,false),'models',config->'models','circuitState',COALESCE(config->>'circuitState',''),'circuitFailures',COALESCE((config->>'circuitFailures')::integer,0),'circuitOpenedAt',config->'circuitOpenedAt','circuitRetryAt',config->'circuitRetryAt') FROM ai_providers`, nil)
		if err != nil {
			return err
		}
		result.Models, err = queryDomainRows[ai.ModelInfo](ctx, tx, `SELECT jsonb_build_object('id',id,'providerId',provider_id,'name',name,'capabilities',capabilities,'enabled',enabled,'weight',weight,'upstreamCostMicros',unit_cost_micros) FROM ai_models`, nil)
		if err != nil {
			return err
		}
		sort.Slice(result.Providers, func(i, j int) bool {
			a, b := result.Providers[i], result.Providers[j]
			return a.Priority < b.Priority || a.Priority == b.Priority && a.ID < b.ID
		})
		sort.Slice(result.Models, func(i, j int) bool { return result.Models[i].ID < result.Models[j].ID })
		return nil
	})
	return result, err
}

func loadCreativeCatalog(ctx context.Context, tx pgx.Tx, enabledOnly bool) (*ai.CreativeCatalog, error) {
	result := &ai.CreativeCatalog{}
	var err error
	result.Voices, err = queryDomainRows[ai.VoiceOption](ctx, tx, `SELECT to_jsonb(v) FROM voice_catalog v WHERE NOT $1 OR enabled`, nil, enabledOnly)
	if err != nil {
		return nil, err
	}
	result.Music, err = queryDomainRows[ai.MusicOption](ctx, tx, `SELECT to_jsonb(m) FROM music_catalog m WHERE NOT $1 OR enabled`, map[string]string{"duration_seconds": "durationSeconds"}, enabledOnly)
	if err != nil {
		return nil, err
	}
	result.Styles, err = queryDomainRows[ai.StyleOption](ctx, tx, `SELECT to_jsonb(a) FROM style_catalog a WHERE NOT $1 OR enabled`, nil, enabledOnly)
	if err != nil {
		return nil, err
	}
	ai.SortCreativeCatalog(result)
	return result, nil
}

func (s *StateStore) LoadAdminCreativeCatalog(ctx context.Context, actor identity.Actor) (*ai.CreativeCatalog, error) {
	var result *ai.CreativeCatalog
	err := s.readPlatform(ctx, actor, "ai", "ai.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = loadCreativeCatalog(ctx, tx, false)
		return err
	})
	return result, err
}

func (s *StateStore) LoadCreativeCatalog(ctx context.Context, actor identity.Actor) (*ai.CreativeCatalog, error) {
	var result *ai.CreativeCatalog
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.ai_catalog_scope','user',true)`); err != nil {
			return err
		}
		var err error
		result, err = loadCreativeCatalog(ctx, tx, true)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminOfficialPresets(ctx context.Context, actor identity.Actor) ([]ai.Preset, error) {
	var result []ai.Preset
	err := s.readPlatform(ctx, actor, "ai", "ai.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[ai.Preset](ctx, tx, `SELECT to_jsonb(p) FROM tool_presets p WHERE official`, nil)
		if err == nil {
			ai.SortPresets(result, false)
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadPresets(ctx context.Context, actor identity.Actor) ([]ai.Preset, error) {
	var result []ai.Preset
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.ai_catalog_scope','user',true)`); err != nil {
			return err
		}
		var err error
		result, err = queryDomainRows[ai.Preset](ctx, tx, `SELECT to_jsonb(p) FROM tool_presets p WHERE official OR owner_id=$1`, nil, actor.UserID)
		if err == nil {
			ai.SortPresets(result, true)
		}
		return err
	})
	return result, err
}
