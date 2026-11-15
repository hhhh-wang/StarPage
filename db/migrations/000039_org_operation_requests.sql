-- +goose Up
CREATE TABLE org_operation_requests (
  organization_id text NOT NULL REFERENCES organizations(id),
  actor_id text NOT NULL,
  request_key varchar(100) NOT NULL,
  kind varchar(40) NOT NULL,
  resource_id text NOT NULL,
  user_id text NOT NULL DEFAULT '',
  points bigint NOT NULL DEFAULT 0 CHECK (points >= 0),
  digest varchar(64) NOT NULL,
  status text NOT NULL DEFAULT 'succeeded' CHECK (status = 'succeeded'),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, actor_id, request_key)
);
ALTER TABLE org_operation_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_operation_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY org_operation_requests_tenant_isolation ON org_operation_requests
  USING (organization_id = current_setting('app.organization_id', true))
  WITH CHECK (organization_id = current_setting('app.organization_id', true));

-- +goose Down
DROP TABLE org_operation_requests;
