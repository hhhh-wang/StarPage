package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type compatibilityPatch struct {
	Path         []string
	Value        any
	Append       bool
	Prepend      bool
	CreateParent bool
	Delete       bool
}

// 命令更新关系表并在同一事务补丁兼容状态，不接收或重放进程缓存的整站候选快照。
func (s *StateStore) runDomainCommand(ctx context.Context, change func(pgx.Tx) ([]compatibilityPatch, error)) error {
	if s == nil || s.pool == nil {
		return errors.New("domain command store is unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingCommit != nil {
		if !s.pendingCommit.resolved {
			return &StateCommitUnconfirmedError{Cause: errors.New("a previous domain commit remains unconfirmed")}
		}
		s.pendingCommit = nil
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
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
	var metadata []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(a)-'payload' FROM application_state a WHERE id=$1 FOR UPDATE`, applicationStateID).Scan(&metadata); err != nil {
		return err
	}
	versions := legacyProjectionVersions()
	if err := json.Unmarshal(metadata, &versions); err != nil || !versions.ready() || versions.MediaAccess != 1 {
		return errors.New("domain projections must be initialized before command writes")
	}
	patches, err := change(tx)
	if err != nil {
		return err
	}
	if len(patches) == 0 {
		return nil
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"savedAt"}, Value: now.UTC()})
	expression := "payload"
	args := []any{applicationStateID}
	seen := map[string]bool{}
	parents := map[string]bool{}
	for _, patch := range patches {
		if len(patch.Path) == 0 || len(patch.Path) > 3 || seen[strings.Join(patch.Path, "\x00")] {
			return errors.New("domain compatibility patch is invalid")
		}
		seen[strings.Join(patch.Path, "\x00")] = true
		if patch.Delete {
			if patch.Value != nil || patch.Append || patch.Prepend || patch.CreateParent {
				return errors.New("domain delete patch cannot contain a replacement or array operation")
			}
			args = append(args, patch.Path)
			pathArg := fmt.Sprintf("$%d::text[]", len(args))
			expression = `(` + expression + ` #- ` + pathArg + `)`
			if len(patch.Path) > 1 {
				parents[strings.Join(patch.Path[:len(patch.Path)-1], "\x00")] = true
			}
			continue
		}
		body, err := json.Marshal(patch.Value)
		if err != nil {
			return err
		}
		args = append(args, patch.Path, string(body))
		pathArg, valueArg := fmt.Sprintf("$%d::text[]", len(args)-1), fmt.Sprintf("$%d::jsonb", len(args))
		if patch.CreateParent && len(patch.Path) < 2 {
			return errors.New("domain patch parent is invalid")
		}
		for level := 1; level < len(patch.Path); level++ {
			parent := patch.Path[:level]
			key := strings.Join(parent, "\x00")
			if patch.CreateParent && !parents[key] {
				args = append(args, parent)
				parentArg := fmt.Sprintf("$%d::text[]", len(args))
				expression = `jsonb_set(` + expression + `,` + parentArg + `,COALESCE(NULLIF(payload #> ` + parentArg + `,'null'::jsonb),'{}'::jsonb),true)`
			}
			parents[key] = true
		}
		value := valueArg
		if patch.Append && patch.Prepend {
			return errors.New("domain array patch cannot append and prepend")
		}
		if patch.Prepend {
			value = valueArg + ` || COALESCE(NULLIF(payload #> ` + pathArg + `,'null'::jsonb),'[]'::jsonb)`
		} else if patch.Append {
			value = `COALESCE(NULLIF(payload #> ` + pathArg + `,'null'::jsonb),'[]'::jsonb) || ` + valueArg
		}
		expression = `jsonb_set(` + expression + `,` + pathArg + `,` + value + `,true)`
	}
	var nextRevision int64
	var hash string
	if err := tx.QueryRow(ctx, `UPDATE application_state SET payload=`+expression+`,state_revision=state_revision+1,updated_at=clock_timestamp() WHERE id=$1
 RETURNING state_revision,encode(sha256(convert_to(payload::text,'UTF8')),'hex')`, args...).Scan(&nextRevision, &hash); err != nil {
		return err
	}
	attempt := &stateCommitAttempt{id: idgen.New("commit"), revision: nextRevision, hash: hash}
	if _, err := tx.Exec(ctx, `INSERT INTO application_state_commits(commit_id,state_id,state_revision,payload_hash) VALUES($1,$2,$3,$4)`, attempt.id, applicationStateID, attempt.revision, attempt.hash); err != nil {
		return err
	}
	if err := lockWorkerMutationLease(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		var rejected *pgconn.PgError
		if errors.Is(err, pgx.ErrTxCommitRollback) || errors.As(err, &rejected) {
			return fmt.Errorf("domain command transaction rolled back: %w", err)
		}
		s.pendingCommit = attempt
		return &StateCommitUnconfirmedError{Cause: err}
	}
	// 保留已加载快照版本，让旧写入口先刷新，而不能把尚未读取的兼容补丁当作本地缓存。
	return nil
}
