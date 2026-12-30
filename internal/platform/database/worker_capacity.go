package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const workerReady = `
	((t.status = 'queued' AND t.available_at <= statement_timestamp())
	 OR (t.status = 'running' AND t.lease_until <= statement_timestamp()))`

const workerOrder = `
	ORDER BY t.available_at, t.created_at, t.id
	LIMIT 1 FOR UPDATE OF t SKIP LOCKED`

// 只有新认领才看业务任务的当前路由。上一次执行可能还在退出，或已改派到其他供应商。
const workerGeneration = `
	generation_jobs j ON j.id = t.id AND t.kind = 'ai_job'
		AND j.status IN ('queued','running') AND j.deleted_at IS NULL
		AND j.capability NOT IN ('export','moderation')`

const workerProvider = `COALESCE(NULLIF(j.provider_key, ''), j.provider_id)`

// _workerLease 只存在于队列内部，调用方仍收到原始业务载荷。
const workerPayload = `CASE WHEN kind='ai_job' AND jsonb_typeof(payload)='object'
	THEN payload - '_workerLease' ELSE payload END`

const workerCalling = `kind='ai_job' AND COALESCE(payload #>> '{_workerLease,phase}', '') IN ('calling','requeue')`

var ErrWorkerCapacityBusy = errors.New("provider capacity is currently full")

func workerCandidate(ctx context.Context, tx pgx.Tx, full []string) (id, provider string, limited bool, err error) {
	hasJobs, err := creativeTableExists(ctx, tx, "generation_jobs")
	if err != nil {
		return "", "", false, err
	}
	if !hasJobs {
		// 兼容只部署了独立异步队列、尚未接入生成仓储的旧库。
		err = tx.QueryRow(ctx, `SELECT t.id FROM async_worker_tasks t WHERE `+workerReady+workerOrder).Scan(&id)
		return id, "", false, err
	}
	// runtime 只读策略同时覆盖 generation_jobs 与 ai_providers，仅在本次认领事务中生效。
	if err := statisticsScope(ctx, tx, "runtime", []string{}); err != nil {
		return "", "", false, err
	}
	err = tx.QueryRow(ctx, `
		SELECT t.id, COALESCE(`+workerProvider+`, ''), p.id IS NOT NULL
		FROM async_worker_tasks t
		LEFT JOIN `+workerGeneration+`
		LEFT JOIN ai_providers p ON p.id = `+workerProvider+`
		WHERE `+workerReady+` AND (p.id IS NULL OR p.id <> ALL($1::text[]))`+workerOrder, full).Scan(&id, &provider, &limited)
	return id, provider, limited, err
}

func providerCapacityAvailable(ctx context.Context, tx pgx.Tx, provider, startingID string) (bool, error) {
	// 相同供应商的认领串行。等待锁之后用 READ COMMITTED 的下一条语句读取新快照，
	// 包括刚刚提交、业务任务尚未从 queued 转为 running 的租约。
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(current_schema() || '.worker.provider.' || $1::text, 0))`, provider); err != nil {
		return false, err
	}
	// 认领时计算全部有效租约。执行前若发生缩容，只计算已经调用或仍在退出的任务，
	// 以免多个已认领的任务互相等待。旧租约缺少阶段，按尚在调用处理。
	var available bool
	err := tx.QueryRow(ctx, `
		SELECT capacity > (
			SELECT count(*) FROM async_worker_tasks t
			LEFT JOIN generation_jobs j ON j.id=t.id AND NOT (t.payload ? '_workerLease')
				AND j.capability NOT IN ('export','moderation')
			WHERE t.kind='ai_job' AND t.status='running' AND t.lease_until > clock_timestamp()
			  AND t.payload #>> '{_workerLease,phase}' IS DISTINCT FROM 'returned'
			  AND ($2::text='' OR (t.id<>$2 AND (NOT (t.payload ? '_workerLease')
					OR t.payload #>> '{_workerLease,phase}' IN ('calling','requeue'))))
			  AND COALESCE(t.payload #>> '{_workerLease,provider}', `+workerProvider+`) = $1
		) FROM ai_providers WHERE id = $1`, provider, startingID).Scan(&available)
	if errors.Is(err, pgx.ErrNoRows) && startingID != "" {
		// 本地任务没有供应商行。旧路由缺失由应用层按最新模型目录改派或终止。
		return true, nil
	}
	return available, err
}

// BeginWorkerGeneration 和重排锁同一行，避免 Worker 的 HTTP 请求中断时提前释放仍在执行的调用。
func (s *StateStore) BeginWorkerGeneration(ctx context.Context, ownerID, provider string) (time.Time, bool, error) {
	return s.workerGenerationWindow(ctx, ownerID, &provider)
}

// WorkerGenerationWindow 只核对本次执行。已发出的调用不因管理员下调上限被中断。
func (s *StateStore) WorkerGenerationWindow(ctx context.Context, ownerID string) (time.Time, bool, error) {
	return s.workerGenerationWindow(ctx, ownerID, nil)
}

func (s *StateStore) workerGenerationWindow(ctx context.Context, ownerID string, starting *string) (time.Time, bool, error) {
	lease, ok := ctx.Value(workerLeaseKey{}).(workerLeaseContext)
	if !ok {
		return time.Time{}, false, ErrWorkerLeaseLost
	}
	options := pgx.TxOptions{AccessMode: pgx.ReadOnly}
	lock := ""
	if starting != nil {
		options.AccessMode = pgx.ReadWrite
		lock = " FOR UPDATE OF t"
	}
	tx, err := s.pool.BeginTx(ctx, options)
	if err != nil {
		return time.Time{}, false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := setOwnerContext(ctx, tx, ownerID, ""); err != nil {
		return time.Time{}, false, err
	}
	// 用数据库剩余租期计算本地截止时刻，避免 API 与数据库的时钟偏差。
	start := time.Now()
	var seconds float64
	var running bool
	var provider, route, phase string
	err = tx.QueryRow(ctx, `
		SELECT EXTRACT(EPOCH FROM (t.lease_until - clock_timestamp()))::double precision,
			j.status='running' AND j.deleted_at IS NULL,
			COALESCE(t.payload #>> '{_workerLease,provider}', `+workerProvider+`, ''),
			COALESCE(`+workerProvider+`, ''),
			COALESCE(t.payload #>> '{_workerLease,phase}', '')
		FROM async_worker_tasks t JOIN generation_jobs j ON j.id=t.id
		WHERE t.id=$1 AND t.worker_id=$2 AND t.status='running' AND t.kind='ai_job'
		  AND t.lease_until > clock_timestamp() AND j.owner_id=$3`+lock,
		lease.jobID, lease.token, ownerID).Scan(&seconds, &running, &provider, &route, &phase)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, ErrWorkerLeaseLost
	}
	if err != nil {
		return time.Time{}, false, err
	}
	deadline := start.Add(time.Duration(seconds * float64(time.Second)))
	if starting == nil || !running {
		return deadline, running && phase != "requeue" && phase != "returned", nil
	}
	if phase != "" {
		return time.Time{}, false, ErrWorkerLeaseLost
	}
	// 路由改变时租约仍归当前 Worker，允许它正常重排，按新供应商重新认领。
	if route != *starting || provider != *starting {
		return time.Time{}, false, errors.New("worker generation route changed since claim")
	}
	if err := statisticsScope(ctx, tx, "runtime", []string{}); err != nil {
		return time.Time{}, false, err
	}
	available, err := providerCapacityAvailable(ctx, tx, provider, lease.jobID)
	if err != nil {
		return time.Time{}, false, err
	}
	if !available {
		return deadline, false, ErrWorkerCapacityBusy
	}
	if _, err := tx.Exec(ctx, `UPDATE async_worker_tasks SET payload=jsonb_set(payload, '{_workerLease}',
		jsonb_build_object('provider',$2::text,'phase','calling')) WHERE id=$1`, lease.jobID, provider); err != nil {
		return time.Time{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return time.Time{}, false, err
	}
	return deadline, true, nil
}

// FinishWorkerGeneration 在实际调用返回后释放名额。业务结果仍须持原租约提交。
// 若独立 Worker 已请求重排，则在此兑现重排，旧执行无法再提交结果。
func (s *StateStore) FinishWorkerGeneration(ctx context.Context) error {
	lease, ok := ctx.Value(workerLeaseKey{}).(workerLeaseContext)
	if !ok {
		return ErrWorkerLeaseLost
	}
	var status string
	err := s.pool.QueryRow(ctx, `
		UPDATE async_worker_tasks
		SET payload=CASE WHEN payload #>> '{_workerLease,phase}'='requeue' THEN payload - '_workerLease'
				ELSE jsonb_set(payload,'{_workerLease,phase}','"returned"') END,
			status=CASE WHEN payload #>> '{_workerLease,phase}'='requeue' THEN 'queued' ELSE status END,
			worker_id=CASE WHEN payload #>> '{_workerLease,phase}'='requeue' THEN '' ELSE worker_id END,
			lease_until=CASE WHEN payload #>> '{_workerLease,phase}'='requeue' THEN NULL ELSE lease_until END,
			updated_at=clock_timestamp()
		WHERE id=$1 AND worker_id=$2 AND status='running' AND lease_until>clock_timestamp()
		  AND `+workerCalling+` RETURNING status`, lease.jobID, lease.token).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && status == "queued" {
		return ErrWorkerLeaseLost
	}
	return err
}
