package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func lockPublicationModerationPlan(ctx context.Context, tx pgx.Tx, jobID string) (*community.PublicationModerationPlan, error) {
	lease, ok := ctx.Value(workerLeaseKey{}).(workerLeaseContext)
	if !ok || lease.jobID != jobID || jobID == "" || lease.token == "" {
		return nil, ErrWorkerLeaseLost
	}
	// runDomainCommand 已锁定当前租约和状态行。先从同一笔已提交的任务取归属，再按作者锁定受 RLS 保护的任务。
	var body []byte
	err := tx.QueryRow(ctx, `SELECT a.payload->'jobsById'->t.id FROM application_state a
		JOIN async_worker_tasks t ON t.id=$2 AND t.kind='ai_job' WHERE a.id=$1`, applicationStateID, jobID).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Conflict("发布审核任务缺少原始记录，请重新查询")
	}
	if err != nil {
		return nil, err
	}
	var original ai.Job
	if json.Unmarshal(body, &original) != nil || original.ID != jobID || original.OwnerID == "" || original.WorkID == "" ||
		original.Capability != ai.CapModeration || original.Input["systemKind"] != "publication_moderation" {
		return nil, apperr.Conflict("发布审核任务来源不一致，请重新查询")
	}
	if err := setOwnerContext(ctx, tx, original.OwnerID, ""); err != nil {
		return nil, err
	}
	job, err := scanGenerationJob(tx.QueryRow(ctx, `SELECT `+generationJobColumns+` FROM generation_jobs
		WHERE id=$1 AND owner_id=$2 AND business_work_id=$3 AND work_id=$3 AND deleted_at IS NULL
		  AND capability='moderation' AND input->>'systemKind'='publication_moderation' FOR UPDATE`,
		jobID, original.OwnerID, original.WorkID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Conflict("发布审核任务与原作品归属不一致，请重新查询")
	}
	if err != nil {
		return nil, err
	}
	parameters, _ := job.Input["parameters"].(map[string]any)
	publicationID, _ := parameters["publicationId"].(string)
	reviewID, _ := parameters["reviewId"].(string)
	text, _ := job.Input["prompt"].(string)
	if publicationID == "" || reviewID == "" || text == "" || job.Cost != 0 || job.OriginalCost != 0 || job.RequestHash == "" {
		return nil, errors.New("publication moderation task has invalid internal metadata")
	}
	digest, err := publicationCommandDigest(job.Input)
	if err != nil || digest != job.RequestHash || !projectionEqual(original.Input, job.Input) ||
		(original.RequestHash != "" && original.RequestHash != digest) {
		return nil, errors.New("publication moderation input changed after capture")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.editor_command_work',$1,true)`, job.WorkID); err != nil {
		return nil, err
	}
	key, _ := WorkerExecutionKey(ctx)
	return &community.PublicationModerationPlan{
		Job: job, PublicationID: publicationID, ReviewID: reviewID, Text: text, ExecutionKey: key, Attempt: job.Attempts,
	}, nil
}

type publicationModerationTarget struct {
	review       *admin.ReviewItem
	publication  *editor.Publication
	work         content.Work
	user         *identity.User
	execution    ai.Execution
	now          time.Time
	cancelReason string
}

// 开始和结束审核都从原快照核对发布关系与当前权限，期间作者可继续编辑草稿或撤回。
func loadPublicationModerationTarget(ctx context.Context, tx pgx.Tx, plan *community.PublicationModerationPlan) (*publicationModerationTarget, error) {
	job := plan.Job
	review, err := readPublicationReview(ctx, tx, plan.ReviewID)
	if err != nil {
		return nil, err
	}
	if review.MachineTaskID != job.ID || review.WorkID != job.WorkID || review.PublicationID != plan.PublicationID {
		return nil, errors.New("publication moderation task is detached from its original review")
	}
	work, err := scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id
		WHERE w.id=$1 AND w.owner_id=$2 FOR UPDATE OF w`, job.WorkID, job.OwnerID))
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
	var publication *editor.Publication
	for i := range publications {
		if publications[i].ID == plan.PublicationID {
			publication = &publications[i]
			break
		}
	}
	if publication == nil || publication.AuthorID != job.OwnerID || publication.WorkID != work.ID {
		return nil, errors.New("publication moderation task is detached from its original snapshot")
	}
	target := &publicationModerationTarget{review: review, publication: publication, work: work, user: user}
	if err := tx.QueryRow(ctx, `SELECT execution_key,execution_attempt,clock_timestamp() FROM generation_jobs WHERE id=$1`, job.ID).
		Scan(&target.execution.Key, &target.execution.Attempt, &target.now); err != nil {
		return nil, err
	}
	_, err = publicationRights(ctx, tx, user, target.now)
	if err == nil {
		err = publicationProcessingRights(ctx, tx, user, target.now)
	}
	if err == nil {
		err = community.ReviewReady(*review, *publication, work, newestPublicationID(publications))
	}
	if err == nil {
		_, err = preparePublicationMedia(ctx, tx, user, *publication)
	}
	if err != nil {
		// 仅已确认的业务失效会结束审核，数据库故障交由当前事务回滚。
		var business *apperr.Error
		if !errors.As(err, &business) || business.Status >= 500 {
			return nil, err
		}
		target.cancelReason = business.Message
	}
	return target, nil
}
