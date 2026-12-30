package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ community.PublicationModerationRepository = (*StateStore)(nil)

func enqueuePublicationModeration(ctx context.Context, tx pgx.Tx, actor identity.Actor, prepared *community.PreparedPublication, now time.Time) (*ai.Job, error) {
	job := &ai.Job{ID: idgen.New("job"), OwnerID: prepared.Publication.AuthorID, WorkID: prepared.Publication.WorkID, Capability: ai.CapModeration, Provider: "content-moderation", Model: "content-review", Status: ai.JobQueued, Stage: "等待发布内容审核", QueueName: "ai", Discount: 100, CreatedAt: now, RequestID: actor.RequestID}
	job.RequestKey = "publication-" + prepared.Publication.ID
	job.Input = map[string]any{"systemKind": "publication_moderation", "prompt": prepared.Text, "parameters": map[string]any{"publicationId": prepared.Publication.ID, "reviewId": prepared.Review.ID}, "provider": job.Provider, "model": job.Model}
	digest, err := publicationCommandDigest(job.Input)
	if err != nil {
		return nil, err
	}
	job.RequestHash = digest
	input, err := json.Marshal(job.Input)
	if err != nil {
		return nil, err
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": now}))
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO generation_jobs(id,owner_id,work_id,business_work_id,capability,provider_key,model_key,status,progress,stage,input,output,cost_points,original_cost_points,discount_percent,attempts,queue_name,idempotency_key,request_key,request_hash,request_id,created_at,source_timestamps) VALUES($1,$2,$3,$3,'moderation',$4,$5,'queued',0,$6,$7::jsonb,'null'::jsonb,0,0,100,0,'ai',$1,$8,$9,$10,$11,$12::jsonb)`, job.ID, job.OwnerID, job.WorkID, job.Provider, job.Model, job.Stage, string(input), job.RequestKey, job.RequestHash, job.RequestID, now, string(times)); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(map[string]string{"jobId": job.ID, "requestId": job.RequestID})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO async_worker_tasks(id,kind,payload,status,available_at) VALUES($1,'ai_job',$2::jsonb,'queued',$3)`, job.ID, string(payload), now); err != nil {
		return nil, err
	}
	return job, nil
}

func writePublicationModerationJob(ctx context.Context, tx pgx.Tx, job ai.Job, execution ai.Execution) error {
	output, err := json.Marshal(job.Output)
	if err != nil {
		return err
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": job.CreatedAt, "started_at": job.StartedAt, "completed_at": job.CompletedAt}))
	if err != nil {
		return err
	}
	command, err := tx.Exec(ctx, `UPDATE generation_jobs SET status=$2,progress=$3,stage=$4,attempts=$5,error=$6,dead_letter=$7,
		output=$8::jsonb,started_at=$9,completed_at=$10,source_timestamps=$11::jsonb,execution_key=$12,execution_attempt=$13
		WHERE id=$1 AND owner_id=$14 AND deleted_at IS NULL`, job.ID, job.Status, job.Progress, job.Stage, job.Attempts,
		job.Error, job.DeadLetter, string(output), job.StartedAt, job.CompletedAt, string(times), execution.Key, execution.Attempt, job.OwnerID)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("publication moderation job update missed its source row")
	}
	return nil
}

func finishPublicationModerationAttempt(ctx context.Context, tx pgx.Tx, prior ai.Job, status, reason string, now time.Time) error {
	if prior.Attempts == 0 {
		return nil
	}
	// 旧版本接管时可能只登记了新尝试。重排后的任务没有活跃尝试，运行中的任务只有最后一次仍有效。
	lastStale := prior.Attempts
	if prior.Status == ai.JobRunning {
		lastStale--
	}
	if lastStale > 0 {
		if _, err := tx.Exec(ctx, `UPDATE job_attempts SET status='failed',error='执行租约到期，由新尝试接管',
			completed_at=GREATEST(started_at,COALESCE($3::timestamptz,$4::timestamptz))
			WHERE job_id=$1 AND attempt_no<=$2 AND status='running'`, prior.ID, lastStale, prior.StartedAt, now); err != nil {
			return err
		}
	}
	if prior.Status != ai.JobRunning {
		return nil
	}
	command, err := tx.Exec(ctx, `UPDATE job_attempts SET status=$3,error=$4,completed_at=GREATEST(started_at,$5::timestamptz)
		WHERE job_id=$1 AND attempt_no=$2 AND status='running'`, prior.ID, prior.Attempts, status, reason, now)
	if err != nil || command.RowsAffected() == 1 {
		return err
	}
	// 旧任务可能只有原始开始时间和次数。缺失的尝试只能由该任务的持久化凭据补齐。
	if prior.StartedAt == nil {
		return errors.New("publication moderation attempt has no start evidence")
	}
	command, err = tx.Exec(ctx, `INSERT INTO job_attempts(id,job_id,attempt_no,status,error,started_at,completed_at)
		VALUES($1,$2,$3,$4,$5,$6,GREATEST($6::timestamptz,$7::timestamptz)) ON CONFLICT(job_id,attempt_no) DO NOTHING`,
		idgen.New("attempt"), prior.ID, prior.Attempts, status, reason, *prior.StartedAt, now)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("publication moderation attempt already ended")
	}
	return nil
}

func cancelPublicationModerationJob(ctx context.Context, tx pgx.Tx, review admin.ReviewItem, now time.Time) (*ai.Job, error) {
	jobID := review.MachineTaskID
	job, err := scanGenerationJob(tx.QueryRow(ctx, `SELECT `+generationJobColumns+` FROM generation_jobs WHERE id=$1 AND capability='moderation' AND work_id=$2 AND business_work_id=$2 AND cost_points=0
 AND input->>'systemKind'='publication_moderation' AND input->'parameters'->>'publicationId'=$3
 AND input->'parameters'->>'reviewId'=$4 FOR UPDATE`, jobID, review.WorkID, review.PublicationID, review.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ai.IsTerminal(job.Status) {
		return nil, nil
	}
	var execution ai.Execution
	if err := tx.QueryRow(ctx, `SELECT execution_key,execution_attempt FROM generation_jobs WHERE id=$1`, jobID).Scan(&execution.Key, &execution.Attempt); err != nil {
		return nil, err
	}
	if err := finishPublicationModerationAttempt(ctx, tx, job, ai.JobCanceled, "发布已撤回或被替代", now); err != nil {
		return nil, err
	}
	job.Status, job.Stage, job.Error, job.Progress, job.CompletedAt = ai.JobCanceled, "发布已撤回或被替代", "发布已撤回或被替代", 100, &now
	if err := writePublicationModerationJob(ctx, tx, job, execution); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE async_worker_tasks SET status='canceled',updated_at=clock_timestamp() WHERE id=$1 AND status='queued'`, jobID); err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *StateStore) StartPublicationModeration(ctx context.Context, jobID string) (*community.PublicationModerationPlan, error) {
	var plan *community.PublicationModerationPlan
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		current, err := lockPublicationModerationPlan(ctx, tx, jobID)
		if err != nil {
			return nil, err
		}
		plan = current
		job := plan.Job
		if ai.IsTerminal(job.Status) {
			return nil, nil
		}
		target, err := loadPublicationModerationTarget(ctx, tx, plan)
		if err != nil {
			return nil, err
		}
		review, now := target.review, target.now
		if reason := target.cancelReason; reason != "" {
			if err := finishPublicationModerationAttempt(ctx, tx, job, ai.JobCanceled, reason, now); err != nil {
				return nil, err
			}
			job.Status, job.Progress, job.Stage, job.Error, job.CompletedAt = ai.JobCanceled, 100, "发布审核已取消", reason, &now
			review.MachineStatus = ai.JobCanceled
			if err := writePublicationModerationJob(ctx, tx, job, target.execution); err != nil {
				return nil, err
			}
			if err := writePublicationReview(ctx, tx, *review); err != nil {
				return nil, err
			}
			plan.Job = job
			return moderationCompatibilityPatches(ctx, tx, job, target.execution, *review)
		}
		candidate, next, started, err := ai.PrepareExecution(job, target.execution, plan.ExecutionKey, true, now)
		if err != nil {
			return nil, err
		}
		if !started {
			return nil, apperr.Conflict("发布审核任务正在执行，请查询当前进度")
		}
		if err := finishPublicationModerationAttempt(ctx, tx, job, ai.JobFailed, "执行租约到期，由新尝试接管", now); err != nil {
			return nil, err
		}
		candidate.Stage = "审核冻结的发布内容"
		review.MachineStatus = ai.JobRunning
		if err := writePublicationModerationJob(ctx, tx, candidate, next); err != nil {
			return nil, err
		}
		if err := writePublicationReview(ctx, tx, *review); err != nil {
			return nil, err
		}
		command, err := tx.Exec(ctx, `INSERT INTO job_attempts(id,job_id,attempt_no,status,started_at) VALUES($1,$2,$3,'running',$4)`, idgen.New("attempt"), jobID, candidate.Attempts, now)
		if err != nil {
			return nil, err
		}
		if command.RowsAffected() != 1 {
			return nil, errors.New("publication moderation attempt was not recorded")
		}
		plan.Job, plan.Attempt = candidate, candidate.Attempts
		return moderationCompatibilityPatches(ctx, tx, candidate, next, *review)
	})
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func moderationCompatibilityPatches(ctx context.Context, tx pgx.Tx, job ai.Job, execution ai.Execution, review admin.ReviewItem) ([]compatibilityPatch, error) {
	key, err := publicationCompatibilityKey(ctx, tx, "reviews", review.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		key = review.ID
	} else if err != nil {
		return nil, err
	}
	return []compatibilityPatch{{Path: []string{"jobsById", job.ID}, Value: job, CreateParent: true}, {Path: []string{"jobExecutions", job.ID}, Value: execution, CreateParent: true}, {Path: []string{"reviews", key}, Value: review, CreateParent: true}}, nil
}

func newestPublicationID(values []editor.Publication) string {
	var latest *editor.Publication
	for i := range values {
		value := &values[i]
		if latest == nil || value.CreatedAt.After(latest.CreatedAt) || value.CreatedAt.Equal(latest.CreatedAt) && value.ID > latest.ID {
			latest = value
		}
	}
	if latest == nil {
		return ""
	}
	return latest.ID
}

func (s *StateStore) FinishPublicationModeration(ctx context.Context, plan community.PublicationModerationPlan, decision *ai.ModerationResult, failure string, exhausted bool) (*ai.Job, error) {
	var result *ai.Job
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		current, err := lockPublicationModerationPlan(ctx, tx, plan.Job.ID)
		if err != nil {
			return nil, err
		}
		job := current.Job
		if current.ExecutionKey != plan.ExecutionKey || current.Attempt != plan.Attempt || plan.Job.Attempts != plan.Attempt ||
			job.OwnerID != plan.Job.OwnerID || job.WorkID != plan.Job.WorkID || job.RequestHash != plan.Job.RequestHash ||
			current.ReviewID != plan.ReviewID || current.PublicationID != plan.PublicationID || current.Text != plan.Text {
			return nil, apperr.Conflict("发布审核执行与原任务不一致，不能保存旧结果")
		}
		if ai.IsTerminal(job.Status) {
			result = &job
			return nil, nil
		}
		target, err := loadPublicationModerationTarget(ctx, tx, current)
		if err != nil {
			return nil, err
		}
		execution := target.execution
		expected := ai.Execution{Key: plan.ExecutionKey, Attempt: plan.Attempt}
		if !ai.ExecutionMatches(job, execution, expected) {
			return nil, apperr.Conflict("发布审核执行已失效，不能保存旧结果")
		}
		review, publication := target.review, target.publication
		user, work, now := target.user, target.work, target.now
		patches := []compatibilityPatch{}
		if reason := target.cancelReason; reason != "" {
			job.Status, job.Stage, job.Error, job.Progress, job.CompletedAt = ai.JobCanceled, "发布审核已取消", reason, 100, &now
			review.MachineStatus = ai.JobCanceled
		} else if failure != "" || decision == nil {
			if failure == "" {
				failure = "自动内容审核未返回有效结果"
			}
			job, err = ai.PrepareExecutionFailure(job, execution, expected, failure, !exhausted && job.Attempts < 3, job.Provider, job.Model, now)
			if err != nil {
				return nil, err
			}
			review.MachineStatus = job.Status
		} else {
			risk := ai.NormalizeModerationRisk(decision.Risk)
			if risk == "" {
				return nil, apperr.BadRequest("自动内容审核风险值无效")
			}
			if ai.ModerationRiskRank(risk) > ai.ModerationRiskRank(review.Risk) {
				review.Risk = risk
			}
			blocked := risk == "blocked" || (user.Minor || user.KidMode) && ai.ModerationRiskRank(risk) >= 2
			output := map[string]any{"publicationId": publication.ID, "risk": risk, "result": "review"}
			if blocked {
				output["result"] = "blocked"
			}
			job, err = ai.PrepareExecutionSuccess(job, execution, expected, output, 0, now)
			if err != nil {
				return nil, err
			}
			review.MachineStatus = ai.JobSucceeded
			if blocked {
				reason := strings.TrimSpace(decision.Reason)
				if reason == "" {
					reason = "自动内容审核未通过"
				}
				review.Status, review.Reason, review.ReviewedAt, review.ReviewerName = "rejected", reason, &now, "自动内容审核"
				publication.Status, publication.ReviewNote = content.StatusRejected, reason
				if err := setPublicationStatus(ctx, tx, publication.ID, publication.Status, reason, publication.PublishedAt); err != nil {
					return nil, err
				}
				if err := markWorkPublicationState(ctx, tx, &work, content.StatusRejected, work.PublishedAt, now); err != nil {
					return nil, err
				}
				notification, err := publicationNotification(ctx, tx, user.ID, "作品自动审核未通过", reason, "/works", now)
				if err != nil {
					return nil, err
				}
				patches = append(patches, notification, compatibilityPatch{Path: []string{"publications", publication.ID}, Value: publication, CreateParent: true}, compatibilityPatch{Path: []string{"works", work.ID}, Value: work})
			}
		}
		if err := writePublicationModerationJob(ctx, tx, job, execution); err != nil {
			return nil, err
		}
		if err := writePublicationReview(ctx, tx, *review); err != nil {
			return nil, err
		}
		attemptStatus := job.Status
		if attemptStatus == ai.JobQueued {
			attemptStatus = ai.JobFailed
		}
		if err := finishPublicationModerationAttempt(ctx, tx, current.Job, attemptStatus, job.Error, now); err != nil {
			return nil, err
		}
		base, err := moderationCompatibilityPatches(ctx, tx, job, execution, *review)
		if err != nil {
			return nil, err
		}
		result = &job
		return append(patches, base...), nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
