-- +goose Up
CREATE TABLE print_products (
  id text PRIMARY KEY,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  binding text NOT NULL,
  size text NOT NULL,
  paper text NOT NULL,
  cover text NOT NULL,
  base_price_cents bigint NOT NULL CHECK (base_price_cents >= 0),
  per_page_cents bigint NOT NULL CHECK (per_page_cents >= 0),
  min_pages integer NOT NULL CHECK (min_pages > 0),
  max_pages integer NOT NULL CHECK (max_pages >= min_pages),
  production_days integer NOT NULL CHECK (production_days > 0),
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE print_addresses (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  recipient text NOT NULL,
  phone text NOT NULL,
  province text NOT NULL,
  city text NOT NULL,
  district text NOT NULL,
  detail text NOT NULL,
  postal_code text NOT NULL DEFAULT '',
  is_default boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX print_addresses_user_idx ON print_addresses (user_id, is_default DESC, updated_at DESC);

CREATE TABLE print_orders (
  id text PRIMARY KEY,
  billing_order_id text NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  work_id text NOT NULL REFERENCES works(id) ON DELETE RESTRICT,
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE RESTRICT,
  product_id text NOT NULL REFERENCES print_products(id) ON DELETE RESTRICT,
  product_name text NOT NULL,
  title text NOT NULL,
  cover_url text NOT NULL DEFAULT '',
  address_id text NOT NULL REFERENCES print_addresses(id) ON DELETE RESTRICT,
  recipient text NOT NULL,
  phone text NOT NULL,
  address_text text NOT NULL,
  copies integer NOT NULL DEFAULT 1 CHECK (copies BETWEEN 1 AND 10),
  page_count integer NOT NULL CHECK (page_count > 0),
  amount_cents bigint NOT NULL CHECK (amount_cents >= 0),
  status text NOT NULL DEFAULT 'pending_payment' CHECK (status IN ('pending_payment', 'paid', 'production', 'shipped', 'completed', 'canceled', 'refunded')),
  tracking_company text NOT NULL DEFAULT '',
  tracking_no text NOT NULL DEFAULT '',
  paid_at timestamptz,
  production_at timestamptz,
  shipped_at timestamptz,
  completed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX print_orders_user_idx ON print_orders (user_id, created_at DESC);
CREATE INDEX print_orders_status_idx ON print_orders (status, created_at);

CREATE TRIGGER print_products_touch_updated_at BEFORE UPDATE ON print_products
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER print_addresses_touch_updated_at BEFORE UPDATE ON print_addresses
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER print_orders_touch_updated_at BEFORE UPDATE ON print_orders
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS print_orders;
DROP TABLE IF EXISTS print_addresses;
DROP TABLE IF EXISTS print_products;
