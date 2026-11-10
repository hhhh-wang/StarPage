package database

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WithTenant runs tenant-scoped work in a transaction whose RLS context is
// local to that transaction. Callers must use a NOSUPERUSER/NOBYPASSRLS role;
// migration or platform roles with BYPASSRLS must never be reused for tenant
// queries.
func WithTenant(ctx context.Context, pool *pgxpool.Pool, organizationID string, fn func(pgx.Tx) error) error {
	organizationID = strings.TrimSpace(organizationID)
	if pool == nil {
		return errors.New("tenant database pool is not configured")
	}
	if organizationID == "" {
		return errors.New("organization id is required")
	}
	if fn == nil {
		return errors.New("tenant transaction callback is required")
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.organization_id', $1, true)", organizationID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
