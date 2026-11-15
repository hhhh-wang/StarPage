-- +goose Up
ALTER TABLE application_state ADD COLUMN creative_projection_version integer NOT NULL DEFAULT 0 CHECK (creative_projection_version IN (0,1));
ALTER TABLE works ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE series ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE video_projects ALTER COLUMN duration_seconds TYPE double precision USING duration_seconds::double precision,
  ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb,ADD COLUMN source_shots_present boolean;
ALTER TABLE video_shots ALTER COLUMN duration_seconds TYPE double precision USING duration_seconds::double precision,
  ADD COLUMN transition_duration double precision NOT NULL DEFAULT 0.5 CHECK (transition_duration>=0 AND transition_duration<=1.5),
  ADD COLUMN source_position integer CHECK (source_position>=0);
ALTER TABLE video_shots DROP CONSTRAINT video_shots_work_id_shot_index_key;
ALTER TABLE video_shots ADD CONSTRAINT video_shots_work_id_shot_index_key UNIQUE(work_id,shot_index) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE video_shots ADD CONSTRAINT video_shots_work_id_source_position_key UNIQUE(work_id,source_position) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE card_themes ADD COLUMN version integer NOT NULL DEFAULT 0 CHECK (version>=0),
  ADD COLUMN enabled boolean NOT NULL DEFAULT true,ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE card_sets ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE cards ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE cards DROP CONSTRAINT cards_set_id_card_index_key;
ALTER TABLE cards ADD CONSTRAINT cards_set_id_card_index_key UNIQUE(set_id,card_index) DEFERRABLE INITIALLY DEFERRED;

DROP TRIGGER video_projects_touch_updated_at ON video_projects;
CREATE TRIGGER video_projects_touch_updated_at BEFORE UPDATE ON video_projects FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER video_shots_touch_updated_at ON video_shots;
CREATE TRIGGER video_shots_touch_updated_at BEFORE UPDATE ON video_shots FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER card_themes_touch_updated_at ON card_themes;
CREATE TRIGGER card_themes_touch_updated_at BEFORE UPDATE ON card_themes FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER card_sets_touch_updated_at ON card_sets;
CREATE TRIGGER card_sets_touch_updated_at BEFORE UPDATE ON card_sets FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER cards_touch_updated_at ON cards;
CREATE TRIGGER cards_touch_updated_at BEFORE UPDATE ON cards FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

CREATE TABLE card_theme_versions (
  id text PRIMARY KEY,theme_id text NOT NULL,version integer NOT NULL CHECK (version>=0),
  schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version=1),snapshot jsonb NOT NULL,created_at timestamptz NOT NULL,
  source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX card_theme_versions_history_idx ON card_theme_versions(theme_id,created_at DESC,id);

-- +goose StatementBegin
CREATE FUNCTION starpage_card_theme_version_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND current_setting('app.repository_projection',true)='1' AND current_setting('app.creative_backfill',true)='1' THEN RETURN NEW; END IF;
  IF TG_OP='DELETE' OR NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'card theme history is immutable'; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER card_theme_versions_immutable BEFORE UPDATE OR DELETE ON card_theme_versions FOR EACH ROW EXECUTE FUNCTION starpage_card_theme_version_immutable();

ALTER TABLE video_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE video_projects FORCE ROW LEVEL SECURITY;
CREATE POLICY video_projects_owner ON video_projects USING (owner_id=current_setting('app.user_id',true)) WITH CHECK (owner_id=current_setting('app.user_id',true) AND EXISTS(SELECT 1 FROM works w WHERE w.id=video_projects.work_id AND w.owner_id=current_setting('app.user_id',true) AND w.type='video'));
CREATE POLICY video_projects_projection ON video_projects USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE video_shots ENABLE ROW LEVEL SECURITY;
ALTER TABLE video_shots FORCE ROW LEVEL SECURITY;
CREATE POLICY video_shots_owner ON video_shots USING (EXISTS(SELECT 1 FROM video_projects v WHERE v.work_id=video_shots.work_id AND v.owner_id=current_setting('app.user_id',true))) WITH CHECK (EXISTS(SELECT 1 FROM video_projects v WHERE v.work_id=video_shots.work_id AND v.owner_id=current_setting('app.user_id',true)));
CREATE POLICY video_shots_projection ON video_shots USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE card_sets ENABLE ROW LEVEL SECURITY;
ALTER TABLE card_sets FORCE ROW LEVEL SECURITY;
CREATE POLICY card_sets_owner ON card_sets USING (owner_id=current_setting('app.user_id',true)) WITH CHECK (owner_id=current_setting('app.user_id',true) AND EXISTS(SELECT 1 FROM works w WHERE w.id=card_sets.work_id AND w.owner_id=current_setting('app.user_id',true) AND w.type='card'));
CREATE POLICY card_sets_projection ON card_sets USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE cards ENABLE ROW LEVEL SECURITY;
ALTER TABLE cards FORCE ROW LEVEL SECURITY;
CREATE POLICY cards_owner ON cards USING (owner_id=current_setting('app.user_id',true) AND EXISTS(SELECT 1 FROM card_sets s WHERE s.id=cards.set_id AND s.owner_id=current_setting('app.user_id',true))) WITH CHECK (owner_id=current_setting('app.user_id',true) AND EXISTS(SELECT 1 FROM card_sets s WHERE s.id=cards.set_id AND s.owner_id=current_setting('app.user_id',true)));
CREATE POLICY cards_projection ON cards USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE card_themes ENABLE ROW LEVEL SECURITY;
ALTER TABLE card_themes FORCE ROW LEVEL SECURITY;
CREATE POLICY card_themes_catalog ON card_themes FOR SELECT USING (enabled OR EXISTS(SELECT 1 FROM card_sets s WHERE s.theme_id=card_themes.id AND s.owner_id=current_setting('app.user_id',true)));
CREATE POLICY card_themes_platform ON card_themes FOR SELECT USING (current_setting('app.platform_read_scope',true)='creative');
CREATE POLICY card_themes_projection ON card_themes USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE card_theme_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE card_theme_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY card_theme_versions_platform ON card_theme_versions FOR SELECT USING (current_setting('app.platform_read_scope',true)='creative' OR current_setting('app.file_worker',true)='1');
CREATE POLICY card_theme_versions_projection ON card_theme_versions USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE creative_projection_version<>0) OR EXISTS(SELECT 1 FROM card_theme_versions)
    OR EXISTS(SELECT 1 FROM works WHERE source_timestamps<>'{}'::jsonb) OR EXISTS(SELECT 1 FROM series WHERE source_timestamps<>'{}'::jsonb)
    OR EXISTS(SELECT 1 FROM video_projects WHERE source_timestamps<>'{}'::jsonb OR source_shots_present IS NOT NULL OR duration_seconds<>round(duration_seconds::numeric,2)::double precision)
    OR EXISTS(SELECT 1 FROM video_shots WHERE source_position IS NOT NULL OR transition_duration<>0.5 OR duration_seconds<>round(duration_seconds::numeric,2)::double precision)
    OR EXISTS(SELECT 1 FROM card_themes WHERE version<>0 OR NOT enabled OR source_timestamps<>'{}'::jsonb)
    OR EXISTS(SELECT 1 FROM card_sets WHERE source_timestamps<>'{}'::jsonb) OR EXISTS(SELECT 1 FROM cards WHERE source_timestamps<>'{}'::jsonb) THEN
    RAISE EXCEPTION 'creative downgrade would lose original precision, ordering or theme history';
  END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER video_projects_touch_updated_at ON video_projects;
CREATE TRIGGER video_projects_touch_updated_at BEFORE UPDATE ON video_projects FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER video_shots_touch_updated_at ON video_shots;
CREATE TRIGGER video_shots_touch_updated_at BEFORE UPDATE ON video_shots FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER card_themes_touch_updated_at ON card_themes;
CREATE TRIGGER card_themes_touch_updated_at BEFORE UPDATE ON card_themes FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER card_sets_touch_updated_at ON card_sets;
CREATE TRIGGER card_sets_touch_updated_at BEFORE UPDATE ON card_sets FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER cards_touch_updated_at ON cards;
CREATE TRIGGER cards_touch_updated_at BEFORE UPDATE ON cards FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP POLICY video_shots_owner ON video_shots;
DROP POLICY video_shots_projection ON video_shots;
DROP POLICY video_projects_owner ON video_projects;
DROP POLICY video_projects_projection ON video_projects;
DROP POLICY cards_owner ON cards;
DROP POLICY cards_projection ON cards;
DROP POLICY card_sets_owner ON card_sets;
DROP POLICY card_sets_projection ON card_sets;
DROP POLICY card_themes_catalog ON card_themes;
DROP POLICY card_themes_platform ON card_themes;
DROP POLICY card_themes_projection ON card_themes;
ALTER TABLE video_shots DISABLE ROW LEVEL SECURITY;
ALTER TABLE video_shots NO FORCE ROW LEVEL SECURITY;
ALTER TABLE video_projects DISABLE ROW LEVEL SECURITY;
ALTER TABLE video_projects NO FORCE ROW LEVEL SECURITY;
ALTER TABLE cards DISABLE ROW LEVEL SECURITY;
ALTER TABLE cards NO FORCE ROW LEVEL SECURITY;
ALTER TABLE card_sets DISABLE ROW LEVEL SECURITY;
ALTER TABLE card_sets NO FORCE ROW LEVEL SECURITY;
ALTER TABLE card_themes DISABLE ROW LEVEL SECURITY;
ALTER TABLE card_themes NO FORCE ROW LEVEL SECURITY;
DROP TABLE card_theme_versions;
DROP FUNCTION starpage_card_theme_version_immutable();
ALTER TABLE works DROP COLUMN source_timestamps;
ALTER TABLE series DROP COLUMN source_timestamps;
ALTER TABLE video_projects ALTER COLUMN duration_seconds TYPE numeric(8,2) USING duration_seconds::numeric,
  DROP COLUMN source_timestamps,DROP COLUMN source_shots_present;
ALTER TABLE video_shots DROP CONSTRAINT video_shots_work_id_source_position_key;
ALTER TABLE video_shots DROP CONSTRAINT video_shots_work_id_shot_index_key;
ALTER TABLE video_shots ADD CONSTRAINT video_shots_work_id_shot_index_key UNIQUE(work_id,shot_index);
ALTER TABLE video_shots ALTER COLUMN duration_seconds TYPE numeric(6,2) USING duration_seconds::numeric,
  DROP COLUMN transition_duration,DROP COLUMN source_position;
ALTER TABLE card_themes DROP COLUMN version,DROP COLUMN enabled,DROP COLUMN source_timestamps;
ALTER TABLE card_sets DROP COLUMN source_timestamps;
ALTER TABLE cards DROP CONSTRAINT cards_set_id_card_index_key;
ALTER TABLE cards ADD CONSTRAINT cards_set_id_card_index_key UNIQUE(set_id,card_index);
ALTER TABLE cards DROP COLUMN source_timestamps;
ALTER TABLE application_state DROP COLUMN creative_projection_version;
