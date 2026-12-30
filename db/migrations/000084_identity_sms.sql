-- +goose Up
-- 每个手机号与用途只有一个短期窗口。scope_key 和 owner 均为服务端派生摘要。
CREATE TABLE identity_sms_challenges (
    scope_key text PRIMARY KEY CHECK (scope_key ~ '^[0-9a-f]{64}$'),
    purpose text NOT NULL CHECK (purpose IN ('login', 'reset', 'guardian_consent')),
    schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version = 1),
    state jsonb NOT NULL CHECK (
        jsonb_typeof(state) = 'object'
        AND state ? 'requests'
        AND jsonb_typeof(state->'requests') = 'array'
        AND jsonb_array_length(state->'requests') BETWEEN 1 AND 15
        AND (NOT (state ? 'active') OR (
            jsonb_typeof(state->'active') = 'object'
            AND (state->'active') ?& ARRAY['id','owner','expiresAt']
            AND (state#>>'{active,owner}') ~ '^[0-9a-f]{64}$'
            AND (NOT (state->'active' ? 'digest') OR (state#>>'{active,digest}') ~ '^[0-9a-f]{64}$')
            AND (NOT (state->'active' ? 'failures') OR jsonb_array_length(state#>'{active,failures}') <= 5)
            AND NOT (state->'active' ? 'consumedBy' AND state->'active' ? 'digest')
        ))
    ),
    prune_at timestamptz NOT NULL
);
CREATE INDEX identity_sms_prune_idx ON identity_sms_challenges (prune_at, scope_key);
ALTER TABLE identity_sms_challenges ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_sms_challenges FORCE ROW LEVEL SECURITY;
CREATE POLICY identity_sms_scope ON identity_sms_challenges
    USING (scope_key = current_setting('app.sms_scope', true))
    WITH CHECK (scope_key = current_setting('app.sms_scope', true));
CREATE POLICY identity_sms_expired_read ON identity_sms_challenges FOR SELECT
    USING (current_setting('app.sms_cleanup', true) = '1' AND prune_at <= statement_timestamp());
CREATE POLICY identity_sms_expired_delete ON identity_sms_challenges FOR DELETE
    USING (current_setting('app.sms_cleanup', true) = '1' AND prune_at <= statement_timestamp());

-- +goose Down
ALTER TABLE identity_sms_challenges NO FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM identity_sms_challenges WHERE prune_at > clock_timestamp()) THEN
        RAISE EXCEPTION 'active SMS verification or request deduplication window exists';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE identity_sms_challenges;
