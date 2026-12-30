-- +goose Up
CREATE TABLE admin_account_command_receipts (
    actor_id text NOT NULL REFERENCES admin_users(id),
    request_key varchar(100) NOT NULL CHECK (request_key ~ '^[A-Za-z0-9_.:-]+$' AND request_key NOT IN ('.','..')),
    admin_id text NOT NULL REFERENCES admin_users(id),
    operation text NOT NULL CHECK (operation IN ('create','update')),
    input_hash text NOT NULL CHECK (input_hash ~ '^[0-9a-f]{64}$'),
    result bytea NOT NULL CHECK (octet_length(result) > 28),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (actor_id, request_key)
);

ALTER TABLE admin_account_command_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_account_command_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY admin_account_receipt_scope ON admin_account_command_receipts
    USING (current_setting('app.identity_kind',true)='admin' AND actor_id=current_setting('app.identity_subject',true))
    WITH CHECK (current_setting('app.identity_kind',true)='admin' AND actor_id=current_setting('app.identity_subject',true)
        AND current_setting('app.repository_projection',true)='1');
CREATE TRIGGER admin_account_receipt_immutable BEFORE UPDATE OR DELETE ON admin_account_command_receipts
    FOR EACH ROW EXECUTE FUNCTION starpage_admin_authentication_immutable();

-- +goose Down
ALTER TABLE admin_account_command_receipts NO FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM admin_account_command_receipts) THEN
        RAISE EXCEPTION 'administrator account downgrade would discard original command receipts';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE admin_account_command_receipts;
