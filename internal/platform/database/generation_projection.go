package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/jackc/pgx/v5"
)

type generationProjection struct {
	editorProjection
	Providers  map[string]*ai.Provider     `json:"providers"`
	Models     map[string]*ai.ModelInfo    `json:"models"`
	Jobs       map[string]*ai.Job          `json:"jobsById"`
	Executions map[string]ai.Execution     `json:"jobExecutions"`
	Accounts   map[string]*billing.Account `json:"accounts"`
	Ledger     []*billing.LedgerEntry      `json:"ledger"`
}

func syncGenerationProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous generationProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return errors.New("generation compatibility snapshot is invalid")
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if current.Users == nil || current.Accounts == nil && current.Providers == nil && current.Models == nil && current.Jobs == nil {
		return nil
	}
	creativeSourceSchema, err := creativeGenerationSourceSchema(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.repository_projection','1',true)"); err != nil {
		return err
	}
	if err := beginPointLedgerOrderProjection(ctx, tx, current.Ledger); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Providers) {
		provider := current.Providers[id]
		if provider == nil || provider.ID != id {
			return errors.New("generation provider id is invalid")
		}
		if !initial && projectionEqual(provider, previous.Providers[id]) {
			continue
		}
		config, _ := json.Marshal(map[string]any{"keyConfigured": provider.KeyConfigured, "models": provider.Models, "circuitState": provider.CircuitState, "circuitFailures": provider.CircuitFailures, "circuitOpenedAt": provider.CircuitOpenedAt, "circuitRetryAt": provider.CircuitRetryAt})
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "ai_providers", id, map[string]any{"name": provider.Name, "kind": provider.Kind, "base_url": provider.BaseURL, "status": provider.Status, "priority": provider.Priority, "capacity": provider.Capacity, "last_checked_at": provider.LastCheckedAt})
			if err != nil {
				return err
			}
			if matches {
				var savedConfig []byte
				if err := tx.QueryRow(ctx, "SELECT config FROM ai_providers WHERE id=$1", id).Scan(&savedConfig); err != nil {
					return err
				}
				if err := validateInitialProviderConfig(savedConfig, config); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, "UPDATE ai_providers SET config=config || $2::jsonb WHERE id=$1", id, string(config)); err != nil {
					return err
				}
				continue
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ai_providers(id,name,kind,base_url,status,priority,capacity,config,last_checked_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9) ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,kind=EXCLUDED.kind,base_url=EXCLUDED.base_url,status=EXCLUDED.status,priority=EXCLUDED.priority,capacity=EXCLUDED.capacity,config=ai_providers.config || EXCLUDED.config,last_checked_at=EXCLUDED.last_checked_at`,
			id, provider.Name, provider.Kind, provider.BaseURL, provider.Status, provider.Priority, provider.Capacity, string(config), provider.LastCheckedAt); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Models) {
		model := current.Models[id]
		if model == nil || model.ID != id || current.Providers[model.ProviderID] == nil {
			return errors.New("generation model provider is missing")
		}
		if !initial && projectionEqual(model, previous.Models[id]) {
			continue
		}
		capabilities, _ := json.Marshal(model.Capabilities)
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "ai_models", id, map[string]any{"provider_id": model.ProviderID, "name": model.Name, "capabilities": model.Capabilities, "unit_cost_micros": model.UpstreamCostMicros, "weight": model.Weight, "enabled": model.Enabled})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ai_models(id,provider_id,name,capabilities,unit_cost_micros,weight,enabled) VALUES($1,$2,$3,$4::jsonb,$5,$6,$7)
			ON CONFLICT(id) DO UPDATE SET provider_id=EXCLUDED.provider_id,name=EXCLUDED.name,capabilities=EXCLUDED.capabilities,unit_cost_micros=EXCLUDED.unit_cost_micros,weight=EXCLUDED.weight,enabled=EXCLUDED.enabled`, id, model.ProviderID, model.Name, string(capabilities), model.UpstreamCostMicros, model.Weight, model.Enabled); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Accounts) {
		account := current.Accounts[id]
		if account == nil || account.UserID != id || current.Users[id] == nil {
			return errors.New("point account owner is invalid")
		}
		if !initial && projectionEqual(account, previous.Accounts[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, id, current.Users[id].OrganizationID); err != nil {
			return err
		}
		lots, err := json.Marshal(account.Lots)
		if err != nil {
			return err
		}
		lotsValue := account.Lots
		if lotsValue == nil {
			lotsValue = []billing.PointLot{}
			lots, err = json.Marshal(lotsValue)
			if err != nil {
				return err
			}
		}
		if initial {
			matches, err := existingProjectionRowByKey(ctx, tx, "point_accounts", "user_id", id, map[string]any{"balance": account.Balance, "held": account.Held, "lifetime_earned": account.LifetimeEarned, "lifetime_spent": account.LifetimeSpent, "expiring_soon": account.ExpiringSoon, "lots": lotsValue, "updated_at": account.UpdatedAt})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO point_accounts(user_id,balance,held,lifetime_earned,lifetime_spent,expiring_soon,lots,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8) ON CONFLICT(user_id) DO UPDATE SET balance=EXCLUDED.balance,held=EXCLUDED.held,lifetime_earned=EXCLUDED.lifetime_earned,lifetime_spent=EXCLUDED.lifetime_spent,expiring_soon=EXCLUDED.expiring_soon,lots=EXCLUDED.lots,updated_at=EXCLUDED.updated_at`,
			id, account.Balance, account.Held, account.LifetimeEarned, account.LifetimeSpent, account.ExpiringSoon, string(lots), account.UpdatedAt); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	nextIDs := map[string]bool{}
	for _, entry := range current.Ledger {
		if entry != nil {
			nextIDs[entry.ID] = true
		}
	}
	for _, entry := range previous.Ledger {
		if entry == nil {
			return errors.New("previous point ledger is invalid")
		}
		if !nextIDs[entry.ID] {
			return errors.New("point ledger is append-only; a previous entry cannot be removed")
		}
	}
	for index, entry := range current.Ledger {
		if entry == nil || entry.ID == "" || seen[entry.ID] || current.Users[entry.UserID] == nil {
			return errors.New("point ledger has invalid id or owner")
		}
		seen[entry.ID] = true
		if err := setOwnerContext(ctx, tx, entry.UserID, current.Users[entry.UserID].OrganizationID); err != nil {
			return err
		}
		matches, err := existingProjectionRow(ctx, tx, "point_ledger", entry.ID, map[string]any{
			"user_id": entry.UserID, "type": entry.Type, "amount": entry.Amount, "balance_after": entry.BalanceAfter, "held_after": entry.HeldAfter,
			"scene": entry.Scene, "ref_id": nullableValue(entry.RefID), "note": entry.Note, "expires_at": entry.ExpiresAt, "created_at": entry.CreatedAt,
		})
		if err != nil {
			return err
		}
		if matches {
			var order *int64
			if err := tx.QueryRow(ctx, "SELECT ledger_order FROM point_ledger WHERE id=$1", entry.ID).Scan(&order); err != nil {
				return err
			}
			if order != nil && *order != int64(index+1) {
				return errors.New("immutable point ledger order differs from compatibility snapshot")
			}
			if order == nil {
				if _, err := tx.Exec(ctx, "UPDATE point_ledger SET ledger_order=$2 WHERE id=$1", entry.ID, index+1); err != nil {
					return err
				}
			}
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO point_ledger(id,user_id,type,amount,balance_after,held_after,scene,ref_id,note,expires_at,created_at,ledger_order)
			VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10,$11,$12)`, entry.ID, entry.UserID, entry.Type, entry.Amount, entry.BalanceAfter, entry.HeldAfter, entry.Scene, entry.RefID, entry.Note, entry.ExpiresAt, entry.CreatedAt, index+1); err != nil {
			return fmt.Errorf("append point ledger: %w", err)
		}
	}
	if err := finishPointLedgerOrderProjection(ctx, tx, current.Ledger); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Jobs) {
		job := current.Jobs[id]
		execution := current.Executions[id]
		if job == nil || job.ID != id || current.Users[job.OwnerID] == nil {
			return errors.New("generation job ownership is invalid")
		}
		if execution.Key != "" && (len(execution.Key) != 64 || strings.Trim(execution.Key, "0123456789abcdef") != "" || execution.Attempt != job.Attempts) || execution.Key == "" && execution.Attempt != 0 {
			return errors.New("generation execution does not match the saved attempt")
		}
		if !initial && previous.Jobs[id] != nil {
			if err := ai.ValidateTransition(*previous.Jobs[id], *job); err != nil {
				return err
			}
			priorExecution := previous.Executions[id]
			if priorExecution.Key != "" && (execution.Key == "" || execution.Attempt < priorExecution.Attempt || execution.Attempt == priorExecution.Attempt && execution.Key != priorExecution.Key) {
				return errors.New("a saved generation execution cannot be forgotten or replaced within the same attempt")
			}
		}
		// 来源锁定也受任务归属策略约束，不能沿用上一笔账目或任务的用户。
		if err := setOwnerContext(ctx, tx, job.OwnerID, current.Users[job.OwnerID].OrganizationID); err != nil {
			return err
		}
		savedCreativeSource, err := prepareCreativeGenerationSource(ctx, tx, job, initial, creativeSourceSchema)
		if err != nil {
			return err
		}
		if !initial && projectionEqual(job, previous.Jobs[id]) && execution == previous.Executions[id] {
			continue
		}
		input, err := json.Marshal(job.Input)
		if err != nil {
			return err
		}
		output, err := json.Marshal(job.Output)
		if err != nil {
			return err
		}
		var workID, providerID, modelID any
		if current.Works[job.WorkID] != nil {
			workID = job.WorkID
		}
		if current.Providers[job.Provider] != nil {
			providerID = job.Provider
		}
		if current.Models[job.Model] != nil {
			modelID = job.Model
		}
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "generation_jobs", id, map[string]any{
				"owner_id": job.OwnerID, "work_id": workID, "capability": job.Capability, "tool_key": jobToolForProjection(job),
				"provider_id": providerID, "model_id": modelID, "status": job.Status, "progress": job.Progress, "stage": job.Stage,
				"input": job.Input, "output": job.Output, "cost_points": job.Cost, "original_cost_points": job.OriginalCost,
				"upstream_cost_micros": job.CostMicros, "error": job.Error, "attempts": job.Attempts, "queue_name": job.QueueName,
				"retry_of": job.RetryOf, "retry_request_key": job.RetryRequestKey, "retry_admin_id": job.RetryAdminID,
				"created_at": job.CreatedAt, "started_at": job.StartedAt, "completed_at": job.CompletedAt,
			})
			if err != nil {
				return err
			}
			if matches {
				var existingRequest, existingHash, businessWork, savedProvider, savedModel string
				var existingExecution string
				var savedRequestID string
				var existingAttempt int
				var savedDiscount int
				var savedDeadLetter bool
				var deleted bool
				if err := tx.QueryRow(ctx, "SELECT request_key,request_hash,business_work_id,provider_key,model_key,deleted_at IS NOT NULL,execution_key,execution_attempt,discount_percent,dead_letter FROM generation_jobs WHERE id=$1", id).Scan(&existingRequest, &existingHash, &businessWork, &savedProvider, &savedModel, &deleted, &existingExecution, &existingAttempt, &savedDiscount, &savedDeadLetter); err != nil {
					return err
				}
				metadataPresent := existingRequest != "" || businessWork != "" || savedProvider != "" || savedModel != "" || existingExecution != ""
				if err := tx.QueryRow(ctx, "SELECT request_id FROM generation_jobs WHERE id=$1", id).Scan(&savedRequestID); err != nil {
					return err
				}
				if savedRequestID != "" && savedRequestID != job.RequestID {
					return errors.New("initial generation request trace differs from saved SQL data")
				}
				if deleted || existingRequest != "" && existingRequest != job.RequestKey || existingHash != "" && existingHash != job.RequestHash || businessWork != "" && businessWork != job.WorkID || savedProvider != "" && savedProvider != job.Provider || savedModel != "" && savedModel != job.Model || existingExecution != "" && existingExecution != execution.Key || existingAttempt != 0 && existingAttempt != execution.Attempt || (metadataPresent || savedDiscount != 100) && savedDiscount != job.Discount || (metadataPresent || savedDeadLetter) && savedDeadLetter != job.DeadLetter {
					return errors.New("initial generation metadata differs from saved SQL history")
				}
				if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET business_work_id=$2,provider_key=$3,model_key=$4,discount_percent=$5,dead_letter=$6 WHERE id=$1", id, job.WorkID, job.Provider, job.Model, job.Discount, job.DeadLetter); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET request_key=$2,request_hash=$3 WHERE id=$1", id, job.RequestKey, job.RequestHash); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET execution_key=$2,execution_attempt=$3 WHERE id=$1", id, execution.Key, execution.Attempt); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET request_id=$2 WHERE id=$1", id, job.RequestID); err != nil {
					return err
				}
				if err := writeCreativeGenerationSource(ctx, tx, job, savedCreativeSource, creativeSourceSchema); err != nil {
					return err
				}
				continue
			}
		}
		command, err := tx.Exec(ctx, `INSERT INTO generation_jobs(id,owner_id,work_id,business_work_id,capability,tool_key,provider_id,model_id,status,progress,stage,input,output,cost_points,original_cost_points,discount_percent,upstream_cost_micros,error,dead_letter,attempts,queue_name,idempotency_key,retry_of,retry_request_key,retry_admin_id,created_at,started_at,completed_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb,$13::jsonb,$14,$15,$16,$17,$18,$19,$20,$21,$1,$22,$23,$24,$25,$26,$27)
			ON CONFLICT(id) DO UPDATE SET work_id=EXCLUDED.work_id,business_work_id=EXCLUDED.business_work_id,provider_id=EXCLUDED.provider_id,model_id=EXCLUDED.model_id,status=EXCLUDED.status,progress=EXCLUDED.progress,stage=EXCLUDED.stage,input=EXCLUDED.input,output=EXCLUDED.output,cost_points=EXCLUDED.cost_points,original_cost_points=EXCLUDED.original_cost_points,discount_percent=EXCLUDED.discount_percent,upstream_cost_micros=EXCLUDED.upstream_cost_micros,error=EXCLUDED.error,dead_letter=EXCLUDED.dead_letter,attempts=EXCLUDED.attempts,started_at=EXCLUDED.started_at,completed_at=EXCLUDED.completed_at WHERE generation_jobs.owner_id=EXCLUDED.owner_id AND generation_jobs.deleted_at IS NULL`,
			id, job.OwnerID, workID, job.WorkID, job.Capability, jobToolForProjection(job), providerID, modelID, job.Status, job.Progress, job.Stage, string(input), string(output), job.Cost, job.OriginalCost, job.Discount, job.CostMicros, job.Error, job.DeadLetter, job.Attempts, job.QueueName, job.RetryOf, job.RetryRequestKey, job.RetryAdminID, job.CreatedAt, job.StartedAt, job.CompletedAt)
		if err != nil {
			return fmt.Errorf("save generation job: %w", err)
		}
		if command.RowsAffected() != 1 {
			return errors.New("generation job ownership changed or was deleted")
		}
		if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET provider_key=$2,model_key=$3 WHERE id=$1", id, job.Provider, job.Model); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET request_key=$2,request_hash=$3 WHERE id=$1", id, job.RequestKey, job.RequestHash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET execution_key=$2,execution_attempt=$3 WHERE id=$1", id, execution.Key, execution.Attempt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET request_id=$2 WHERE id=$1", id, job.RequestID); err != nil {
			return err
		}
		if err := writeCreativeGenerationSource(ctx, tx, job, savedCreativeSource, creativeSourceSchema); err != nil {
			return err
		}
		// 任务中心也能取消审核，通用生成尝试记录会跳过这类内部任务。
		if prior := previous.Jobs[id]; prior != nil && job.Input["systemKind"] == "publication_moderation" && job.Status == ai.JobCanceled && job.CompletedAt != nil {
			if err := finishPublicationModerationAttempt(ctx, tx, *prior, ai.JobCanceled, "任务已取消", *job.CompletedAt); err != nil {
				return err
			}
		}
		if err := syncGenerationAttempt(ctx, tx, previous.Jobs[id], job, execution, providerID); err != nil {
			return fmt.Errorf("record generation attempt: %w", err)
		}
	}
	for id := range current.Executions {
		if current.Jobs[id] == nil {
			return errors.New("generation execution references a missing job")
		}
	}
	for _, id := range sortedIDs(previous.Jobs) {
		if current.Jobs[id] != nil {
			continue
		}
		job := previous.Jobs[id]
		if job == nil {
			return errors.New("previous generation job is invalid")
		}
		if err := setOwnerContext(ctx, tx, job.OwnerID, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE generation_jobs SET deleted_at=now() WHERE id=$1 AND owner_id=$2", id, job.OwnerID); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE application_state SET generation_projection_version=1 WHERE id=$1", applicationStateID)
	return err
}

func validateInitialProviderConfig(saved, desired []byte) error {
	var existing, candidate map[string]any
	if err := json.Unmarshal(saved, &existing); err != nil {
		return err
	}
	if err := json.Unmarshal(desired, &candidate); err != nil {
		return err
	}
	for key, value := range candidate {
		if prior, present := existing[key]; present && !projectionEqual(prior, value) {
			return errors.New("initial generation provider config differs from saved SQL data")
		}
	}
	return nil
}

func jobToolForProjection(job *ai.Job) string {
	parameters, _ := job.Input["parameters"].(map[string]any)
	value, _ := parameters["tool"].(string)
	return value
}
