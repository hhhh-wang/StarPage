-- +goose Up
ALTER TABLE application_state ADD COLUMN commerce_projection_version integer NOT NULL DEFAULT 0 CHECK (commerce_projection_version IN (0,1));
ALTER TABLE orders ADD COLUMN user_name text NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN file_url text NOT NULL DEFAULT '';
ALTER TABLE subscriptions
  ADD COLUMN plan_name text NOT NULL DEFAULT '',
  ADD COLUMN pending_plan_id text,
  ADD COLUMN pending_plan_name text NOT NULL DEFAULT '',
  ADD COLUMN pending_starts_at timestamptz,
  ADD COLUMN is_current boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX subscriptions_current_user_idx ON subscriptions(user_id) WHERE is_current;
ALTER TABLE tool_pricing
  ADD COLUMN updated_by_label text NOT NULL DEFAULT '',
  ADD COLUMN model_prices jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN resolution_prices jsonb NOT NULL DEFAULT '{}'::jsonb;
CREATE TABLE pricing_versions (
  id text PRIMARY KEY,
  capability text NOT NULL REFERENCES tool_pricing(capability),
  version integer NOT NULL CHECK (version >= 1),
  points bigint NOT NULL CHECK (points >= 0),
  member_points bigint NOT NULL CHECK (member_points >= 0),
  model_prices jsonb NOT NULL DEFAULT '{}'::jsonb,
  resolution_prices jsonb NOT NULL DEFAULT '{}'::jsonb,
  note text NOT NULL DEFAULT '',
  created_by text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL,
  UNIQUE(capability,version)
);
CREATE TABLE channels (
  id text PRIMARY KEY,code citext NOT NULL UNIQUE,name text NOT NULL,contact text NOT NULL DEFAULT '',
  commission_percent bigint NOT NULL CHECK (commission_percent BETWEEN 0 AND 100),enabled boolean NOT NULL,
  users integer NOT NULL CHECK (users>=0),paid_orders integer NOT NULL CHECK (paid_orders>=0),sales_cents bigint NOT NULL CHECK (sales_cents>=0),commission_cents bigint NOT NULL CHECK (commission_cents>=0),
  created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL
);
CREATE TABLE coupons (
  id text PRIMARY KEY,code citext NOT NULL UNIQUE,name text NOT NULL,kind text NOT NULL CHECK (kind IN ('fixed','percent')),value bigint NOT NULL CHECK (value>=0),
  min_amount_cents bigint NOT NULL CHECK (min_amount_cents>=0),max_discount_cents bigint NOT NULL CHECK (max_discount_cents>=0),starts_at timestamptz,ends_at timestamptz,
  total_quota integer NOT NULL CHECK (total_quota>=0),per_user_limit integer NOT NULL CHECK (per_user_limit>=1),used_count integer NOT NULL CHECK (used_count>=0),enabled boolean NOT NULL,
  created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL
);
CREATE TABLE coupon_redemptions (
  id text PRIMARY KEY,coupon_id text NOT NULL REFERENCES coupons(id),coupon_code text NOT NULL,user_id text NOT NULL REFERENCES users(id),order_id text NOT NULL UNIQUE REFERENCES orders(id),
  discount_cents bigint NOT NULL CHECK (discount_cents>=0),status text NOT NULL CHECK (status IN ('reserved','used','applied','released')),created_at timestamptz NOT NULL
);
ALTER TABLE invites DROP CONSTRAINT invites_code_key;
CREATE INDEX invites_code_idx ON invites(code);
CREATE TABLE payment_event_receipts (
  event_key text PRIMARY KEY,processed boolean NOT NULL,recorded_at timestamptz NOT NULL DEFAULT now()
);

-- +goose StatementBegin
CREATE FUNCTION starpage_commerce_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_TABLE_NAME='pricing_versions' THEN RAISE EXCEPTION 'pricing history is append-only'; END IF;
  IF TG_TABLE_NAME='payment_event_receipts' THEN
    IF TG_OP='DELETE' OR NEW.event_key<>OLD.event_key OR (OLD.processed AND NOT NEW.processed) THEN RAISE EXCEPTION 'payment receipt cannot be removed or reverted'; END IF;
    RETURN NEW;
  END IF;
  IF TG_TABLE_NAME='orders' AND current_setting('app.commerce_initial_projection',true)='1' THEN RETURN NEW; END IF;
  IF TG_TABLE_NAME='orders' AND ((NEW.user_id,NEW.kind,NEW.product_id,NEW.product_name,NEW.amount_cents,NEW.original_amount_cents,NEW.discount_cents,NEW.coupon_id,NEW.coupon_code,NEW.points,NEW.payment_method,NEW.idempotency_key,NEW.created_at)
      IS DISTINCT FROM (OLD.user_id,OLD.kind,OLD.product_id,OLD.product_name,OLD.amount_cents,OLD.original_amount_cents,OLD.discount_cents,OLD.coupon_id,OLD.coupon_code,OLD.points,OLD.payment_method,OLD.idempotency_key,OLD.created_at)) THEN
    RAISE EXCEPTION 'original order request and price are immutable';
  END IF;
  IF TG_TABLE_NAME='orders' AND ROW(NEW.channel_id,NEW.channel_code,NEW.channel_commission_cents) IS DISTINCT FROM ROW(OLD.channel_id,OLD.channel_code,OLD.channel_commission_cents)
     AND NOT (OLD.status IN ('pending','closed') AND NEW.status='paid') THEN
    RAISE EXCEPTION 'settled order attribution is immutable';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER orders_original_immutable BEFORE UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION starpage_commerce_immutable();
CREATE TRIGGER pricing_versions_immutable BEFORE UPDATE OR DELETE ON pricing_versions FOR EACH ROW EXECUTE FUNCTION starpage_commerce_immutable();
CREATE TRIGGER payment_event_receipts_immutable BEFORE UPDATE OR DELETE ON payment_event_receipts FOR EACH ROW EXECUTE FUNCTION starpage_commerce_immutable();
DROP TRIGGER subscriptions_touch_updated_at ON subscriptions;
CREATE TRIGGER subscriptions_touch_updated_at BEFORE UPDATE ON subscriptions FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER orders_touch_updated_at ON orders;
CREATE TRIGGER orders_touch_updated_at BEFORE UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER invoices_touch_updated_at ON invoices;
CREATE TRIGGER invoices_touch_updated_at BEFORE UPDATE ON invoices FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE orders FORCE ROW LEVEL SECURITY;
CREATE POLICY orders_owner_scope ON orders USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='billing') WITH CHECK (user_id=current_setting('app.user_id',true));
ALTER TABLE subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY subscriptions_owner_scope ON subscriptions USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='billing') WITH CHECK (user_id=current_setting('app.user_id',true));
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices FORCE ROW LEVEL SECURITY;
CREATE POLICY invoices_owner_scope ON invoices USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='billing') WITH CHECK (user_id=current_setting('app.user_id',true));
ALTER TABLE coupon_redemptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE coupon_redemptions FORCE ROW LEVEL SECURITY;
CREATE POLICY coupon_redemptions_owner_scope ON coupon_redemptions USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='billing') WITH CHECK (user_id=current_setting('app.user_id',true));
ALTER TABLE invites ENABLE ROW LEVEL SECURITY;
ALTER TABLE invites FORCE ROW LEVEL SECURITY;
CREATE POLICY invites_owner_scope ON invites USING (inviter_id=current_setting('app.user_id',true) OR invitee_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='billing') WITH CHECK (inviter_id=current_setting('app.user_id',true));
ALTER TABLE payment_event_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_event_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY payment_receipts_internal ON payment_event_receipts USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE commerce_projection_version<>0) OR EXISTS(SELECT 1 FROM pricing_versions) OR EXISTS(SELECT 1 FROM channels) OR EXISTS(SELECT 1 FROM coupons) OR
     EXISTS(SELECT 1 FROM coupon_redemptions) OR EXISTS(SELECT 1 FROM payment_event_receipts) OR EXISTS(SELECT 1 FROM subscriptions WHERE is_current OR plan_name<>'' OR pending_plan_id IS NOT NULL) OR
     EXISTS(SELECT 1 FROM orders WHERE user_name<>'') OR EXISTS(SELECT 1 FROM invoices WHERE file_url<>'') OR EXISTS(SELECT 1 FROM tool_pricing WHERE updated_by_label<>'' OR model_prices<>'{}'::jsonb OR resolution_prices<>'{}'::jsonb) OR
     EXISTS(SELECT code FROM invites GROUP BY code HAVING count(*)>1) THEN RAISE EXCEPTION 'commerce downgrade would lose requests or billing history'; END IF;
END $$;
-- +goose StatementEnd
DROP POLICY invites_owner_scope ON invites;
ALTER TABLE invites NO FORCE ROW LEVEL SECURITY;
ALTER TABLE invites DISABLE ROW LEVEL SECURITY;
DROP POLICY orders_owner_scope ON orders;
ALTER TABLE orders NO FORCE ROW LEVEL SECURITY;
ALTER TABLE orders DISABLE ROW LEVEL SECURITY;
DROP POLICY subscriptions_owner_scope ON subscriptions;
ALTER TABLE subscriptions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE subscriptions DISABLE ROW LEVEL SECURITY;
DROP POLICY invoices_owner_scope ON invoices;
ALTER TABLE invoices NO FORCE ROW LEVEL SECURITY;
ALTER TABLE invoices DISABLE ROW LEVEL SECURITY;
DROP TRIGGER orders_original_immutable ON orders;
DROP TRIGGER pricing_versions_immutable ON pricing_versions;
DROP TRIGGER payment_event_receipts_immutable ON payment_event_receipts;
DROP FUNCTION starpage_commerce_immutable();
DROP TABLE payment_event_receipts,coupon_redemptions,coupons,channels,pricing_versions;
DROP INDEX invites_code_idx;
ALTER TABLE invites ADD CONSTRAINT invites_code_key UNIQUE(code);
DROP TRIGGER subscriptions_touch_updated_at ON subscriptions;
CREATE TRIGGER subscriptions_touch_updated_at BEFORE UPDATE ON subscriptions FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER orders_touch_updated_at ON orders;
CREATE TRIGGER orders_touch_updated_at BEFORE UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER invoices_touch_updated_at ON invoices;
CREATE TRIGGER invoices_touch_updated_at BEFORE UPDATE ON invoices FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
ALTER TABLE subscriptions DROP COLUMN plan_name,DROP COLUMN pending_plan_id,DROP COLUMN pending_plan_name,DROP COLUMN pending_starts_at,DROP COLUMN is_current;
ALTER TABLE orders DROP COLUMN user_name;
ALTER TABLE invoices DROP COLUMN file_url;
ALTER TABLE tool_pricing DROP COLUMN updated_by_label,DROP COLUMN model_prices,DROP COLUMN resolution_prices;
ALTER TABLE application_state DROP COLUMN commerce_projection_version;
