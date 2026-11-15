package database

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/jackc/pgx/v5"
)

func (s *StateStore) LoadRuntimeMetrics(ctx context.Context) (*admin.RuntimeMetrics, error) {
	result := &admin.RuntimeMetrics{JobsByStatus: map[string]int{}, JobsByCapability: map[string]int{}, JobsByProvider: map[string]int{}}
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := statisticsScope(ctx, tx, "runtime", nil); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&result.GeneratedAt); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT
          (SELECT count(*) FROM users WHERE deleted_at IS NULL AND created_at<=$1),
          (SELECT count(*) FROM users WHERE deleted_at IS NULL AND status='active' AND created_at<=$1),
          (SELECT count(*) FROM works WHERE deleted_at IS NULL AND created_at<=$1),
          (SELECT count(*) FROM publications WHERE status='published' AND NOT work_deleted),
          (SELECT count(*) FROM assets WHERE deleted_at IS NULL AND status<>'deleted'),
          (SELECT count(*) FROM publication_reviews WHERE status='pending' AND submitted_at<=$1),
          (SELECT count(*) FROM asset_moderation_items WHERE status='pending' AND created_at<=$1),
          (SELECT count(*) FROM async_worker_tasks t JOIN generation_jobs j ON j.id=t.id WHERE t.kind='ai_job' AND t.status='queued' AND j.status IN ('queued','running') AND j.created_at<=$1),
          (SELECT count(*) FROM generation_jobs WHERE status='failed' AND created_at<=$1),
          (SELECT count(*) FROM generation_jobs WHERE dead_letter AND created_at<=$1),
          (SELECT count(*) FROM generation_jobs WHERE attempts>1 AND created_at<=$1),
          (SELECT count(*) FROM generation_jobs WHERE status IN ('queued','running') AND created_at<=$1-interval '10 minutes' AND created_at>'0001-01-01'::timestamptz),
          (SELECT count(*) FROM ai_providers WHERE config->>'circuitState'='open'),
          (SELECT COALESCE(sum(balance),0)::bigint FROM point_accounts),
          (SELECT COALESCE(sum(held),0)::bigint FROM point_accounts),
          (SELECT count(*) FROM audit_logs)`, result.GeneratedAt).Scan(&result.Users, &result.ActiveUsers, &result.Works, &result.Publications, &result.Assets, &result.PendingReviews, &result.PendingModerations, &result.QueueDepth, &result.FailedJobs, &result.DeadLetterJobs, &result.RetriedJobs, &result.StuckJobs, &result.OpenCircuits, &result.PointsBalance, &result.PointsHeld, &result.AuditEntries)
		if err != nil {
			return err
		}
		for _, dimension := range []struct {
			column string
			values map[string]int
		}{{"status", result.JobsByStatus}, {"capability", result.JobsByCapability}, {"provider_key", result.JobsByProvider}} {
			rows, err := tx.Query(ctx, `SELECT COALESCE(NULLIF(`+pgx.Identifier{dimension.column}.Sanitize()+`,''),'unknown'),count(*) FROM generation_jobs WHERE created_at<=$1 GROUP BY 1 ORDER BY 1`, result.GeneratedAt)
			if err != nil {
				return err
			}
			for rows.Next() {
				var key string
				var count int
				if err := rows.Scan(&key, &count); err != nil {
					rows.Close()
					return err
				}
				dimension.values[key] = count
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}
