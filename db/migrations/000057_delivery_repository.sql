-- +goose Up
ALTER TABLE application_state ADD COLUMN delivery_projection_version integer NOT NULL DEFAULT 0 CHECK (delivery_projection_version IN (0,1));
ALTER TABLE notary_records ADD COLUMN verification_url text NOT NULL DEFAULT '';
ALTER TABLE notary_records ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE notary_records ADD COLUMN source_snapshot jsonb NOT NULL DEFAULT 'null'::jsonb;
ALTER TABLE print_addresses ADD COLUMN deleted_at timestamptz;
ALTER TABLE print_addresses ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE print_orders ADD COLUMN request_key text NOT NULL DEFAULT '';
ALTER TABLE print_orders ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
-- 订单中的地址标识和收货快照属于历史；旧地址簿记录可能已经删除，不能据掩码补造手机号。
ALTER TABLE print_orders DROP CONSTRAINT print_orders_address_id_fkey;
CREATE UNIQUE INDEX print_orders_request_idx ON print_orders(user_id,request_key) WHERE request_key<>'';
ALTER TABLE notary_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE notary_records FORCE ROW LEVEL SECURITY;
ALTER TABLE print_products ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_products FORCE ROW LEVEL SECURITY;
ALTER TABLE print_addresses ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_addresses FORCE ROW LEVEL SECURITY;
ALTER TABLE print_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_orders FORCE ROW LEVEL SECURITY;
CREATE POLICY notary_verification_read ON notary_records FOR SELECT USING (certificate_no=current_setting('app.notary_certificate',true) OR owner_id=current_setting('app.user_id',true));
CREATE POLICY notary_projection ON notary_records USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY publications_notary_read ON publications FOR SELECT USING (EXISTS(SELECT 1 FROM notary_records n WHERE n.publication_id=publications.id AND n.certificate_no=current_setting('app.notary_certificate',true)));
CREATE POLICY print_products_read ON print_products FOR SELECT USING (enabled OR EXISTS(SELECT 1 FROM print_orders p WHERE p.product_id=print_products.id AND p.user_id=current_setting('app.user_id',true)) OR current_setting('app.platform_read_scope',true)='billing');
CREATE POLICY print_products_projection ON print_products USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY print_addresses_owner ON print_addresses FOR SELECT USING (user_id=current_setting('app.user_id',true) AND deleted_at IS NULL);
CREATE POLICY print_addresses_projection ON print_addresses USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY print_orders_owner ON print_orders FOR SELECT USING (user_id=current_setting('app.user_id',true));
CREATE POLICY print_orders_platform ON print_orders FOR SELECT USING (current_setting('app.platform_read_scope',true)='billing');
CREATE POLICY print_orders_projection ON print_orders USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
-- +goose StatementBegin
CREATE FUNCTION starpage_preserve_delivery_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='DELETE' THEN
    RAISE EXCEPTION 'committed certificates and physical orders cannot be deleted';
  END IF;
  IF TG_TABLE_NAME='notary_records' THEN
    IF (to_jsonb(OLD)-ARRAY['status','updated_at','source_timestamps','verification_url','source_snapshot']) IS DISTINCT FROM (to_jsonb(NEW)-ARRAY['status','updated_at','source_timestamps','verification_url','source_snapshot']) THEN
      RAISE EXCEPTION 'original certificate cannot be changed';
    END IF;
    IF OLD.verification_url IS DISTINCT FROM NEW.verification_url AND NOT (OLD.verification_url='' AND COALESCE(current_setting('app.delivery_backfill',true),'')='1') THEN
      RAISE EXCEPTION 'original verification address cannot be changed';
    END IF;
    IF OLD.source_snapshot IS DISTINCT FROM NEW.source_snapshot AND NOT (OLD.source_snapshot='null'::jsonb AND COALESCE(current_setting('app.delivery_backfill',true),'')='1') THEN
      RAISE EXCEPTION 'original signed snapshot cannot be changed';
    END IF;
    IF OLD.status='revoked' AND NEW.status<>'revoked' THEN
      RAISE EXCEPTION 'revoked certificate cannot become active again';
    END IF;
  ELSIF (to_jsonb(OLD)-ARRAY['status','tracking_company','tracking_no','paid_at','production_at','shipped_at','completed_at','updated_at','source_timestamps','request_key']) IS DISTINCT FROM
        (to_jsonb(NEW)-ARRAY['status','tracking_company','tracking_no','paid_at','production_at','shipped_at','completed_at','updated_at','source_timestamps','request_key']) THEN
    RAISE EXCEPTION 'original physical order cannot be changed';
  ELSIF OLD.request_key IS DISTINCT FROM NEW.request_key AND NOT (OLD.request_key='' AND COALESCE(current_setting('app.delivery_backfill',true),'')='1') THEN
    RAISE EXCEPTION 'original physical order request cannot be changed';
  END IF;
  IF current_setting('app.delivery_backfill',true) IS DISTINCT FROM '1' AND OLD.source_timestamps<>'{}'::jsonb THEN
    IF OLD.source_timestamps->'values'->'issued_at' IS DISTINCT FROM NEW.source_timestamps->'values'->'issued_at' OR
       OLD.source_timestamps->'values'->'created_at' IS DISTINCT FROM NEW.source_timestamps->'values'->'created_at' THEN
      RAISE EXCEPTION 'original delivery timestamp cannot be changed';
    END IF;
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER notary_records_preserve BEFORE UPDATE OR DELETE ON notary_records FOR EACH ROW EXECUTE FUNCTION starpage_preserve_delivery_record();
CREATE TRIGGER print_orders_preserve BEFORE UPDATE OR DELETE ON print_orders FOR EACH ROW EXECUTE FUNCTION starpage_preserve_delivery_record();
-- +goose StatementBegin
CREATE FUNCTION starpage_delivery_touch_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF current_setting('app.repository_projection',true) IS DISTINCT FROM '1' THEN
    NEW.updated_at=now();
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
DROP TRIGGER notary_records_touch_updated_at ON notary_records;
DROP TRIGGER print_addresses_touch_updated_at ON print_addresses;
DROP TRIGGER print_orders_touch_updated_at ON print_orders;
CREATE TRIGGER notary_records_touch_updated_at BEFORE UPDATE ON notary_records FOR EACH ROW EXECUTE FUNCTION starpage_delivery_touch_updated_at();
CREATE TRIGGER print_addresses_touch_updated_at BEFORE UPDATE ON print_addresses FOR EACH ROW EXECUTE FUNCTION starpage_delivery_touch_updated_at();
CREATE TRIGGER print_orders_touch_updated_at BEFORE UPDATE ON print_orders FOR EACH ROW EXECUTE FUNCTION starpage_delivery_touch_updated_at();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE delivery_projection_version<>0) OR
     EXISTS(SELECT 1 FROM notary_records WHERE verification_url<>'' OR source_timestamps<>'{}'::jsonb OR source_snapshot<>'null'::jsonb) OR
     EXISTS(SELECT 1 FROM print_orders WHERE request_key<>'' OR source_timestamps<>'{}'::jsonb) OR
     EXISTS(SELECT 1 FROM print_addresses WHERE deleted_at IS NOT NULL OR source_timestamps<>'{}'::jsonb) THEN
    RAISE EXCEPTION 'delivery downgrade would lose original records or request boundaries';
  END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER notary_records_preserve ON notary_records;
DROP TRIGGER print_orders_preserve ON print_orders;
DROP FUNCTION starpage_preserve_delivery_record();
DROP TRIGGER notary_records_touch_updated_at ON notary_records;
DROP TRIGGER print_addresses_touch_updated_at ON print_addresses;
DROP TRIGGER print_orders_touch_updated_at ON print_orders;
DROP FUNCTION starpage_delivery_touch_updated_at();
CREATE TRIGGER notary_records_touch_updated_at BEFORE UPDATE ON notary_records FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER print_addresses_touch_updated_at BEFORE UPDATE ON print_addresses FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER print_orders_touch_updated_at BEFORE UPDATE ON print_orders FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP POLICY publications_notary_read ON publications;
DROP POLICY notary_verification_read ON notary_records;
DROP POLICY notary_projection ON notary_records;
DROP POLICY print_products_read ON print_products;
DROP POLICY print_products_projection ON print_products;
DROP POLICY print_addresses_owner ON print_addresses;
DROP POLICY print_addresses_projection ON print_addresses;
DROP POLICY print_orders_owner ON print_orders;
DROP POLICY print_orders_platform ON print_orders;
DROP POLICY print_orders_projection ON print_orders;
ALTER TABLE notary_records DISABLE ROW LEVEL SECURITY;
ALTER TABLE notary_records NO FORCE ROW LEVEL SECURITY;
ALTER TABLE print_products DISABLE ROW LEVEL SECURITY;
ALTER TABLE print_products NO FORCE ROW LEVEL SECURITY;
ALTER TABLE print_addresses DISABLE ROW LEVEL SECURITY;
ALTER TABLE print_addresses NO FORCE ROW LEVEL SECURITY;
ALTER TABLE print_orders DISABLE ROW LEVEL SECURITY;
ALTER TABLE print_orders NO FORCE ROW LEVEL SECURITY;
DROP INDEX print_orders_request_idx;
ALTER TABLE notary_records DROP COLUMN verification_url,DROP COLUMN source_timestamps,DROP COLUMN source_snapshot;
ALTER TABLE print_addresses DROP COLUMN deleted_at,DROP COLUMN source_timestamps;
ALTER TABLE print_orders DROP COLUMN request_key,DROP COLUMN source_timestamps;
ALTER TABLE print_orders ADD CONSTRAINT print_orders_address_id_fkey FOREIGN KEY(address_id) REFERENCES print_addresses(id) ON DELETE RESTRICT;
ALTER TABLE application_state DROP COLUMN delivery_projection_version;
