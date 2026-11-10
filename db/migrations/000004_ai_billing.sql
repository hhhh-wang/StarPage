-- +goose Up
CREATE TABLE ai_providers (
  id text PRIMARY KEY,
  name text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('text', 'image', 'video', 'audio', 'moderation')),
  base_url text NOT NULL DEFAULT '',
  secret_ciphertext text,
  status text NOT NULL DEFAULT 'healthy' CHECK (status IN ('healthy', 'degraded', 'down', 'disabled')),
  priority integer NOT NULL DEFAULT 1,
  capacity integer NOT NULL DEFAULT 1 CHECK (capacity > 0),
  config jsonb NOT NULL DEFAULT '{}'::jsonb,
  last_checked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ai_models (
  id text PRIMARY KEY,
  provider_id text NOT NULL REFERENCES ai_providers(id) ON DELETE CASCADE,
  name text NOT NULL,
  capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  unit_cost_micros bigint NOT NULL DEFAULT 0 CHECK (unit_cost_micros >= 0),
  weight integer NOT NULL DEFAULT 100 CHECK (weight BETWEEN 0 AND 100),
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE prompt_templates (
  id text PRIMARY KEY,
  kind text NOT NULL,
  name text NOT NULL,
  system_prompt text NOT NULL DEFAULT '',
  user_template text NOT NULL,
  version integer NOT NULL DEFAULT 1,
  enabled boolean NOT NULL DEFAULT true,
  created_by text REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tool_pricing (
  capability text PRIMARY KEY,
  name text NOT NULL,
  points bigint NOT NULL CHECK (points >= 0),
  member_points bigint NOT NULL CHECK (member_points >= 0),
  unit text NOT NULL DEFAULT '次',
  enabled boolean NOT NULL DEFAULT true,
  version integer NOT NULL DEFAULT 1,
  updated_by text REFERENCES admin_users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE plans (
  id text PRIMARY KEY,
  name text NOT NULL,
  tagline text NOT NULL DEFAULT '',
  price_cents bigint NOT NULL DEFAULT 0 CHECK (price_cents >= 0),
  original_price_cents bigint NOT NULL DEFAULT 0 CHECK (original_price_cents >= 0),
  period text NOT NULL DEFAULT '月',
  level integer NOT NULL DEFAULT 0,
  benefits jsonb NOT NULL DEFAULT '[]'::jsonb,
  highlight boolean NOT NULL DEFAULT false,
  enabled boolean NOT NULL DEFAULT true,
  badge text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE point_accounts (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  balance bigint NOT NULL DEFAULT 0 CHECK (balance >= 0),
  held bigint NOT NULL DEFAULT 0 CHECK (held >= 0),
  lifetime_earned bigint NOT NULL DEFAULT 0 CHECK (lifetime_earned >= 0),
  lifetime_spent bigint NOT NULL DEFAULT 0 CHECK (lifetime_spent >= 0),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE point_ledger (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  type text NOT NULL CHECK (type IN ('grant', 'reserve', 'settle', 'release', 'expire', 'adjust', 'refund')),
  amount bigint NOT NULL,
  balance_after bigint NOT NULL CHECK (balance_after >= 0),
  held_after bigint NOT NULL CHECK (held_after >= 0),
  scene text NOT NULL,
  ref_id text,
  note text NOT NULL DEFAULT '',
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX point_ledger_user_idx ON point_ledger (user_id, created_at DESC);
CREATE INDEX point_ledger_ref_idx ON point_ledger (ref_id) WHERE ref_id IS NOT NULL;

CREATE TABLE subscriptions (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  plan_id text NOT NULL REFERENCES plans(id) ON DELETE RESTRICT,
  status text NOT NULL CHECK (status IN ('active', 'expired', 'canceled', 'pending')),
  starts_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  auto_renew boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscriptions_user_active_idx ON subscriptions (user_id, status, expires_at DESC);

CREATE TABLE orders (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  kind text NOT NULL CHECK (kind IN ('plan', 'points', 'physical_book', 'education')),
  product_id text NOT NULL,
  product_name text NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents >= 0),
  points bigint NOT NULL DEFAULT 0,
  status text NOT NULL CHECK (status IN ('pending', 'paid', 'refunded', 'closed')),
  payment_method text NOT NULL DEFAULT '',
  channel_trade_no text,
  idempotency_key text,
  paid_at timestamptz,
  refunded_at timestamptz,
  refund_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (channel_trade_no),
  UNIQUE (idempotency_key)
);
CREATE INDEX orders_user_idx ON orders (user_id, created_at DESC);
CREATE INDEX orders_status_idx ON orders (status, created_at DESC);

CREATE TABLE payments (
  id text PRIMARY KEY,
  order_id text NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  channel text NOT NULL,
  channel_trade_no text,
  amount_cents bigint NOT NULL CHECK (amount_cents >= 0),
  status text NOT NULL CHECK (status IN ('created', 'succeeded', 'failed', 'refunded')),
  raw_payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payments_order_idx ON payments (order_id, created_at DESC);

CREATE TABLE invoices (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  order_id text NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT,
  title text NOT NULL,
  tax_number text NOT NULL,
  email text NOT NULL DEFAULT '',
  amount_cents bigint NOT NULL CHECK (amount_cents >= 0),
  status text NOT NULL CHECK (status IN ('processing', 'issued', 'void')),
  file_asset_id text REFERENCES assets(id) ON DELETE SET NULL,
  issued_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE invites (
  code citext PRIMARY KEY,
  inviter_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  invitee_id text UNIQUE REFERENCES users(id) ON DELETE SET NULL,
  status text NOT NULL CHECK (status IN ('created', 'accepted', 'expired', 'blocked')),
  reward bigint NOT NULL DEFAULT 0 CHECK (reward >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  accepted_at timestamptz
);
CREATE INDEX invites_inviter_idx ON invites (inviter_id, created_at DESC);

CREATE TABLE generation_jobs (
  id text PRIMARY KEY,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  work_id text REFERENCES works(id) ON DELETE SET NULL,
  capability text NOT NULL,
  tool_key text NOT NULL DEFAULT '',
  provider_id text REFERENCES ai_providers(id) ON DELETE SET NULL,
  model_id text REFERENCES ai_models(id) ON DELETE SET NULL,
  status text NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'canceled')),
  progress integer NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
  stage text NOT NULL DEFAULT '',
  input jsonb NOT NULL,
  output jsonb,
  cost_points bigint NOT NULL DEFAULT 0 CHECK (cost_points >= 0),
  original_cost_points bigint NOT NULL DEFAULT 0 CHECK (original_cost_points >= 0),
  upstream_cost_micros bigint NOT NULL DEFAULT 0 CHECK (upstream_cost_micros >= 0),
  error text NOT NULL DEFAULT '',
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  queue_name text NOT NULL,
  idempotency_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  completed_at timestamptz,
  UNIQUE (owner_id, idempotency_key)
);
CREATE INDEX generation_jobs_owner_idx ON generation_jobs (owner_id, created_at DESC);
CREATE INDEX generation_jobs_status_idx ON generation_jobs (status, created_at);
CREATE INDEX generation_jobs_work_idx ON generation_jobs (work_id, created_at DESC) WHERE work_id IS NOT NULL;

CREATE TABLE job_attempts (
  id text PRIMARY KEY,
  job_id text NOT NULL REFERENCES generation_jobs(id) ON DELETE CASCADE,
  attempt_no integer NOT NULL,
  provider_id text REFERENCES ai_providers(id) ON DELETE SET NULL,
  status text NOT NULL,
  error text NOT NULL DEFAULT '',
  started_at timestamptz NOT NULL,
  completed_at timestamptz,
  UNIQUE (job_id, attempt_no)
);

CREATE TABLE usage_records (
  id text PRIMARY KEY,
  job_id text REFERENCES generation_jobs(id) ON DELETE SET NULL,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  provider_id text REFERENCES ai_providers(id) ON DELETE SET NULL,
  model_id text REFERENCES ai_models(id) ON DELETE SET NULL,
  capability text NOT NULL,
  units bigint NOT NULL DEFAULT 0,
  cost_micros bigint NOT NULL DEFAULT 0 CHECK (cost_micros >= 0),
  latency_ms integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX usage_records_owner_idx ON usage_records (owner_id, created_at DESC);

CREATE TRIGGER ai_providers_touch_updated_at BEFORE UPDATE ON ai_providers
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER ai_models_touch_updated_at BEFORE UPDATE ON ai_models
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER prompt_templates_touch_updated_at BEFORE UPDATE ON prompt_templates
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER plans_touch_updated_at BEFORE UPDATE ON plans
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER point_accounts_touch_updated_at BEFORE UPDATE ON point_accounts
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER subscriptions_touch_updated_at BEFORE UPDATE ON subscriptions
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER orders_touch_updated_at BEFORE UPDATE ON orders
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER payments_touch_updated_at BEFORE UPDATE ON payments
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER invoices_touch_updated_at BEFORE UPDATE ON invoices
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS usage_records;
DROP TABLE IF EXISTS job_attempts;
DROP TABLE IF EXISTS generation_jobs;
DROP TABLE IF EXISTS invites;
DROP TABLE IF EXISTS invoices;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS point_ledger;
DROP TABLE IF EXISTS point_accounts;
DROP TABLE IF EXISTS plans;
DROP TABLE IF EXISTS tool_pricing;
DROP TABLE IF EXISTS prompt_templates;
DROP TABLE IF EXISTS ai_models;
DROP TABLE IF EXISTS ai_providers;
