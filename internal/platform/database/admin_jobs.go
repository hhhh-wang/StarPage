package database

import (
	"context"
	"errors"
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ ai.AdministrationRepository = (*StateStore)(nil)

// 只有原 UTC 时间与当前 SQL 微秒相符时，才用其剩余纳秒稳定分页顺序。
const generationOriginalNanos = `CASE WHEN source_timestamps->'values'->>'created_at' ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$'
 THEN CASE WHEN regexp_replace(source_timestamps->'values'->>'created_at','(\.[0-9]{6})[0-9]+Z$','\1Z')::timestamptz=created_at
 THEN substring(rpad(COALESCE(substring(source_timestamps->'values'->>'created_at' FROM '\.([0-9]+)Z$'),'0'),9,'0') FROM 7)::integer ELSE 0 END ELSE 0 END`

const adminJobWhere = `deleted_at IS NULL AND ($1='' OR $1='all' OR status=$1) AND ($2='' OR $2='all' OR capability=$2)
 AND ($3='' OR strpos(lower(id||' '||owner_id||' '||business_work_id||' '||model_key),$3)>0)
 AND ($4='' OR retry_request_key=$4 AND retry_admin_id=$5)`

func queryAdminJobs(ctx context.Context, tx pgx.Tx, args []any, limit, offset int) ([]ai.Job, error) {
	args = append(args, limit, offset)
	rows, err := tx.Query(ctx, `SELECT `+generationJobColumns+` FROM generation_jobs WHERE `+adminJobWhere+` ORDER BY created_at DESC,`+generationOriginalNanos+` DESC,id DESC LIMIT $6 OFFSET $7`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ai.Job{}
	for rows.Next() {
		job, err := scanGenerationJob(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, job)
	}
	return result, rows.Err()
}

func (s *StateStore) LoadAdminJobs(ctx context.Context, actor identity.Actor, status, capability string) ([]ai.Job, error) {
	var result []ai.Job
	err := s.readPlatform(ctx, actor, "jobs", "jobs.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryAdminJobs(ctx, tx, []any{status, capability, "", "", actor.AdminID}, 200, 0)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminJobPage(ctx context.Context, actor identity.Actor, query ai.AdministrationJobQuery) (*ai.JobPage, error) {
	result := &ai.JobPage{Items: []ai.Job{}}
	err := s.readPlatform(ctx, actor, "jobs", "jobs.read", func(tx pgx.Tx, _ identity.Admin) error {
		args := []any{query.Status, query.Capability, strings.ToLower(strings.TrimSpace(query.Query)), query.RequestKey, actor.AdminID}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM generation_jobs WHERE `+adminJobWhere, args...).Scan(&result.Total); err != nil {
			return err
		}
		size := query.PageSize
		if size < 1 {
			size = 20
		} else if size > 60 {
			size = 60
		}
		var start int
		result.Page, result.PageSize, start, _ = community.PageBounds(result.Total, query.Page, size)
		var err error
		result.Items, err = queryAdminJobs(ctx, tx, args, result.PageSize, start)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminJob(ctx context.Context, actor identity.Actor, id string) (*ai.Job, error) {
	var result ai.Job
	err := s.readPlatform(ctx, actor, "jobs", "jobs.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = scanGenerationJob(tx.QueryRow(ctx, `SELECT `+generationJobColumns+` FROM generation_jobs WHERE id=$1 AND deleted_at IS NULL`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("任务不存在")
		}
		if err != nil {
			return err
		}
		result.AttemptHistory, err = loadJobAttempts(ctx, tx, id)
		return err
	})
	return &result, err
}
