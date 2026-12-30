-- +goose Up
-- 旧的导出元数据保留空来源。新任务以 generation_jobs.id 作为本表主键。
ALTER TABLE video_exports
  ADD COLUMN schema_version integer,
  ADD COLUMN project_snapshot jsonb,
  ADD COLUMN source_hash text,
  ADD CONSTRAINT video_exports_frozen_source CHECK (
    (schema_version IS NULL AND project_snapshot IS NULL AND source_hash IS NULL)
    OR (schema_version IS NOT NULL AND schema_version=1 AND format='mp4'
        AND project_snapshot IS NOT NULL AND jsonb_typeof(project_snapshot)='object'
        AND source_hash IS NOT NULL AND source_hash ~ '^[a-f0-9]{64}$'
        AND (project_snapshot->>'jobId') IS NOT DISTINCT FROM id
        AND (project_snapshot#>>'{project,ownerId}') IS NOT DISTINCT FROM user_id
        AND (project_snapshot#>>'{project,workId}') IS NOT DISTINCT FROM work_id)
  );
ALTER TABLE video_exports ENABLE ROW LEVEL SECURITY;
ALTER TABLE video_exports FORCE ROW LEVEL SECURITY;
CREATE POLICY video_exports_worker ON video_exports
  USING (current_setting('app.repository_projection',true)='1')
  WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
SELECT set_config('app.repository_projection','1',true);
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM video_exports WHERE project_snapshot IS NOT NULL) THEN
    RAISE EXCEPTION 'frozen video export sources exist; downgrade would discard project snapshots';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY video_exports_worker ON video_exports;
ALTER TABLE video_exports NO FORCE ROW LEVEL SECURITY;
ALTER TABLE video_exports DISABLE ROW LEVEL SECURITY;
ALTER TABLE video_exports DROP CONSTRAINT video_exports_frozen_source,
  DROP COLUMN schema_version, DROP COLUMN project_snapshot, DROP COLUMN source_hash;
