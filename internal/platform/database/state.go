package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const applicationStateID = "default"

// StateStore persists the application snapshot while domain repositories are
// migrated incrementally. It never owns schema creation; migrations do.
type StateStore struct {
	pool             *pgxpool.Pool
	mu               sync.Mutex
	loaded           bool
	expectedRevision int64
	pendingCommit    *stateCommitAttempt
	workerQueue      bool
}

func (s *StateStore) EnableWorkerQueue(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workerQueue = enabled
}

type stateCommitAttempt struct {
	id        string
	revision  int64
	hash      string
	resolved  bool
	committed bool
}

type StateCommitResolution struct {
	Known     bool
	Committed bool
}

var ErrStateConflict = errors.New("application state version conflict")

type StateConflictError struct {
	ExpectedRevision int64
	CurrentRevision  int64
}

func (e *StateConflictError) Error() string {
	return fmt.Sprintf("application state changed from revision %d to %d", e.ExpectedRevision, e.CurrentRevision)
}
func (e *StateConflictError) Unwrap() error { return ErrStateConflict }

func (s *StateStore) Revision() (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.expectedRevision, s.loaded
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
	s.mu.Lock()
	defer s.mu.Unlock()
	var revision int64
	row := s.pool.QueryRow(ctx, `
		SELECT schema_version, payload, state_revision
		FROM application_state
		WHERE id = $1`, applicationStateID)
	if err := row.Scan(&schemaVersion, &payload, &revision); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.expectedRevision, s.loaded = -1, true
			return 0, nil, nil
		}
		return 0, nil, fmt.Errorf("load application state: %w", err)
	}
	s.expectedRevision, s.loaded = revision, true
	return schemaVersion, payload, nil
}

func (s *StateStore) Save(ctx context.Context, schemaVersion int, payload []byte) error {
	return s.saveState(ctx, schemaVersion, payload, nil)
}

type StateCommitUnconfirmedError struct{ Cause error }

func (e *StateCommitUnconfirmedError) Error() string {
	return "application state commit could not be confirmed"
}
func (e *StateCommitUnconfirmedError) Unwrap() error { return e.Cause }

func (s *StateStore) saveState(ctx context.Context, schemaVersion int, payload []byte, receipt *editor.SaveReceipt) error {
	if s == nil || s.pool == nil {
		return errors.New("state store is not configured")
	}
	if schemaVersion <= 0 {
		return errors.New("application state schema version must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		return errors.New("application state must be loaded before saving")
	}
	if s.pendingCommit != nil {
		if !s.pendingCommit.resolved {
			return &StateCommitUnconfirmedError{Cause: errors.New("previous application state commit is unresolved")}
		}
		s.pendingCommit = nil
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin application state save: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	if err := lockStateCommit(ctx, tx); err != nil {
		return err
	}
	if err := lockWorkerMutationLease(ctx, tx); err != nil {
		return err
	}
	versions, previousPayload, hasState, err := readProjectionVersions(ctx, tx, true)
	if err != nil {
		return err
	}
	var nextRevision int64
	if s.expectedRevision < 0 {
		err = tx.QueryRow(ctx, `INSERT INTO application_state(id,schema_version,payload,state_revision,updated_at)
			VALUES($1,$2,$3::jsonb,1,now()) ON CONFLICT(id) DO NOTHING RETURNING state_revision`, applicationStateID, schemaVersion, string(payload)).Scan(&nextRevision)
	} else {
		err = tx.QueryRow(ctx, `UPDATE application_state SET schema_version=$2,payload=$3::jsonb,state_revision=state_revision+1,updated_at=now()
			WHERE id=$1 AND state_revision=$4 RETURNING state_revision`, applicationStateID, schemaVersion, string(payload), s.expectedRevision).Scan(&nextRevision)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		current := int64(-1)
		if readErr := tx.QueryRow(ctx, "SELECT state_revision FROM application_state WHERE id=$1", applicationStateID).Scan(&current); readErr != nil && !errors.Is(readErr, pgx.ErrNoRows) {
			return fmt.Errorf("read conflicting application state: %w", readErr)
		}
		return &StateConflictError{ExpectedRevision: s.expectedRevision, CurrentRevision: current}
	}
	if err != nil {
		return fmt.Errorf("save application state: %w", err)
	}
	if err := revalidateSMSConsumption(ctx, tx, false); err != nil {
		return err
	}
	if !hasState {
		versions, _, _, err = readProjectionVersions(ctx, tx, false)
		if err != nil {
			return err
		}
	}
	if versions.Identity >= 0 {
		if err := syncBillingPlans(ctx, tx, payload, previousPayload, versions.Identity == 0); err != nil {
			return err
		}
		if err := syncIdentityProjection(ctx, tx, payload, previousPayload, versions.Identity == 0); err != nil {
			return err
		}
	}
	if err := syncEditorProjection(ctx, tx, payload, previousPayload, versions.Editor == 0); err != nil {
		return fmt.Errorf("sync editor projection: %w", err)
	}
	if err := syncContentProjection(ctx, tx, payload, previousPayload, versions.Content == 0); err != nil {
		return err
	}
	if versions.Creative >= 0 {
		if err := syncCreativeProjection(ctx, tx, payload, previousPayload, versions.Creative == 0); err != nil {
			return err
		}
	}
	if err := syncGenerationProjection(ctx, tx, payload, previousPayload, versions.Generation == 0); err != nil {
		return err
	}
	if versions.AIConfiguration >= 0 {
		if err := syncAIConfigurationProjection(ctx, tx, payload, previousPayload, versions.AIConfiguration == 0); err != nil {
			return err
		}
	}
	if versions.Publication >= 0 {
		if err := syncCommunityProjection(ctx, tx, payload, previousPayload, versions.Publication == 0, versions.PublicationCommand >= 0); err != nil {
			return err
		}
	}
	if versions.Commerce >= 0 {
		if err := syncCommerceProjection(ctx, tx, payload, previousPayload, versions.Commerce == 0); err != nil {
			return err
		}
	}
	if versions.AccountActivity >= 0 {
		if err := syncAccountActivityTimestamps(ctx, tx, payload, previousPayload, versions.AccountActivity == 0); err != nil {
			return err
		}
	}
	if versions.AccountRead >= 0 {
		if err := syncAccountReadProjection(ctx, tx, payload, previousPayload, versions.AccountRead == 0); err != nil {
			return err
		}
	}
	if versions.Delivery >= 0 {
		if err := syncDeliveryProjection(ctx, tx, payload, previousPayload, versions.Delivery == 0); err != nil {
			return err
		}
	}
	if versions.CMS >= 0 {
		if err := syncCMSProjection(ctx, tx, payload, previousPayload, versions.CMS == 0); err != nil {
			return err
		}
	}
	if versions.Education >= 0 {
		if err := syncEducationProjection(ctx, tx, payload, previousPayload, versions.Education == 0); err != nil {
			return err
		}
	}
	if versions.Operations >= 0 {
		if err := syncOperationsProjection(ctx, tx, payload, previousPayload, versions.Operations == 0); err != nil {
			return err
		}
	}
	if versions.Timestamp == 0 {
		if err := syncSourceTimestampProjection(ctx, tx, payload); err != nil {
			return err
		}
	}
	if versions.Statistics >= 0 {
		if err := syncStatisticsTimestamps(ctx, tx, payload, previousPayload, versions.Statistics == 0); err != nil {
			return err
		}
	}
	if versions.Export >= 0 {
		if err := syncExportProjection(ctx, tx, payload); err != nil {
			return err
		}
	}
	if versions.File >= 0 {
		if err := syncGeneratedFileProjection(ctx, tx, payload, versions.ContentCommand >= 0 && versions.MediaAccess >= 0); err != nil {
			return err
		}
	}
	if versions.EditorCommand >= 0 {
		if err := syncEditorCommandProjection(ctx, tx, payload, previousPayload, versions.EditorCommand == 0); err != nil {
			return err
		}
	}
	if versions.PublicationCommand >= 0 {
		if err := syncPublicationCommandProjection(ctx, tx, payload, previousPayload, versions.PublicationCommand == 0); err != nil {
			return err
		}
	}
	if versions.ModerationCommand >= 0 {
		if err := syncModerationCommandProjection(ctx, tx, payload, previousPayload, versions.ModerationCommand == 0); err != nil {
			return err
		}
	}
	if versions.AdminMFA >= 0 {
		if err := syncAdminMFAProjection(ctx, tx, payload, previousPayload, versions.AdminMFA == 0); err != nil {
			return err
		}
	}
	if versions.OrgCommand >= 0 {
		if err := backfillOrgCommandProjection(ctx, tx, payload, versions.OrgCommand == 0); err != nil {
			return err
		}
	}
	if versions.LibraryCommand >= 0 {
		if err := backfillLibraryCommandProjection(ctx, tx, payload, versions.LibraryCommand == 0); err != nil {
			return err
		}
	}
	if versions.ContentCommand >= 0 {
		if err := syncContentCommandProjection(ctx, tx, payload, previousPayload, versions.ContentCommand == 0); err != nil {
			return err
		}
	}
	if versions.CreativeCommand >= 0 {
		if err := backfillCreativeCommandProjection(ctx, tx, payload, versions.CreativeCommand == 0); err != nil {
			return err
		}
	}
	if err := syncEditorRemovals(ctx, tx, previousPayload, payload, versions.EditorCommand >= 0, versions.PublicationCommand >= 0); err != nil {
		return err
	}
	if err := syncMediaProjection(ctx, tx, payload, previousPayload, versions.Media == 0); err != nil {
		return err
	}
	if versions.Catalog >= 0 {
		if err := syncCatalogModerationProjection(ctx, tx, payload, previousPayload, versions.Catalog == 0); err != nil {
			return err
		}
	}
	if versions.MediaAccess >= 0 {
		if err := syncMediaAccessProjection(ctx, tx, payload, previousPayload, versions.MediaAccess == 0); err != nil {
			return err
		}
	}
	if s.workerQueue {
		if err := syncWorkerQueue(ctx, tx, payload); err != nil {
			return err
		}
	}
	if err := insertEditorReceipt(ctx, tx, receipt); err != nil {
		return err
	}
	var projection editorProjection
	if json.Unmarshal(payload, &projection) == nil && (projection.Works != nil || projection.Documents != nil) {
		if _, err := tx.Exec(ctx, "UPDATE application_state SET editor_projection_version=1 WHERE id=$1", applicationStateID); err != nil {
			return err
		}
	}
	digest := sha256.Sum256(payload)
	attempt := &stateCommitAttempt{id: idgen.New("commit"), revision: nextRevision, hash: hex.EncodeToString(digest[:])}
	if _, err := tx.Exec(ctx, `INSERT INTO application_state_commits(commit_id,state_id,state_revision,payload_hash)
		VALUES($1,$2,$3,$4)`, attempt.id, applicationStateID, nextRevision, attempt.hash); err != nil {
		return fmt.Errorf("record application state commit: %w", err)
	}
	if err := lockWorkerMutationLease(ctx, tx); err != nil {
		return err
	}
	if err := commitDispatchStep(ctx, tx); err != nil {
		return err
	}
	if err := revalidateSMSConsumption(ctx, tx, true); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		var rejected *pgconn.PgError
		if errors.Is(err, pgx.ErrTxCommitRollback) || errors.As(err, &rejected) {
			return fmt.Errorf("application state commit rolled back: %w", err)
		}
		s.pendingCommit = attempt
		return &StateCommitUnconfirmedError{Cause: err}
	}
	s.expectedRevision = nextRevision
	return nil
}

// 与原事务的锁串行后再查回执；当前快照已经推进也能核对历史提交，查不到才证明回滚。
func (s *StateStore) ResolvePendingCommit(ctx context.Context) (StateCommitResolution, error) {
	if s == nil || s.pool == nil {
		return StateCommitResolution{}, errors.New("state store is not configured")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	attempt := s.pendingCommit
	if attempt == nil {
		return StateCommitResolution{}, nil
	}
	if attempt.resolved {
		return StateCommitResolution{Known: true, Committed: attempt.committed}, nil
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return StateCommitResolution{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := lockStateCommit(ctx, tx); err != nil {
		return StateCommitResolution{}, err
	}
	var revision int64
	var hash string
	err = tx.QueryRow(ctx, `SELECT state_revision,payload_hash FROM application_state_commits
		WHERE commit_id=$1 AND state_id=$2`, attempt.id, applicationStateID).Scan(&revision, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return StateCommitResolution{}, err
	}
	committed := err == nil
	if committed && (revision != attempt.revision || hash != attempt.hash) {
		return StateCommitResolution{}, errors.New("application state commit receipt does not match the pending save")
	}
	attempt.resolved, attempt.committed = true, committed
	return StateCommitResolution{Known: true, Committed: committed}, nil
}

func lockStateCommit(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(current_schema() || '.application_state.default', 0))`)
	return err
}

func (s *StateStore) CheckRevision(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		return errors.New("application state is not loaded")
	}
	current := int64(-1)
	err := s.pool.QueryRow(ctx, "SELECT state_revision FROM application_state WHERE id=$1", applicationStateID).Scan(&current)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if current != s.expectedRevision {
		return &StateConflictError{ExpectedRevision: s.expectedRevision, CurrentRevision: current}
	}
	return nil
}
