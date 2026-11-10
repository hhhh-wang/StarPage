-- +goose Up
CREATE TABLE org_templates (
  id text PRIMARY KEY,
  organization_id text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  title text NOT NULL,
  type text NOT NULL CHECK (type IN ('lesson-plan', 'activity', 'worksheet', 'rubric')),
  grade text NOT NULL DEFAULT '',
  subject text NOT NULL DEFAULT '',
  summary text NOT NULL DEFAULT '',
  content text NOT NULL DEFAULT '',
  tags text[] NOT NULL DEFAULT '{}',
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
  usage_count integer NOT NULL DEFAULT 0 CHECK (usage_count >= 0),
  created_by text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX org_templates_org_idx ON org_templates (organization_id, status, updated_at DESC);

-- +goose Down
DROP TABLE IF EXISTS org_templates;
