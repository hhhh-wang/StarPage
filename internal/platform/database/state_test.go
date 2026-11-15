package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func databaseFixture(t *testing.T, migrations ...string) (string, string, *pgx.Conn) {
	t.Helper()
	databaseURL := os.Getenv("STARPAGE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("STARPAGE_TEST_DATABASE_URL not set; PostgreSQL integration tests not executed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal("PostgreSQL test connection unavailable")
	}
	var version string
	if err := connection.QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil || !strings.HasPrefix(version, "16.") {
		t.Fatal("PostgreSQL 16 test instance required")
	}
	if _, err := connection.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA public"); err != nil {
		t.Fatal("test citext extension unavailable")
	}
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		t.Fatal(err)
	}
	schema := "starpage_test_" + hex.EncodeToString(bytes)
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE SCHEMA "+quoted+"; SET search_path TO "+quoted+",public"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer connection.Close(context.Background())
		if !strings.HasPrefix(schema, "starpage_test_") || !schemaPattern.MatchString(schema) {
			t.Error("unsafe test schema cleanup")
			return
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := connection.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("test schema cleanup failed")
		}
	})
	for _, name := range migrations {
		body, err := os.ReadFile(filepath.Join("../../../db/migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		up, err := ParseUp(string(body))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := connection.Exec(ctx, up); err != nil {
			t.Fatalf("test migration %s: %v", name, err)
		}
	}
	return databaseURL, schema, connection
}

func TestStateStoreCASInitializeAndConcurrentWrites(t *testing.T) {
	url, schema, _ := databaseFixture(t, "000006_application_state.sql", "000040_application_state_revision.sql", "000042_application_state_commits.sql")
	ctx := context.Background()
	a, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("store open failed")
	}
	t.Cleanup(a.Close)
	b, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("store open failed")
	}
	t.Cleanup(b.Close)
	if err := a.Save(ctx, 1, []byte(`{}`)); err == nil {
		t.Fatal("save without load accepted")
	}
	if _, _, err := a.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.Save(ctx, 1, []byte(`{"value":"first"}`)); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(ctx, 1, []byte(`{"value":"other"}`)); !errors.Is(err, ErrStateConflict) {
		t.Fatal("initialization overwrote another store")
	}
	if _, _, err := b.Load(ctx); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	var group sync.WaitGroup
	for index, store := range []*StateStore{a, b} {
		group.Add(1)
		go func(i int, s *StateStore) {
			defer group.Done()
			body, _ := json.Marshal(map[string]int{"winner": i})
			results <- s.Save(ctx, 1, body)
		}(index, store)
	}
	group.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrStateConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("concurrent stores did not produce one successful CAS and one conflict")
	}
	_, body, err := b.Load(ctx)
	if err != nil || !strings.Contains(string(body), "winner") {
		t.Fatal("successful payload lost")
	}
	if err := a.CheckRevision(ctx); err != nil && !errors.Is(err, ErrStateConflict) {
		t.Fatal(err)
	}
}

func TestStateStoreRollbackPreservesVersionAndOldMigrationDefaults(t *testing.T) {
	url, schema, connection := databaseFixture(t, "000006_application_state.sql")
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `INSERT INTO application_state(id,schema_version,payload) VALUES('default',1,'{"legacy":true}')`); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("../../../db/migrations/000040_application_state_revision.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _ := ParseUp(string(body))
	if _, err := connection.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	commitMigration, err := os.ReadFile("../../../db/migrations/000042_application_state_commits.sql")
	if err != nil {
		t.Fatal(err)
	}
	commitUp, _ := ParseUp(string(commitMigration))
	if _, err := connection.Exec(ctx, commitUp); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("store open failed")
	}
	t.Cleanup(s.Close)
	if _, _, err := s.Load(ctx); err != nil {
		t.Fatal(err)
	}
	before, loaded := s.Revision()
	if !loaded || before != 0 {
		t.Fatal("old migration revision default changed")
	}
	if err := s.Save(ctx, 1, []byte(`invalid JSON`)); err == nil {
		t.Fatal("malformed JSON saved")
	}
	after, _ := s.Revision()
	if before != after {
		t.Fatal("failed save advanced database revision")
	}
	if err := s.Save(ctx, 1, []byte(`{"recovered":true}`)); err != nil {
		t.Fatal(err)
	}
	if revision, _ := s.Revision(); revision != 1 {
		t.Fatal("first committed revision incorrect")
	}
}
