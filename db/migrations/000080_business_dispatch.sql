-- +goose Up
ALTER TABLE invoices ADD COLUMN delivery_notice text NOT NULL DEFAULT ''
  CHECK (delivery_notice IN ('','pending','sent','failed','skipped'));
ALTER TABLE admin_export_jobs ADD COLUMN archive_requested boolean NOT NULL DEFAULT false;
ALTER TABLE outbox_events
  ADD COLUMN result_recorded_at timestamptz,
  ADD COLUMN result_url text NOT NULL DEFAULT '',
  ADD CONSTRAINT business_dispatch_lease CHECK (
    topic NOT IN ('invoice.delivery','admin.export') OR (
      attempts >= 0 AND
      ((status='processing' AND lease_key_hash<>'' AND lease_expires_at IS NOT NULL)
        OR (status<>'processing' AND lease_key_hash='' AND lease_expires_at IS NULL))
      AND (result_url='' OR (topic='admin.export' AND result_recorded_at IS NOT NULL))
    )
  );
CREATE UNIQUE INDEX business_dispatch_target ON outbox_events(topic,aggregate_id)
  WHERE topic IN ('invoice.delivery','admin.export');
CREATE INDEX business_dispatch_due ON outbox_events(available_at,created_at)
  WHERE topic IN ('invoice.delivery','admin.export') AND status IN ('pending','processing');

-- 旧发票缺少渠道回执，不重新发送。旧导出只恢复尚未结束的任务。
SELECT set_config('app.repository_projection','1',true);
INSERT INTO outbox_events(id,topic,aggregate_type,aggregate_id,payload,status,created_at)
SELECT 'admin.export:'||id,'admin.export','export_job',id,'{"legacy":true}','pending',created_at
FROM admin_export_jobs WHERE status IN ('queued','running');

-- +goose StatementBegin
CREATE FUNCTION starpage_dispatch_preserve_result() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.topic IN ('invoice.delivery','admin.export') THEN
    IF TG_OP='DELETE' OR ROW(NEW.id,NEW.topic,NEW.aggregate_type,NEW.aggregate_id,NEW.payload,NEW.created_at)
      IS DISTINCT FROM ROW(OLD.id,OLD.topic,OLD.aggregate_type,OLD.aggregate_id,OLD.payload,OLD.created_at)
      OR (OLD.result_recorded_at IS NOT NULL AND ROW(NEW.result_recorded_at,NEW.result_url)
        IS DISTINCT FROM ROW(OLD.result_recorded_at,OLD.result_url))
      OR (OLD.status IN ('published','failed') AND OLD IS DISTINCT FROM NEW) THEN
      RAISE EXCEPTION 'dispatch identity, receipt and terminal state are immutable';
    END IF;
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER business_dispatch_immutable BEFORE UPDATE OR DELETE ON outbox_events
  FOR EACH ROW EXECUTE FUNCTION starpage_dispatch_preserve_result();

-- +goose Down
SELECT set_config('app.repository_projection','1',true);
SELECT set_config('app.platform_read_scope','billing',true);
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS(SELECT 1 FROM outbox_events WHERE topic IN ('invoice.delivery','admin.export'))
     OR EXISTS(SELECT 1 FROM invoices WHERE delivery_notice<>'')
     OR EXISTS(SELECT 1 FROM admin_export_jobs WHERE archive_requested) THEN
    RAISE EXCEPTION 'cannot remove business dispatch history';
  END IF;
END;
$$;
-- +goose StatementEnd
DROP TRIGGER business_dispatch_immutable ON outbox_events;
DROP FUNCTION starpage_dispatch_preserve_result();
DROP INDEX business_dispatch_due, business_dispatch_target;
ALTER TABLE outbox_events DROP CONSTRAINT business_dispatch_lease, DROP COLUMN result_recorded_at, DROP COLUMN result_url;
ALTER TABLE admin_export_jobs DROP COLUMN archive_requested;
ALTER TABLE invoices DROP COLUMN delivery_notice;
