package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ ai.Repository = (*StateStore)(nil)
var _ billing.Repository = (*StateStore)(nil)

const generationJobColumns = `id,owner_id,business_work_id,capability,provider_key,model_key,status,progress,stage,input,output,cost_points,original_cost_points,discount_percent,error,dead_letter,attempts,upstream_cost_micros,queue_name,retry_of,retry_request_key,retry_admin_id,created_at,started_at,completed_at,request_key,request_hash,request_id,source_timestamps,COALESCE(to_jsonb(generation_jobs)->>'creative_source_stamp',''),COALESCE(to_jsonb(generation_jobs)->>'cost_source','')`

func scanGenerationJob(row pgx.Row) (ai.Job, error) {
	var job ai.Job
	var input, output, timestamps []byte
	err := row.Scan(&job.ID, &job.OwnerID, &job.WorkID, &job.Capability, &job.Provider, &job.Model, &job.Status, &job.Progress, &job.Stage, &input, &output, &job.Cost, &job.OriginalCost, &job.Discount, &job.Error, &job.DeadLetter, &job.Attempts, &job.CostMicros, &job.QueueName, &job.RetryOf, &job.RetryRequestKey, &job.RetryAdminID, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.RequestKey, &job.RequestHash, &job.RequestID, &timestamps, &job.CreativeSourceStamp, &job.CostSource)
	if err != nil {
		return job, err
	}
	if err := json.Unmarshal(input, &job.Input); err != nil {
		return job, err
	}
	if len(output) > 0 {
		if err := json.Unmarshal(output, &job.Output); err != nil {
			return job, err
		}
	}
	job.CreatedAt = job.CreatedAt.UTC()
	if err := restoreScannedTimestamps(timestamps, map[string]*time.Time{"created_at": &job.CreatedAt, "started_at": job.StartedAt, "completed_at": job.CompletedAt}); err != nil {
		return job, err
	}
	if job.StartedAt != nil {
		value := job.StartedAt.UTC()
		job.StartedAt = &value
	}
	if job.CompletedAt != nil {
		value := job.CompletedAt.UTC()
		job.CompletedAt = &value
	}
	return job, nil
}

func (s *StateStore) LoadJobs(ctx context.Context, ownerID string) ([]ai.Job, error) {
	result := make([]ai.Job, 0)
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+generationJobColumns+" FROM generation_jobs WHERE owner_id=$1 AND deleted_at IS NULL ORDER BY created_at DESC,id DESC", ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			job, err := scanGenerationJob(rows)
			if err != nil {
				return err
			}
			result = append(result, job)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) LoadJobPage(ctx context.Context, ownerID string, query ai.JobQuery) (*ai.JobPage, error) {
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.PageSize <= 0 || query.PageSize > 100 {
		query.PageSize = 20
	}
	result := &ai.JobPage{Items: make([]ai.Job, 0), Page: query.Page, PageSize: query.PageSize}
	const where = `owner_id=$1 AND deleted_at IS NULL
		AND ($2='' OR $2='all' OR status=$2) AND ($3='' OR capability=$3)
		AND ($4='' OR $4='all' OR tool_key=$4) AND ($5='' OR request_key=$5) AND ($6='' OR request_id=$6)`
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		args := []any{ownerID, query.Status, query.Capability, query.Tool, query.RequestKey, query.RequestID}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM generation_jobs WHERE "+where, args...).Scan(&result.Total); err != nil {
			return err
		}
		lastPage := 1
		if result.Total > 0 {
			lastPage = (result.Total-1)/query.PageSize + 1
		}
		if result.Page > lastPage {
			result.Page = lastPage
		}
		args = append(args, query.PageSize, (result.Page-1)*query.PageSize)
		rows, err := tx.Query(ctx, "SELECT "+generationJobColumns+" FROM generation_jobs WHERE "+where+" ORDER BY created_at DESC,id DESC LIMIT $7 OFFSET $8", args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			job, err := scanGenerationJob(rows)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, job)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) LoadJob(ctx context.Context, ownerID, jobID string) (*ai.Job, error) {
	var job ai.Job
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var err error
		job, err = scanGenerationJob(tx.QueryRow(ctx, "SELECT "+generationJobColumns+" FROM generation_jobs WHERE owner_id=$1 AND id=$2 AND deleted_at IS NULL", ownerID, jobID))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("生成任务不存在")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *StateStore) LoadRequestedJob(ctx context.Context, ownerID, requestKey string) (*ai.Job, error) {
	var result *ai.Job
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		job, err := scanGenerationJob(tx.QueryRow(ctx, "SELECT "+generationJobColumns+" FROM generation_jobs WHERE owner_id=$1 AND request_key=$2", ownerID, requestKey))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		result = &job
		return nil
	})
	return result, err
}

func (s *StateStore) LoadAccount(ctx context.Context, ownerID string) (*billing.Account, error) {
	var account billing.Account
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error { return loadAccountInTx(ctx, tx, ownerID, &account) })
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func loadAccountInTx(ctx context.Context, tx pgx.Tx, ownerID string, account *billing.Account) error {
	var lots []byte
	if err := tx.QueryRow(ctx, "SELECT user_id,balance,held,lifetime_earned,lifetime_spent,expiring_soon,lots,updated_at FROM point_accounts WHERE user_id=$1", ownerID).Scan(&account.UserID, &account.Balance, &account.Held, &account.LifetimeEarned, &account.LifetimeSpent, &account.ExpiringSoon, &lots, &account.UpdatedAt); err != nil {
		return err
	}
	account.UpdatedAt = account.UpdatedAt.UTC()
	return json.Unmarshal(lots, &account.Lots)
}

func (s *StateStore) LoadAccountLedger(ctx context.Context, ownerID string) (*billing.AccountLedger, error) {
	state := &billing.AccountLedger{}
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		if err := loadAccountInTx(ctx, tx, ownerID, &state.Account); err != nil {
			return err
		}
		var err error
		state.Ledger, err = loadLedgerInTx(ctx, tx, ownerID)
		return err
	})
	return state, err
}

func (s *StateStore) LoadLedger(ctx context.Context, ownerID string) ([]billing.LedgerEntry, error) {
	result := make([]billing.LedgerEntry, 0)
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var err error
		result, err = loadLedgerInTx(ctx, tx, ownerID)
		return err
	})
	return result, err
}

func loadLedgerInTx(ctx context.Context, tx pgx.Tx, ownerID string) ([]billing.LedgerEntry, error) {
	rows, err := tx.Query(ctx, "SELECT id,user_id,type,amount,balance_after,held_after,scene,COALESCE(ref_id,''),note,expires_at,created_at,source_timestamps FROM point_ledger WHERE user_id=$1 ORDER BY ledger_order DESC NULLS LAST,created_at DESC,id DESC", ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]billing.LedgerEntry, 0)
	for rows.Next() {
		var entry billing.LedgerEntry
		var timestamps []byte
		if err := rows.Scan(&entry.ID, &entry.UserID, &entry.Type, &entry.Amount, &entry.BalanceAfter, &entry.HeldAfter, &entry.Scene, &entry.RefID, &entry.Note, &entry.ExpiresAt, &entry.CreatedAt, &timestamps); err != nil {
			return nil, err
		}
		entry.CreatedAt = entry.CreatedAt.UTC()
		if err := restoreScannedTimestamps(timestamps, map[string]*time.Time{"created_at": &entry.CreatedAt, "expires_at": entry.ExpiresAt}); err != nil {
			return nil, err
		}
		if entry.ExpiresAt != nil {
			value := entry.ExpiresAt.UTC()
			entry.ExpiresAt = &value
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}
