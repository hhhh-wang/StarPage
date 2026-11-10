package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var schemaPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

type Migration struct {
	Name string
	Up   string
}

type Runner struct {
	connection *pgx.Conn
	schema     string
}

func Open(ctx context.Context, databaseURL, schema string) (*Runner, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if schema == "" {
		schema = "public"
	}
	if !schemaPattern.MatchString(schema) {
		return nil, errors.New("migration schema contains invalid characters")
	}
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	connection, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+quotedSchema); err != nil {
		_ = connection.Close(ctx)
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if _, err := connection.Exec(ctx, "SET search_path TO "+quotedSchema+", public"); err != nil {
		_ = connection.Close(ctx)
		return nil, fmt.Errorf("set search path: %w", err)
	}
	return &Runner{connection: connection, schema: schema}, nil
}

func (r *Runner) Close(ctx context.Context) error {
	return r.connection.Close(ctx)
}

func (r *Runner) ApplyDirectory(ctx context.Context, directory string) ([]string, error) {
	if _, err := r.connection.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return nil, fmt.Errorf("create migration table: %w", err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	applied := make([]string, 0)
	for _, name := range names {
		var exists bool
		if err := r.connection.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name = $1)", name).Scan(&exists); err != nil {
			return applied, fmt.Errorf("check migration %s: %w", name, err)
		}
		if exists {
			continue
		}
		body, err := os.ReadFile(filepath.Clean(filepath.Join(directory, name)))
		if err != nil {
			return applied, fmt.Errorf("read migration %s: %w", name, err)
		}
		up, err := ParseUp(string(body))
		if err != nil {
			return applied, fmt.Errorf("parse migration %s: %w", name, err)
		}
		tx, err := r.connection.Begin(ctx)
		if err != nil {
			return applied, fmt.Errorf("begin migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, up); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (name) VALUES ($1)", name); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return applied, fmt.Errorf("commit migration %s: %w", name, err)
		}
		applied = append(applied, name)
	}
	return applied, nil
}

func ParseUp(source string) (string, error) {
	const upMarker = "-- +goose Up"
	const downMarker = "-- +goose Down"
	upIndex := strings.Index(source, upMarker)
	if upIndex < 0 {
		return "", errors.New("missing -- +goose Up marker")
	}
	body := source[upIndex+len(upMarker):]
	if downIndex := strings.Index(body, downMarker); downIndex >= 0 {
		body = body[:downIndex]
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return "", errors.New("migration up section is empty")
	}
	return body, nil
}

func ValidateFiles(directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		body, err := os.ReadFile(filepath.Clean(filepath.Join(directory, entry.Name())))
		if err != nil {
			return err
		}
		if _, err := ParseUp(string(body)); err != nil {
			return fmt.Errorf("%s: %w", entry.Name(), err)
		}
	}
	return nil
}

type MigrationStatus struct {
	Name      string
	Applied   bool
	AppliedAt *time.Time
}
