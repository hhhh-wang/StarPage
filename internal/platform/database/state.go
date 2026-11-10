package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const applicationStateID = "default"

// StateStore persists the application snapshot while domain repositories are
// migrated incrementally. It never owns schema creation; migrations do.
type StateStore struct {
	pool *pgxpool.Pool
}

func OpenStateStore(ctx context.Context, databaseURL, schema string) (*StateStore, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if schema == "" {
		schema = "public"
	}
	if !schemaPattern.MatchString(schema) {
		return nil, errors.New("database schema contains invalid characters")
	}

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET search_path TO "+quotedSchema+", public")
		return err
	}
	config.MaxConns = 4
	config.MinConns = 1
	config.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &StateStore{pool: pool}, nil
}

func (s *StateStore) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

func (s *StateStore) Load(ctx context.Context) (schemaVersion int, payload []byte, err error) {
	if s == nil || s.pool == nil {
		return 0, nil, errors.New("state store is not configured")
	}
	row := s.pool.QueryRow(ctx, `
		SELECT schema_version, payload
		FROM application_state
		WHERE id = $1`, applicationStateID)
	if err := row.Scan(&schemaVersion, &payload); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil, nil
		}
		return 0, nil, fmt.Errorf("load application state: %w", err)
	}
	return schemaVersion, payload, nil
}

func (s *StateStore) Save(ctx context.Context, schemaVersion int, payload []byte) error {
	if s == nil || s.pool == nil {
		return errors.New("state store is not configured")
	}
	if schemaVersion <= 0 {
		return errors.New("application state schema version must be positive")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO application_state (id, schema_version, payload, updated_at)
		VALUES ($1, $2, $3::jsonb, now())
		ON CONFLICT (id) DO UPDATE SET
			schema_version = EXCLUDED.schema_version,
			payload = EXCLUDED.payload,
			updated_at = now()`,
		applicationStateID, schemaVersion, string(payload))
	if err != nil {
		return fmt.Errorf("save application state: %w", err)
	}
	return nil
}
