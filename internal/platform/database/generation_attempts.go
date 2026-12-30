package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

// 与任务、账本和租约提交同一事务。重试切换路由之前先结束原尝试，接管时不得计入迟到结果。
func syncGenerationAttempt(ctx context.Context, tx pgx.Tx, prior, job *ai.Job, execution ai.Execution, providerID any) error {
	if job.Input["systemKind"] == "publication_moderation" {
		return nil
	}
	if job.CostSource != "" && (prior == nil || prior.CostSource != job.CostSource) {
		if _, err := tx.Exec(ctx, `UPDATE generation_jobs SET cost_source=$2 WHERE id=$1`, job.ID, job.CostSource); err != nil {
			return err
		}
	}
	if prior != nil && prior.Status == ai.JobRunning && prior.Attempts > 0 && prior.StartedAt != nil && (job.Status != ai.JobRunning || job.Attempts != prior.Attempts) {
		if err := completeGenerationAttempt(ctx, tx, prior, job, execution); err != nil {
			return err
		}
	}
	if job.Status != ai.JobRunning || job.Attempts < 1 || job.StartedAt == nil || prior != nil && prior.Attempts == job.Attempts {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO job_attempts(id,job_id,attempt_no,provider_id,provider_key,model_key,status,started_at,timeout_seconds)
		VALUES ($1,$2,$3,$4,$5,$6,'running',$7,$8)`, idgen.New("attempt"), job.ID, job.Attempts, providerID, job.Provider, job.Model, job.StartedAt, int(ai.GenerationTimeout(job.Capability)/time.Second))
	return err
}

func completeGenerationAttempt(ctx context.Context, tx pgx.Tx, prior, job *ai.Job, execution ai.Execution) error {
	status, reason, completed := job.Status, job.Error, job.CompletedAt
	cost := execution.Cost
	switch job.Status {
	case ai.JobRunning:
		status, reason, completed = ai.JobFailed, "执行租约到期，由新尝试接管", job.StartedAt
		cost = ai.AttemptCost{}
	case ai.JobQueued:
		status = ai.JobFailed
	case ai.JobCanceled:
		reason = "任务已取消"
	}
	if job.CostMicros-prior.CostMicros != cost.Micros {
		return errors.New("generation cost does not match the completed attempt")
	}
	var end time.Time
	err := tx.QueryRow(ctx, `UPDATE job_attempts SET status=$3,error=$4,
		completed_at=GREATEST(started_at,COALESCE($5,clock_timestamp())),cost_micros=$6,cost_source=$7,timed_out=$8
		WHERE job_id=$1 AND attempt_no=$2 AND status='running' RETURNING completed_at`,
		job.ID, prior.Attempts, status, reason, completed, cost.Micros, cost.Source, execution.TimedOut).Scan(&end)
	if err != nil {
		return err
	}
	if cost.Source != ai.CostReported && cost.Source != ai.CostEstimated {
		return nil
	}
	return insertGenerationUsage(ctx, tx, prior, *prior.StartedAt, end, cost)
}

func insertGenerationUsage(ctx context.Context, tx pgx.Tx, job *ai.Job, start, end time.Time, cost ai.AttemptCost) error {
	elapsed := min(max(end.Sub(start).Milliseconds(), 0), int64(1<<31-1))
	inserted, err := tx.Exec(ctx, `INSERT INTO usage_records(id,job_id,owner_id,provider_id,model_id,capability,units,cost_micros,latency_ms,created_at,attempt_no,cost_source)
		VALUES ($1,$2,$3,(SELECT id FROM ai_providers WHERE id=$4),(SELECT id FROM ai_models WHERE id=$5),$6,1,$7,$8,$9,$10,$11)`,
		idgen.New("usage"), job.ID, job.OwnerID, job.Provider, job.Model, job.Capability, cost.Micros, elapsed, end, job.Attempts, cost.Source)
	if err == nil && inserted.RowsAffected() != 1 {
		return errors.New("generation usage record was not inserted")
	}
	return err
}

var (
	ErrGenerationUsageConflict  = errors.New("generation usage receipt conflicts with the original attempt")
	ErrCanceledUsageUnconfirmed = errors.New("generation canceled but provider usage could not be confirmed")
)

// RecordCanceledGenerationUsage 只补记已取消尝试的供应商回执，不修改终态任务、尝试或积分账本。
func (s *StateStore) RecordCanceledGenerationUsage(ctx context.Context, started *ai.Job, execution ai.Execution) error {
	lease, ok := ctx.Value(workerLeaseKey{}).(workerLeaseContext)
	key, _ := WorkerExecutionKey(ctx)
	if !ok || lease.token == "" || started == nil || started.Status != ai.JobRunning || started.StartedAt == nil ||
		lease.jobID != started.ID || execution.Key != key || started.Provider == "" || started.Model == "" ||
		execution.Attempt <= 0 || execution.Attempt != started.Attempts {
		return ErrWorkerLeaseLost
	}
	if execution.Cost.Source != ai.CostReported || execution.Cost.Micros < 0 {
		return ErrGenerationUsageConflict
	}
	canceled := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// 原租约行串行化并发重放、完成及重排。等待锁后再读取本次尝试和已有用量。
		if err := lockWorkerMutationLease(ctx, tx); err != nil {
			return err
		}
		if err := setOwnerContext(ctx, tx, started.OwnerID, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return err
		}
		var start, end time.Time
		var exists, matches bool
		err := tx.QueryRow(ctx, `
			SELECT a.started_at, a.completed_at, u.id IS NOT NULL,
				COALESCE(u.owner_id=j.owner_id AND u.capability=j.capability AND u.units=1
					AND u.provider_id IS NOT DISTINCT FROM j.provider_id AND u.model_id IS NOT DISTINCT FROM j.model_id
					AND u.cost_source='reported' AND u.cost_micros=$8, false)
			FROM generation_jobs j
			JOIN async_worker_tasks t ON t.id=j.id AND t.kind='ai_job'
			JOIN job_attempts a ON a.job_id=j.id AND a.attempt_no=j.attempts
			LEFT JOIN usage_records u ON u.job_id=a.job_id AND u.attempt_no=a.attempt_no
			WHERE j.id=$1 AND j.owner_id=$2 AND j.execution_key=$3 AND j.execution_attempt=$4 AND j.attempts=$4
			  AND j.status='canceled' AND j.deleted_at IS NULL AND j.completed_at IS NOT NULL
			  AND j.started_at=$9 AND j.request_hash=$10 AND COALESCE(to_jsonb(j)->>'creative_source_stamp','')=$11
			  AND j.capability=$5 AND j.capability NOT IN ('export','moderation')
			  AND j.input->>'systemKind' IS DISTINCT FROM 'publication_moderation'
			  AND j.provider_key=$6 AND j.model_key=$7 AND a.provider_key=$6 AND a.model_key=$7
			  AND t.payload #>> '{_workerLease,provider}'=$6 AND t.payload #>> '{_workerLease,phase}'='returned'
			  AND a.status='canceled' AND a.started_at=j.started_at AND a.completed_at IS NOT NULL
			  AND a.cost_source='' AND a.cost_micros=0
			FOR SHARE OF j,a`, started.ID, started.OwnerID, key, execution.Attempt, started.Capability,
			started.Provider, started.Model, execution.Cost.Micros, started.StartedAt, started.RequestHash,
			started.CreativeSourceStamp).Scan(&start, &end, &exists, &matches)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrWorkerLeaseLost
		}
		if err != nil {
			return err
		}
		canceled = true
		if exists && !matches {
			return ErrGenerationUsageConflict
		}
		if !exists {
			if err := insertGenerationUsage(ctx, tx, started, start, end, execution.Cost); err != nil {
				return err
			}
		}
		return lockWorkerMutationLease(ctx, tx)
	})
	// 只有已读到原执行的取消终态，Worker 才可在回执写入失败时单独确认队列取消。
	if err != nil && canceled && !errors.Is(err, ErrWorkerLeaseLost) {
		return errors.Join(ErrCanceledUsageUnconfirmed, err)
	}
	return err
}

func loadJobAttempts(ctx context.Context, tx pgx.Tx, jobID string) ([]ai.JobAttempt, error) {
	rows, err := tx.Query(ctx, `SELECT attempt_no,provider_key,model_key,status,error,started_at,completed_at,timeout_seconds,timed_out,cost_micros,cost_source
		FROM job_attempts WHERE job_id=$1 ORDER BY attempt_no`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []ai.JobAttempt
	for rows.Next() {
		var item ai.JobAttempt
		if err := rows.Scan(&item.Attempt, &item.Provider, &item.Model, &item.Status, &item.Error, &item.StartedAt, &item.CompletedAt, &item.TimeoutSeconds, &item.TimedOut, &item.CostMicros, &item.CostSource); err != nil {
			return nil, err
		}
		results = append(results, item)
	}
	return results, rows.Err()
}
