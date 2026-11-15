-- +goose Up
ALTER TABLE application_state ADD COLUMN ai_configuration_projection_version integer NOT NULL DEFAULT 0 CHECK (ai_configuration_projection_version IN (0,1));
ALTER TABLE ai_providers ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE voice_catalog (
  id text PRIMARY KEY,
  name text NOT NULL,
  description text NOT NULL,
  gender text NOT NULL,
  age text NOT NULL,
  style text NOT NULL,
  preview_text text NOT NULL,
  copyright_file_url text NOT NULL,
  provider_voice_id text NOT NULL,
  premium boolean NOT NULL,
  enabled boolean NOT NULL
);
CREATE TABLE music_catalog (
  id text PRIMARY KEY,
  title text NOT NULL,
  mood text NOT NULL,
  duration_seconds integer NOT NULL,
  tags jsonb NOT NULL,
  copyright_status text NOT NULL,
  copyright_file_url text NOT NULL,
  provider_track_id text NOT NULL,
  preview_url text NOT NULL,
  premium boolean NOT NULL,
  enabled boolean NOT NULL
);
CREATE TABLE style_catalog (
  id text PRIMARY KEY,
  name text NOT NULL,
  category text NOT NULL,
  prompt text NOT NULL,
  preview_url text NOT NULL,
  tags jsonb NOT NULL,
  version integer NOT NULL,
  enabled boolean NOT NULL
);
CREATE TABLE tool_presets (
  id text PRIMARY KEY,
  owner_id text REFERENCES users(id),
  name text NOT NULL,
  description text NOT NULL,
  prompt text NOT NULL,
  official boolean NOT NULL,
  tool_key text NOT NULL,
  last_used_at timestamptz,
  created_at timestamptz NOT NULL,
  source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb,
  CHECK (official OR owner_id IS NOT NULL)
);
CREATE INDEX tool_presets_owner ON tool_presets(owner_id,created_at DESC,id);
CREATE INDEX tool_presets_official ON tool_presets(created_at DESC,id) WHERE official;

ALTER TABLE voice_catalog ENABLE ROW LEVEL SECURITY;
ALTER TABLE voice_catalog FORCE ROW LEVEL SECURITY;
ALTER TABLE music_catalog ENABLE ROW LEVEL SECURITY;
ALTER TABLE music_catalog FORCE ROW LEVEL SECURITY;
ALTER TABLE style_catalog ENABLE ROW LEVEL SECURITY;
ALTER TABLE style_catalog FORCE ROW LEVEL SECURITY;
ALTER TABLE tool_presets ENABLE ROW LEVEL SECURITY;
ALTER TABLE tool_presets FORCE ROW LEVEL SECURITY;
CREATE POLICY voice_catalog_projection ON voice_catalog USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY music_catalog_projection ON music_catalog USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY style_catalog_projection ON style_catalog USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY tool_presets_projection ON tool_presets USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY voice_catalog_read ON voice_catalog FOR SELECT USING (current_setting('app.platform_read_scope',true)='ai' OR enabled AND current_setting('app.ai_catalog_scope',true)='user');
CREATE POLICY music_catalog_read ON music_catalog FOR SELECT USING (current_setting('app.platform_read_scope',true)='ai' OR enabled AND current_setting('app.ai_catalog_scope',true)='user');
CREATE POLICY style_catalog_read ON style_catalog FOR SELECT USING (current_setting('app.platform_read_scope',true)='ai' OR enabled AND current_setting('app.ai_catalog_scope',true)='user');
CREATE POLICY tool_presets_read ON tool_presets FOR SELECT USING (official AND (current_setting('app.platform_read_scope',true)='ai' OR current_setting('app.ai_catalog_scope',true)='user') OR owner_id=current_setting('app.user_id',true));

-- +goose Down
-- +goose StatementBegin
DO $$ DECLARE saved jsonb; BEGIN
  SELECT payload INTO saved FROM application_state WHERE id='default' AND ai_configuration_projection_version=1;
  IF EXISTS(SELECT 1 FROM voice_catalog v WHERE to_jsonb(v) IS DISTINCT FROM jsonb_build_object(
    'id',v.id,'name',saved->'voices'->v.id->'name','description',saved->'voices'->v.id->'description',
    'gender',saved->'voices'->v.id->'gender','age',saved->'voices'->v.id->'age','style',saved->'voices'->v.id->'style',
    'preview_text',saved->'voices'->v.id->'previewText','copyright_file_url',saved->'voices'->v.id->'copyrightFileUrl',
    'provider_voice_id',saved->'voices'->v.id->'providerVoiceId','premium',saved->'voices'->v.id->'premium','enabled',saved->'voices'->v.id->'enabled')) OR
    EXISTS(SELECT 1 FROM music_catalog m WHERE to_jsonb(m) IS DISTINCT FROM jsonb_build_object(
    'id',m.id,'title',saved->'music'->m.id->'title','mood',saved->'music'->m.id->'mood','duration_seconds',saved->'music'->m.id->'durationSeconds',
    'tags',saved->'music'->m.id->'tags','copyright_status',saved->'music'->m.id->'copyrightStatus',
    'copyright_file_url',saved->'music'->m.id->'copyrightFileUrl','provider_track_id',saved->'music'->m.id->'providerTrackId',
    'preview_url',COALESCE(saved->'music'->m.id->>'previewUrl',''),'premium',saved->'music'->m.id->'premium','enabled',saved->'music'->m.id->'enabled')) OR
    EXISTS(SELECT 1 FROM style_catalog a WHERE to_jsonb(a) IS DISTINCT FROM jsonb_build_object(
    'id',a.id,'name',saved->'styles'->a.id->'name','category',saved->'styles'->a.id->'category','prompt',saved->'styles'->a.id->'prompt',
    'preview_url',saved->'styles'->a.id->'previewUrl','tags',saved->'styles'->a.id->'tags','version',saved->'styles'->a.id->'version','enabled',saved->'styles'->a.id->'enabled')) OR
    EXISTS(SELECT 1 FROM tool_presets p WHERE to_jsonb(p)-'source_timestamps' IS DISTINCT FROM jsonb_build_object(
    'id',p.id,'owner_id',NULLIF(saved->'presets'->p.id->>'ownerId',''),'name',saved->'presets'->p.id->'name',
    'description',saved->'presets'->p.id->'description','prompt',saved->'presets'->p.id->'prompt','official',saved->'presets'->p.id->'official',
    'tool_key',COALESCE(saved->'presets'->p.id->>'toolKey',''),
    'last_used_at',regexp_replace(saved->'presets'->p.id->>'lastUsedAt','([.][[:digit:]]{6})[[:digit:]]+','\1')::timestamptz,
    'created_at',regexp_replace(saved->'presets'->p.id->>'createdAt','([.][[:digit:]]{6})[[:digit:]]+','\1')::timestamptz)
    OR COALESCE(p.source_timestamps->'values'->>'created_at','')<>COALESCE(saved->'presets'->p.id->>'createdAt','')
    OR COALESCE(p.source_timestamps->'values'->>'last_used_at','')<>COALESCE(saved->'presets'->p.id->>'lastUsedAt','')) OR
    EXISTS(SELECT 1 FROM ai_providers p WHERE p.source_timestamps<>'{}'::jsonb AND (
      COALESCE(p.source_timestamps->'values'->>'last_checked_at','')<>COALESCE(saved->'providers'->p.id->>'lastCheckedAt','') OR
      p.last_checked_at IS DISTINCT FROM regexp_replace(saved->'providers'->p.id->>'lastCheckedAt','([.][[:digit:]]{6})[[:digit:]]+','\1')::timestamptz))
  THEN RAISE EXCEPTION 'AI catalog relational data differs from the compatibility snapshot; downgrade would discard data'; END IF;
END $$;
-- +goose StatementEnd
DROP TABLE tool_presets;
DROP TABLE style_catalog;
DROP TABLE music_catalog;
DROP TABLE voice_catalog;
ALTER TABLE ai_providers DROP COLUMN source_timestamps;
ALTER TABLE application_state DROP COLUMN ai_configuration_projection_version;
