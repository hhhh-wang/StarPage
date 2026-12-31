-- +goose Up
-- 与 Plan.GrantPoints 保持一致。仅恢复旧内置套餐的精确权益行，降级时也用同一规则判断能否重建。
-- +goose StatementBegin
CREATE FUNCTION starpage_legacy_plan_points(plan_id text, benefits jsonb)
RETURNS bigint LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE
    WHEN plan_id='enjoy' AND benefits @> '["每月 1200 积分"]'::jsonb THEN 1200
    WHEN plan_id='omni' AND benefits @> '["每月 3600 积分"]'::jsonb THEN 3600
    ELSE 0
  END::bigint;
$$;
-- +goose StatementEnd

ALTER TABLE plans ADD COLUMN monthly_points bigint NOT NULL DEFAULT 0
  CONSTRAINT plans_monthly_points_check CHECK (monthly_points BETWEEN 0 AND 1000000000);
-- 回填不改变运营人员最后一次编辑套餐的时间。
ALTER TABLE plans DISABLE TRIGGER plans_touch_updated_at;
UPDATE plans SET monthly_points=starpage_legacy_plan_points(id,benefits)
WHERE id IN ('enjoy','omni') AND starpage_legacy_plan_points(id,benefits)>0;
ALTER TABLE plans ENABLE TRIGGER plans_touch_updated_at;

-- 时间保留在 JSON 中，避免 timestamptz 将结算边界截到微秒。
-- +goose StatementBegin
CREATE FUNCTION starpage_membership_timestamp(value text)
RETURNS boolean LANGUAGE sql STABLE STRICT AS $$
  SELECT value ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]([.][0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$'
    AND pg_input_is_valid(left(value,10),'date');
$$;
-- +goose StatementEnd

-- 旧订单没有下单时的权益快照，不能用现行套餐推算。新订单允许后续补写调度字段。
ALTER TABLE orders ADD COLUMN membership jsonb,
  ADD CONSTRAINT orders_membership_check CHECK (membership IS NULL OR (
    kind='plan' AND jsonb_typeof(membership)='object'
    AND (membership->'schemaVersion')::text='1'
    AND (membership->'monthlyPoints')::text ~ '^[0-9]+$'
    AND membership->'monthlyPoints'<='1000000000'::jsonb
    AND jsonb_typeof(membership->'period')='string' AND membership->>'period' ~ '[^[:space:]]'
    AND (membership->'level')::text ~ '^[0-9]+$' AND membership->'level'<='100'::jsonb
    AND (NOT membership ? 'startsAt' OR starpage_membership_timestamp(membership->>'startsAt'))
    AND (NOT membership ? 'expiresAt' OR starpage_membership_timestamp(membership->>'expiresAt'))
    AND (NOT membership ? 'grantedMonths' OR (
      (membership->'grantedMonths')::text ~ '^[0-9]+$' AND pg_input_is_valid(membership->>'grantedMonths','bigint')
    ))
  ) IS TRUE);

-- +goose StatementBegin
CREATE FUNCTION starpage_preserve_membership_terms() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF ROW(OLD.membership->'schemaVersion',OLD.membership->'monthlyPoints',OLD.membership->'period',OLD.membership->'level')
    IS DISTINCT FROM ROW(NEW.membership->'schemaVersion',NEW.membership->'monthlyPoints',NEW.membership->'period',NEW.membership->'level') THEN
    RAISE EXCEPTION 'purchased membership terms are immutable';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER orders_membership_immutable BEFORE UPDATE OF membership ON orders
  FOR EACH ROW WHEN (OLD.membership IS NOT NULL AND OLD.membership IS DISTINCT FROM NEW.membership)
  EXECUTE FUNCTION starpage_preserve_membership_terms();

-- +goose Down
-- 锁住兼容快照和投影，避免校验后又有订单或套餐写入。普通表所有者仍受订单 FORCE RLS 约束。
LOCK TABLE application_state, plans, orders IN SHARE ROW EXCLUSIVE MODE;
SELECT set_config('app.platform_read_scope','billing',true);
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM orders WHERE membership IS NOT NULL)
     OR EXISTS (SELECT 1 FROM application_state WHERE payload @? '$.orders.*.membership ? (@ != null)') THEN
    RAISE EXCEPTION 'membership downgrade would discard purchased order terms';
  END IF;
  IF EXISTS (SELECT 1 FROM plans WHERE monthly_points<>starpage_legacy_plan_points(id,benefits))
     OR EXISTS (
       SELECT 1 FROM application_state a
       CROSS JOIN LATERAL jsonb_each(NULLIF(a.payload->'plans','null'::jsonb)) p
       WHERE p.value->'monthlyPoints' IS NOT NULL AND p.value->'monthlyPoints'<>'null'::jsonb
         AND p.value->'monthlyPoints'<>to_jsonb(starpage_legacy_plan_points(p.key,p.value->'benefits'))
     ) THEN
    RAISE EXCEPTION 'membership downgrade would discard custom monthly points';
  END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER orders_membership_immutable ON orders;
DROP FUNCTION starpage_preserve_membership_terms();
ALTER TABLE orders DROP COLUMN membership;
DROP FUNCTION starpage_membership_timestamp(text);
ALTER TABLE plans DROP COLUMN monthly_points;
DROP FUNCTION starpage_legacy_plan_points(text,jsonb);
