-- +goose Up
ALTER TABLE generation_jobs ADD COLUMN cost_source text NOT NULL DEFAULT ''
  CHECK (cost_source IN ('','reported','estimated','local','fallback','mixed'));
ALTER TABLE job_attempts
  ADD COLUMN provider_key text NOT NULL DEFAULT '',
  ADD COLUMN model_key text NOT NULL DEFAULT '',
  ADD COLUMN timeout_seconds integer NOT NULL DEFAULT 0 CHECK (timeout_seconds >= 0),
  ADD COLUMN timed_out boolean NOT NULL DEFAULT false,
  ADD COLUMN cost_micros bigint NOT NULL DEFAULT 0 CHECK (cost_micros >= 0),
  ADD COLUMN cost_source text NOT NULL DEFAULT '' CHECK (cost_source IN ('','reported','estimated','local','fallback'));
ALTER TABLE usage_records
  ADD COLUMN attempt_no integer CHECK (attempt_no > 0),
  ADD COLUMN cost_source text NOT NULL DEFAULT '' CHECK (cost_source IN ('','reported','estimated')),
  ADD CONSTRAINT usage_records_attempt_unique UNIQUE (job_id,attempt_no);

-- 只有迁移时确实在执行且有开始时间的旧任务能提供尝试凭据。
SELECT set_config('app.repository_projection','1',true),set_config('app.platform_read_scope','jobs',true);
INSERT INTO job_attempts(id, job_id, attempt_no, provider_id, provider_key, model_key, status, started_at)
SELECT 'attempt:'||id||':'||attempts,id,attempts,provider_id,provider_key,model_key,status,started_at
FROM generation_jobs WHERE status='running' AND attempts>0 AND started_at IS NOT NULL
  AND deleted_at IS NULL AND input->>'systemKind' IS DISTINCT FROM 'publication_moderation'
ON CONFLICT (job_id,attempt_no) DO NOTHING;

ALTER TABLE job_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE job_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY job_attempts_projection ON job_attempts USING (current_setting('app.repository_projection',true)='1')
  WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY job_attempts_platform ON job_attempts FOR SELECT USING (
  current_setting('app.platform_read_scope',true)='jobs' AND EXISTS (SELECT 1 FROM generation_jobs j WHERE j.id=job_id AND j.deleted_at IS NULL)
);
ALTER TABLE usage_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE usage_records FORCE ROW LEVEL SECURITY;
CREATE POLICY usage_records_projection ON usage_records USING (current_setting('app.repository_projection',true)='1')
  WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
SELECT set_config('app.repository_projection','1',true),set_config('app.platform_read_scope','jobs',true);
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM job_attempts WHERE timeout_seconds>0 OR cost_source<>'')
    OR EXISTS (SELECT 1 FROM usage_records WHERE attempt_no IS NOT NULL)
    OR EXISTS (SELECT 1 FROM generation_jobs WHERE cost_source<>'') THEN
    RAISE EXCEPTION 'generation attempts and costs exist; downgrade would discard evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY usage_records_projection ON usage_records;
ALTER TABLE usage_records NO FORCE ROW LEVEL SECURITY;
ALTER TABLE usage_records DISABLE ROW LEVEL SECURITY;
DROP POLICY job_attempts_projection ON job_attempts;
DROP POLICY job_attempts_platform ON job_attempts;
ALTER TABLE job_attempts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE job_attempts DISABLE ROW LEVEL SECURITY;
ALTER TABLE usage_records DROP CONSTRAINT usage_records_attempt_unique, DROP COLUMN cost_source, DROP COLUMN attempt_no;
ALTER TABLE job_attempts DROP COLUMN cost_source, DROP COLUMN cost_micros, DROP COLUMN timed_out,
  DROP COLUMN timeout_seconds, DROP COLUMN model_key, DROP COLUMN provider_key;
ALTER TABLE generation_jobs DROP COLUMN cost_source;
