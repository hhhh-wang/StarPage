-- +goose Up
ALTER TABLE application_state ADD COLUMN generation_projection_version integer NOT NULL DEFAULT 0 CHECK (generation_projection_version BETWEEN 0 AND 1);
ALTER TABLE generation_jobs ADD COLUMN discount_percent integer NOT NULL DEFAULT 100;
ALTER TABLE generation_jobs ADD COLUMN dead_letter boolean NOT NULL DEFAULT false;
ALTER TABLE generation_jobs ADD COLUMN business_work_id text NOT NULL DEFAULT '';
ALTER TABLE generation_jobs ADD COLUMN provider_key text NOT NULL DEFAULT '';
ALTER TABLE generation_jobs ADD COLUMN model_key text NOT NULL DEFAULT '';
ALTER TABLE generation_jobs ADD COLUMN request_key text NOT NULL DEFAULT '';
ALTER TABLE generation_jobs ADD COLUMN request_id text NOT NULL DEFAULT '';
ALTER TABLE generation_jobs ADD COLUMN request_hash text NOT NULL DEFAULT '' CHECK (request_hash='' OR request_hash ~ '^[0-9a-f]{64}$');
ALTER TABLE generation_jobs ADD COLUMN execution_key text NOT NULL DEFAULT '' CHECK (execution_key='' OR execution_key ~ '^[0-9a-f]{64}$');
ALTER TABLE generation_jobs ADD COLUMN execution_attempt integer NOT NULL DEFAULT 0 CHECK (execution_attempt>=0);
CREATE UNIQUE INDEX generation_jobs_request_key_idx ON generation_jobs(owner_id,request_key) WHERE request_key<>'';
CREATE INDEX generation_jobs_request_id_idx ON generation_jobs(owner_id,request_id) WHERE request_id<>'';
ALTER TABLE generation_jobs ADD COLUMN deleted_at timestamptz;
ALTER TABLE point_ledger ADD COLUMN ledger_order bigint CHECK (ledger_order>0);
CREATE UNIQUE INDEX point_ledger_order_idx ON point_ledger(ledger_order) WHERE ledger_order IS NOT NULL;
CREATE UNIQUE INDEX point_ledger_job_reserve_idx ON point_ledger(user_id,ref_id) WHERE type='reserve' AND ref_id IS NOT NULL AND ref_id<>'';
CREATE UNIQUE INDEX point_ledger_job_terminal_idx ON point_ledger(user_id,ref_id) WHERE type IN ('settle','release') AND ref_id IS NOT NULL AND ref_id<>'';
CREATE FUNCTION starpage_immutable_point_ledger() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND OLD.ledger_order IS NULL AND NEW.ledger_order IS NOT NULL
    AND (to_jsonb(OLD)-'ledger_order')=(to_jsonb(NEW)-'ledger_order') THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'point ledger is append-only';
END $$;
CREATE TRIGGER point_ledger_immutable BEFORE UPDATE OR DELETE ON point_ledger FOR EACH ROW EXECUTE FUNCTION starpage_immutable_point_ledger();
DROP TRIGGER point_accounts_touch_updated_at ON point_accounts;
CREATE TRIGGER point_accounts_touch_updated_at BEFORE UPDATE ON point_accounts FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

ALTER TABLE generation_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE generation_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY generation_jobs_owner_access ON generation_jobs
  USING (owner_id=current_setting('app.user_id',true))
  WITH CHECK (owner_id=current_setting('app.user_id',true));
ALTER TABLE point_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE point_accounts FORCE ROW LEVEL SECURITY;
CREATE POLICY point_accounts_owner_access ON point_accounts
  USING (user_id=current_setting('app.user_id',true))
  WITH CHECK (user_id=current_setting('app.user_id',true));
ALTER TABLE point_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE point_ledger FORCE ROW LEVEL SECURITY;
CREATE POLICY point_ledger_owner_access ON point_ledger
  USING (user_id=current_setting('app.user_id',true))
  WITH CHECK (user_id=current_setting('app.user_id',true));

-- +goose Down
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM generation_jobs WHERE business_work_id<>'' OR provider_key<>'' OR model_key<>'' OR request_key<>'' OR request_id<>'' OR execution_key<>'' OR discount_percent<>100 OR dead_letter OR deleted_at IS NOT NULL) THEN
    RAISE EXCEPTION 'generation data cannot be represented by the previous schema';
  END IF;
END $$;
DROP POLICY point_ledger_owner_access ON point_ledger;
ALTER TABLE point_ledger NO FORCE ROW LEVEL SECURITY;
ALTER TABLE point_ledger DISABLE ROW LEVEL SECURITY;
DROP POLICY point_accounts_owner_access ON point_accounts;
ALTER TABLE point_accounts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE point_accounts DISABLE ROW LEVEL SECURITY;
DROP POLICY generation_jobs_owner_access ON generation_jobs;
ALTER TABLE generation_jobs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE generation_jobs DISABLE ROW LEVEL SECURITY;
DROP TRIGGER point_accounts_touch_updated_at ON point_accounts;
CREATE TRIGGER point_accounts_touch_updated_at BEFORE UPDATE ON point_accounts FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER point_ledger_immutable ON point_ledger;
DROP FUNCTION starpage_immutable_point_ledger();
DROP INDEX point_ledger_job_terminal_idx;
DROP INDEX point_ledger_job_reserve_idx;
DROP INDEX point_ledger_order_idx;
ALTER TABLE point_ledger DROP COLUMN ledger_order;
ALTER TABLE generation_jobs DROP COLUMN deleted_at;
ALTER TABLE generation_jobs DROP COLUMN business_work_id;
ALTER TABLE generation_jobs DROP COLUMN provider_key;
ALTER TABLE generation_jobs DROP COLUMN model_key;
DROP INDEX generation_jobs_request_key_idx;
DROP INDEX generation_jobs_request_id_idx;
ALTER TABLE generation_jobs DROP COLUMN request_hash;
ALTER TABLE generation_jobs DROP COLUMN request_key;
ALTER TABLE generation_jobs DROP COLUMN request_id;
ALTER TABLE generation_jobs DROP COLUMN execution_attempt;
ALTER TABLE generation_jobs DROP COLUMN execution_key;
ALTER TABLE generation_jobs DROP COLUMN dead_letter;
ALTER TABLE generation_jobs DROP COLUMN discount_percent;
ALTER TABLE application_state DROP COLUMN generation_projection_version;
