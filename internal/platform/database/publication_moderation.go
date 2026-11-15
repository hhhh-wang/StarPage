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
	_, err = tx.Exec(ctx, `UPDATE generation_jobs SET status=$2,progress=$3,stage=$4,attempts=$5,error=$6,dead_letter=$7,output=$8::jsonb,started_at=$9,completed_at=$10,source_timestamps=$11::jsonb,execution_key=$12,execution_attempt=$13 WHERE id=$1`, job.ID, job.Status, job.Progress, job.Stage, job.Attempts, job.Error, job.DeadLetter, string(output), job.StartedAt, job.CompletedAt, string(times), execution.Key, execution.Attempt)
	return err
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
	job.Status, job.Stage, job.Error, job.Progress, job.CompletedAt = ai.JobCanceled, "发布已撤回或被替代", "发布已撤回或被替代", 100, &now
	if err := writePublicationModerationJob(ctx, tx, job, execution); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE job_attempts SET status='canceled',error='发布已撤回或被替代',completed_at=$2 WHERE job_id=$1 AND status='running'`, jobID, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE async_worker_tasks SET status='canceled',updated_at=clock_timestamp() WHERE id=$1 AND status='queued'`, jobID); err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *StateStore) StartPublicationModeration(ctx context.Context, jobID string) (*community.PublicationModerationPlan, error) {
	key, leased := WorkerExecutionKey(ctx)
	if !leased {
		return nil, apperr.Conflict("发布审核任务需要当前Worker租约")
	}
	var plan *community.PublicationModerationPlan
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, err
		}
		job, err := scanGenerationJob(tx.QueryRow(ctx, `SELECT `+generationJobColumns+` FROM generation_jobs WHERE id=$1 AND capability='moderation' AND input->>'systemKind'='publication_moderation' AND input->'parameters'->>'publicationId'<>'' FOR UPDATE`, jobID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		parameters, _ := job.Input["parameters"].(map[string]any)
		publicationID, _ := parameters["publicationId"].(string)
		reviewID, _ := parameters["reviewId"].(string)
		text, _ := job.Input["prompt"].(string)
		plan = &community.PublicationModerationPlan{Job: job, PublicationID: publicationID, ReviewID: reviewID, Text: text, ExecutionKey: key}
		if ai.IsTerminal(job.Status) {
			return nil, nil
		}
		if job.Cost != 0 || job.OriginalCost != 0 || job.RequestHash == "" {
			return nil, errors.New("publication moderation task has invalid internal metadata")
		}
		inputHash, err := publicationCommandDigest(job.Input)
		if err != nil || inputHash != job.RequestHash {
			return nil, errors.New("publication moderation input changed after capture")
		}
		review, err := readPublicationReview(ctx, tx, reviewID)
		if err != nil {
			return nil, err
		}
		publication, _, err := loadPublicationSnapshot(ctx, tx, publicationID, false)
		if err != nil {
			return nil, err
		}
		if err := setOwnerContext(ctx, tx, job.OwnerID, ""); err != nil {
			return nil, err
		}
		var work content.Work
		work, err = scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 FOR UPDATE OF w`, job.WorkID))
		if err != nil {
			return nil, err
		}
		user, _, _, err := readIdentityUser(ctx, tx, job.OwnerID)
		if err != nil {
			return nil, err
		}
		if err := setOwnerContext(ctx, tx, user.ID, user.OrganizationID); err != nil {
			return nil, err
		}
		publications, err := currentPublicationRows(ctx, tx, work.ID)
		if err != nil {
			return nil, err
		}
		latestID := newestPublicationID(publications)
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return nil, err
		}
		var execution ai.Execution
		if err := tx.QueryRow(ctx, `SELECT execution_key,execution_attempt FROM generation_jobs WHERE id=$1`, jobID).Scan(&execution.Key, &execution.Attempt); err != nil {
			return nil, err
		}
		if review.MachineTaskID != jobID || job.OwnerID != publication.AuthorID || review.PublicationID != publication.ID {
			return nil, errors.New("publication moderation task is detached from its original source")
		}
		_, rightsErr := publicationRights(ctx, tx, user, now)
		if rightsErr == nil {
			rightsErr = publicationProcessingRights(ctx, tx, user, now)
		}
		if rightsErr != nil {
			var business *apperr.Error
			if !errors.As(rightsErr, &business) {
				return nil, rightsErr
			}
		}
		if rightsErr != nil || community.ReviewReady(*review, *publication, work, latestID) != nil {
			job.Status, job.Progress, job.Stage, job.Error, job.CompletedAt = ai.JobCanceled, 100, "发布已撤回或被替代", "发布已撤回或被替代", &now
			review.MachineStatus = ai.JobCanceled
			if err := writePublicationModerationJob(ctx, tx, job, execution); err != nil {
				return nil, err
			}
			if err := writePublicationReview(ctx, tx, *review); err != nil {
				return nil, err
			}
			plan.Job = job
			return moderationCompatibilityPatches(ctx, tx, job, execution, *review)
		}
		candidate, next, started, err := ai.PrepareExecution(job, execution, key, true, now)
		if err != nil {
			return nil, err
		}
		if !started {
			return nil, apperr.Conflict("发布审核任务正在执行，请查询当前进度")
		}
		candidate.Stage = "审核冻结的发布内容"
		review.MachineStatus = ai.JobRunning
		if err := writePublicationModerationJob(ctx, tx, candidate, next); err != nil {
			return nil, err
		}
		if err := writePublicationReview(ctx, tx, *review); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO job_attempts(id,job_id,attempt_no,status,started_at) VALUES($1,$2,$3,'running',$4)`, idgen.New("attempt"), jobID, candidate.Attempts, now); err != nil {
			return nil, err
		}
		plan.Job, plan.Attempt = candidate, candidate.Attempts
		return moderationCompatibilityPatches(ctx, tx, candidate, next, *review)
	})
	return plan, err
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
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, err
		}
		job, err := scanGenerationJob(tx.QueryRow(ctx, `SELECT `+generationJobColumns+` FROM generation_jobs WHERE id=$1 FOR UPDATE`, plan.Job.ID))
		if err != nil {
			return nil, err
		}
		result = &job
		if ai.IsTerminal(job.Status) {
			return nil, nil
		}
		var execution ai.Execution
		if err := tx.QueryRow(ctx, `SELECT execution_key,execution_attempt FROM generation_jobs WHERE id=$1`, job.ID).Scan(&execution.Key, &execution.Attempt); err != nil {
			return nil, err
		}
		expected := ai.Execution{Key: plan.ExecutionKey, Attempt: plan.Attempt}
		if !ai.ExecutionMatches(job, execution, expected) {
			return nil, apperr.Conflict("发布审核执行已失效，不能保存旧结果")
		}
		review, err := readPublicationReview(ctx, tx, plan.ReviewID)
		if err != nil {
			return nil, err
		}
		publication, _, err := loadPublicationSnapshot(ctx, tx, plan.PublicationID, false)
		if err != nil {
			return nil, err
		}
		if err := setOwnerContext(ctx, tx, job.OwnerID, ""); err != nil {
			return nil, err
		}
		work, err := scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 FOR UPDATE OF w`, job.WorkID))
		if err != nil {
			return nil, err
		}
		user, _, _, err := readIdentityUser(ctx, tx, job.OwnerID)
		if err != nil {
			return nil, err
		}
		if err := setOwnerContext(ctx, tx, user.ID, user.OrganizationID); err != nil {
			return nil, err
		}
		publications, err := currentPublicationRows(ctx, tx, work.ID)
		if err != nil {
			return nil, err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		if review.MachineTaskID != job.ID || review.PublicationID != publication.ID {
			return nil, errors.New("publication moderation target changed")
		}
		_, rightsErr := publicationRights(ctx, tx, user, now)
		if rightsErr == nil {
			rightsErr = publicationProcessingRights(ctx, tx, user, now)
		}
		if rightsErr != nil {
			var business *apperr.Error
			if !errors.As(rightsErr, &business) {
				return nil, rightsErr
			}
		}
		if rightsErr != nil || community.ReviewReady(*review, *publication, work, newestPublicationID(publications)) != nil {
			job.Status, job.Stage, job.Error, job.Progress, job.CompletedAt = ai.JobCanceled, "发布已撤回或被替代", "发布已撤回或被替代", 100, &now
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
		attemptStatus := "succeeded"
		if failure != "" || decision == nil {
			attemptStatus = "failed"
		}
		if job.Status == ai.JobCanceled {
			attemptStatus = "canceled"
		}
		if _, err := tx.Exec(ctx, `UPDATE job_attempts SET status=$3,error=$4,completed_at=$5 WHERE job_id=$1 AND attempt_no=$2 AND status='running'`, job.ID, plan.Attempt, attemptStatus, failure, now); err != nil {
			return nil, err
		}
		base, err := moderationCompatibilityPatches(ctx, tx, job, execution, *review)
		if err != nil {
			return nil, err
		}
		result = &job
		return append(patches, base...), nil
	})
	return result, err
}
