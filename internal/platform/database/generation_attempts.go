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
	elapsed := min(max(end.Sub(*prior.StartedAt).Milliseconds(), 0), int64(1<<31-1))
	_, err = tx.Exec(ctx, `INSERT INTO usage_records(id,job_id,owner_id,provider_id,model_id,capability,units,cost_micros,latency_ms,created_at,attempt_no,cost_source)
		VALUES ($1,$2,$3,(SELECT id FROM ai_providers WHERE id=$4),(SELECT id FROM ai_models WHERE id=$5),$6,1,$7,$8,$9,$10,$11)`,
		idgen.New("usage"), job.ID, job.OwnerID, prior.Provider, prior.Model, job.Capability, cost.Micros, elapsed, end, prior.Attempts, cost.Source)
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
