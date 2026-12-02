-- +goose Up
-- position 是最大非空编号，count 包含旧 NULL 行；pending_count 不暴露给机构命令。
-- +goose StatementBegin
DO $$ DECLARE
  target_schema text := current_schema();
  prior_scope text := current_setting('app.statistics_scope', true);
  entries bigint;
  assigned bigint;
  highest bigint;
  initialized integer;
  snapshot_count bigint;
  invalid_slots boolean;
BEGIN
  PERFORM pg_advisory_xact_lock(hashtextextended(target_schema || '.application_state.default', 0));
  EXECUTE format('LOCK TABLE %I.point_ledger IN ACCESS EXCLUSIVE MODE NOWAIT', target_schema);
  PERFORM set_config('app.statistics_scope', 'platform', true);
  EXECUTE format('SELECT count(*),count(ledger_order),COALESCE(max(ledger_order),0) FROM %I.point_ledger', target_schema)
    INTO entries,assigned,highest;
  IF highest>entries OR (assigned=entries AND highest<>entries) THEN
    RAISE EXCEPTION 'point ledger has a noncanonical existing order; migration cannot renumber history';
  END IF;
  EXECUTE format('SELECT generation_projection_version,CASE WHEN payload->''ledger'' IS NULL OR payload->''ledger''=''null''::jsonb THEN 0 WHEN jsonb_typeof(payload->''ledger'')=''array'' THEN jsonb_array_length(payload->''ledger'') ELSE -1 END FROM %I.application_state WHERE id=''default''', target_schema)
    INTO initialized,snapshot_count;
  IF initialized=1 THEN
    IF assigned<>entries OR highest<>entries OR snapshot_count<>entries THEN
      RAISE EXCEPTION 'initialized point ledger differs from its compatibility history';
    END IF;
    EXECUTE format('SELECT EXISTS(SELECT 1 FROM %1$I.point_ledger l CROSS JOIN %1$I.application_state a WHERE a.id=''default'' AND (a.payload #>> ARRAY[''ledger'',(l.ledger_order-1)::text,''id'']) IS DISTINCT FROM l.id)', target_schema)
      INTO invalid_slots;
    IF invalid_slots THEN
      RAISE EXCEPTION 'initialized point ledger identity/order differs from compatibility history';
    END IF;
  END IF;
  EXECUTE format('CREATE TABLE %I.point_ledger_order_state (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    position bigint NOT NULL CHECK (position>=0),
    count bigint NOT NULL CHECK (count>=0),
    pending_count bigint NOT NULL CHECK (pending_count>=0 AND pending_count<=count),
    CHECK (position<=count),
    CHECK (pending_count>0 OR position=count)
  )', target_schema);
  EXECUTE format('INSERT INTO %I.point_ledger_order_state(singleton,position,count,pending_count) VALUES(true,$1,$2,$3)', target_schema)
    USING highest,entries,entries-assigned;
  PERFORM set_config('app.statistics_scope', COALESCE(prior_scope,''), true);
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION starpage_point_ledger_order_state_guard() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE maintenance text := current_setting('app.point_ledger_order_maintenance',true);
BEGIN
  IF TG_TABLE_NAME<>'point_ledger_order_state' OR TG_OP<>'UPDATE' OR pg_trigger_depth()<2 OR NEW.singleton IS DISTINCT FROM OLD.singleton THEN
    RAISE EXCEPTION 'point ledger order metadata is maintained only by its ledger trigger';
  END IF;
  IF NEW.position<OLD.position OR NEW.position>OLD.position+1 THEN
    RAISE EXCEPTION 'point ledger order metadata cannot skip positions';
  END IF;
  IF maintenance='insert' AND NEW.count=OLD.count+1 AND NEW.pending_count=OLD.pending_count THEN
    RETURN NEW;
  END IF;
  IF maintenance='fill' AND NEW.count=OLD.count AND OLD.pending_count>0 AND NEW.pending_count=OLD.pending_count-1 THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'point ledger order metadata transition is invalid';
END $$;

-- 维护函数只接收已获准写入的行，不读取 point_ledger 明细，也不设置平台读取作用域。
CREATE FUNCTION starpage_track_point_ledger_order() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE
  state record;
  lock_key bigint := hashtextextended(TG_TABLE_SCHEMA || '.application_state.default',0);
  held boolean;
  backfill boolean := COALESCE(current_setting('app.repository_projection',true)='1' AND current_setting('app.point_ledger_order_backfill',true)='1',false);
  maintenance text;
  prior_maintenance text := current_setting('app.point_ledger_order_maintenance',true);
BEGIN
  IF TG_TABLE_NAME<>'point_ledger' OR TG_OP NOT IN ('INSERT','UPDATE') THEN
    RAISE EXCEPTION 'point ledger order trigger cannot be reused for another table';
  END IF;
  IF TG_OP='UPDATE' AND OLD.ledger_order IS NOT DISTINCT FROM NEW.ledger_order THEN
    RETURN NEW;
  END IF;
  SELECT EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND pid=pg_backend_pid() AND granted
    AND mode='ExclusiveLock' AND objsubid=1
    AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
    AND classid::bigint=((lock_key>>32)&4294967295::bigint)
    AND objid::bigint=(lock_key&4294967295::bigint)) INTO held;
  IF NOT held THEN
    RAISE EXCEPTION 'point ledger append/backfill requires the existing global commit lock';
  END IF;
  EXECUTE format('SELECT singleton,position,count,pending_count FROM %I.point_ledger_order_state WHERE singleton FOR UPDATE',TG_TABLE_SCHEMA) INTO state;
  IF state.singleton IS DISTINCT FROM true OR NEW.ledger_order IS NULL OR NEW.ledger_order<1 OR NEW.ledger_order>state.position+1 THEN
    RAISE EXCEPTION 'point ledger append/backfill cannot introduce an order hole';
  END IF;
  IF TG_OP='INSERT' THEN
    IF NEW.ledger_order>state.count+1 THEN
      RAISE EXCEPTION 'point ledger append cannot skip the next position';
    END IF;
    IF NOT backfill AND (state.pending_count<>0 OR state.position<>state.count OR NEW.ledger_order<>state.position+1) THEN
      RAISE EXCEPTION 'point ledger must be fully initialized before an ordinary append';
    END IF;
    maintenance := 'insert';
    PERFORM set_config('app.point_ledger_order_maintenance',maintenance,true);
    EXECUTE format('UPDATE %I.point_ledger_order_state SET position=GREATEST(position,$1),count=count+1 WHERE singleton',TG_TABLE_SCHEMA) USING NEW.ledger_order;
  ELSE
    IF NOT backfill OR OLD.ledger_order IS NOT NULL OR state.pending_count<1 OR NEW.ledger_order>state.count
      OR to_jsonb(NEW)-'ledger_order' IS DISTINCT FROM to_jsonb(OLD)-'ledger_order' THEN
      RAISE EXCEPTION 'legacy point ledger order can only be filled after exact projection verification';
    END IF;
    maintenance := 'fill';
    PERFORM set_config('app.point_ledger_order_maintenance',maintenance,true);
    EXECUTE format('UPDATE %I.point_ledger_order_state SET position=GREATEST(position,$1),pending_count=pending_count-1 WHERE singleton',TG_TABLE_SCHEMA) USING NEW.ledger_order;
  END IF;
  PERFORM set_config('app.point_ledger_order_maintenance',COALESCE(prior_maintenance,''),true);
  RETURN NEW;
END $$;

CREATE FUNCTION starpage_point_ledger_order_consistency() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE
  state record;
  initialized integer;
  snapshot_count bigint;
  slot_id text;
BEGIN
  IF TG_TABLE_NAME NOT IN ('point_ledger','application_state') THEN
    RAISE EXCEPTION 'point ledger consistency trigger cannot be reused for another table';
  END IF;
  EXECUTE format('SELECT singleton,position,count,pending_count FROM %I.point_ledger_order_state WHERE singleton',TG_TABLE_SCHEMA) INTO state;
  IF state.singleton IS DISTINCT FROM true THEN
    RAISE EXCEPTION 'point ledger order metadata is missing';
  END IF;
  EXECUTE format('SELECT generation_projection_version,CASE WHEN payload->''ledger'' IS NULL OR payload->''ledger''=''null''::jsonb THEN 0 WHEN jsonb_typeof(payload->''ledger'')=''array'' THEN jsonb_array_length(payload->''ledger'') ELSE -1 END FROM %I.application_state WHERE id=''default''',TG_TABLE_SCHEMA)
    INTO initialized,snapshot_count;
  IF initialized IS NULL THEN
    IF state.count<>0 THEN RAISE EXCEPTION 'point ledger has no compatibility state'; END IF;
    RETURN NULL;
  END IF;
  IF initialized<>1 THEN RETURN NULL; END IF;
  IF state.pending_count<>0 OR state.position<>state.count OR snapshot_count<>state.count THEN
    RAISE EXCEPTION 'point ledger append/backfill differs from its compatibility append';
  END IF;
  IF TG_TABLE_NAME='point_ledger' THEN
    EXECUTE format('SELECT payload #>> ARRAY[''ledger'',$1::text,''id''] FROM %I.application_state WHERE id=''default''',TG_TABLE_SCHEMA)
      INTO slot_id USING NEW.ledger_order-1;
    IF slot_id IS DISTINCT FROM NEW.id THEN
      RAISE EXCEPTION 'point ledger row differs from its compatibility position';
    END IF;
  END IF;
  RETURN NULL;
END $$;

CREATE FUNCTION starpage_point_ledger_no_truncate() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN RAISE EXCEPTION 'point ledger and its order metadata cannot be truncated'; END $$;
-- +goose StatementEnd

CREATE TRIGGER point_ledger_order_state_guard BEFORE INSERT OR UPDATE OR DELETE ON point_ledger_order_state FOR EACH ROW EXECUTE FUNCTION starpage_point_ledger_order_state_guard();
CREATE TRIGGER point_ledger_order_state_no_truncate BEFORE TRUNCATE ON point_ledger_order_state FOR EACH STATEMENT EXECUTE FUNCTION starpage_point_ledger_no_truncate();
CREATE TRIGGER point_ledger_order_track BEFORE INSERT OR UPDATE ON point_ledger FOR EACH ROW EXECUTE FUNCTION starpage_track_point_ledger_order();
CREATE TRIGGER point_ledger_no_truncate BEFORE TRUNCATE ON point_ledger FOR EACH STATEMENT EXECUTE FUNCTION starpage_point_ledger_no_truncate();
CREATE CONSTRAINT TRIGGER point_ledger_order_consistency AFTER INSERT OR UPDATE ON point_ledger DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION starpage_point_ledger_order_consistency();
CREATE CONSTRAINT TRIGGER application_state_point_ledger_order_consistency AFTER INSERT OR UPDATE ON application_state DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION starpage_point_ledger_order_consistency();

REVOKE ALL ON FUNCTION starpage_point_ledger_order_state_guard() FROM PUBLIC;
REVOKE ALL ON FUNCTION starpage_track_point_ledger_order() FROM PUBLIC;
REVOKE ALL ON FUNCTION starpage_point_ledger_order_consistency() FROM PUBLIC;
REVOKE ALL ON FUNCTION starpage_point_ledger_no_truncate() FROM PUBLIC;
REVOKE INSERT,UPDATE,DELETE,TRUNCATE ON point_ledger_order_state FROM PUBLIC;
ALTER TABLE point_ledger_order_state ENABLE ROW LEVEL SECURITY;
ALTER TABLE point_ledger_order_state FORCE ROW LEVEL SECURITY;
CREATE POLICY point_ledger_order_verified_org_read ON point_ledger_order_state FOR SELECT USING (
  pending_count=0 AND position=count
  AND current_setting('app.point_ledger_order_read',true)='1'
  AND current_setting('app.org_command',true)='1'
  AND current_setting('app.org_command_permission',true)='quota.write'
  AND current_setting('app.identity_kind',true) IN ('org_admin','org_user')
  AND current_setting('app.identity_subject',true)<>''
  AND current_setting('app.org_command_subject',true)=current_setting('app.identity_subject',true)
  AND current_setting('app.organization_id',true)<>''
);
CREATE POLICY point_ledger_order_projection_read ON point_ledger_order_state FOR SELECT USING (
  current_setting('app.repository_projection',true)='1'
  AND current_setting('app.point_ledger_order_projection',true)='1'
);
CREATE POLICY point_ledger_order_trigger_read ON point_ledger_order_state FOR SELECT USING (
  pg_trigger_depth()>0 AND current_user=pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid='point_ledger_order_state'::regclass))
);
CREATE POLICY point_ledger_order_trigger_update ON point_ledger_order_state FOR UPDATE USING (
  pg_trigger_depth()>0 AND current_user=pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid='point_ledger_order_state'::regclass))
) WITH CHECK (
  pg_trigger_depth()>0 AND current_user=pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid='point_ledger_order_state'::regclass))
);

-- +goose Down
-- 元信息可由完整历史重建；不删除或改写账户、账本和已存在的机构回执。
-- +goose StatementBegin
DO $$ DECLARE
  target_schema text := current_schema();
  prior_scope text := current_setting('app.statistics_scope',true);
  state record;
  entries bigint;
  assigned bigint;
  highest bigint;
  snapshot_count bigint;
  invalid_slots boolean;
BEGIN
  PERFORM pg_advisory_xact_lock(hashtextextended(target_schema || '.application_state.default',0));
  EXECUTE format('LOCK TABLE %I.point_ledger IN ACCESS EXCLUSIVE MODE NOWAIT',target_schema);
  EXECUTE format('LOCK TABLE %I.point_ledger_order_state IN ACCESS EXCLUSIVE MODE NOWAIT',target_schema);
  PERFORM set_config('app.repository_projection','1',true);
  PERFORM set_config('app.point_ledger_order_projection','1',true);
  PERFORM set_config('app.statistics_scope','platform',true);
  EXECUTE format('SELECT singleton,position,count,pending_count FROM %I.point_ledger_order_state WHERE singleton',target_schema) INTO state;
  EXECUTE format('SELECT count(*),count(ledger_order),COALESCE(max(ledger_order),0) FROM %I.point_ledger',target_schema) INTO entries,assigned,highest;
  EXECUTE format('SELECT CASE WHEN payload->''ledger'' IS NULL OR payload->''ledger''=''null''::jsonb THEN 0 WHEN jsonb_typeof(payload->''ledger'')=''array'' THEN jsonb_array_length(payload->''ledger'') ELSE -1 END FROM %I.application_state WHERE id=''default''',target_schema) INTO snapshot_count;
  IF state.singleton IS DISTINCT FROM true OR state.pending_count<>0 OR state.position<>entries OR state.count<>entries OR highest<>entries OR assigned<>entries OR (snapshot_count IS NOT NULL AND snapshot_count<>entries) OR (entries>0 AND snapshot_count IS NULL) THEN
    RAISE EXCEPTION 'point ledger order downgrade requires complete matching history';
  END IF;
  EXECUTE format('SELECT EXISTS(SELECT 1 FROM %1$I.point_ledger l CROSS JOIN %1$I.application_state a WHERE a.id=''default'' AND (a.payload #>> ARRAY[''ledger'',(l.ledger_order-1)::text,''id'']) IS DISTINCT FROM l.id)',target_schema) INTO invalid_slots;
  IF invalid_slots THEN RAISE EXCEPTION 'point ledger order downgrade cannot discard an identity/order mismatch'; END IF;
  PERFORM set_config('app.statistics_scope',COALESCE(prior_scope,''),true);
END $$;
-- +goose StatementEnd
DROP TRIGGER application_state_point_ledger_order_consistency ON application_state;
DROP TRIGGER point_ledger_order_consistency ON point_ledger;
DROP TRIGGER point_ledger_order_track ON point_ledger;
DROP TRIGGER point_ledger_no_truncate ON point_ledger;
DROP TRIGGER point_ledger_order_state_guard ON point_ledger_order_state;
DROP TRIGGER point_ledger_order_state_no_truncate ON point_ledger_order_state;
DROP FUNCTION starpage_point_ledger_order_consistency();
DROP FUNCTION starpage_track_point_ledger_order();
DROP FUNCTION starpage_point_ledger_order_state_guard();
DROP FUNCTION starpage_point_ledger_no_truncate();
DROP TABLE point_ledger_order_state;
