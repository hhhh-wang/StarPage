package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ media.Repository = (*StateStore)(nil)

func (s *StateStore) LoadOwnedAssets(ctx context.Context, ownerID string, favoritesOnly bool) ([]media.Asset, error) {
	result := make([]media.Asset, 0)
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id,a.owner_id,u.nickname,COALESCE(a.organization_id,''),a.name,
		COALESCE(a.metadata->>'url',''),COALESCE(a.metadata->>'thumbUrl',''),a.mime_type,a.size_bytes,a.kind,COALESCE(a.width,0),COALESCE(a.height,0),COALESCE(a.sha256,''),a.status,a.created_at,
		EXISTS(SELECT 1 FROM asset_favorites f WHERE f.asset_id=a.id AND f.user_id=$1)
		FROM assets a JOIN users u ON u.id=a.owner_id WHERE a.owner_id=$1 AND a.deleted_at IS NULL AND a.status<>'deleted'
		AND (NOT $2 OR a.status NOT IN ('rejected','deleted') AND EXISTS(SELECT 1 FROM asset_favorites f WHERE f.asset_id=a.id AND f.user_id=$1)) ORDER BY a.created_at DESC,a.id`, ownerID, favoritesOnly)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var asset media.Asset
			if err := rows.Scan(&asset.ID, &asset.OwnerID, &asset.OwnerName, &asset.OrganizationID, &asset.Name, &asset.URL, &asset.ThumbURL, &asset.MimeType, &asset.Size, &asset.Kind, &asset.Width, &asset.Height, &asset.Hash, &asset.Status, &asset.CreatedAt, &asset.Favorited); err != nil {
				return err
			}
			asset.CreatedAt = asset.CreatedAt.UTC()
			result = append(result, asset)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) LoadAssetReferences(ctx context.Context, ownerID, assetID string) ([]media.Reference, error) {
	result := make([]media.Reference, 0)
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.resource_type,r.resource_id FROM asset_references r JOIN assets a ON a.id=r.asset_id WHERE a.id=$1 AND a.owner_id=$2 ORDER BY r.resource_type,r.resource_id`, assetID, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var reference media.Reference
			if err := rows.Scan(&reference.ResourceType, &reference.ResourceID); err != nil {
				return err
			}
			result = append(result, reference)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) ClaimAssetCleanup(ctx context.Context, lease time.Duration) (*media.CleanupJob, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("media cleanup store is not configured")
	}
	if lease <= 0 {
		lease = time.Minute
	}
	job := &media.CleanupJob{}
	err := s.pool.QueryRow(ctx, `WITH candidate AS (
		SELECT id FROM asset_cleanup_jobs
		WHERE (status='queued' AND available_at<=clock_timestamp())
		   OR (status='running' AND lease_until<=clock_timestamp())
		ORDER BY available_at,id FOR UPDATE SKIP LOCKED LIMIT 1)
		UPDATE asset_cleanup_jobs j SET status='running',attempts=j.attempts+1,lease_token=$1,
			lease_until=clock_timestamp()+($2::double precision * interval '1 second')
		FROM candidate WHERE j.id=candidate.id RETURNING j.id,j.asset_id,j.storage_key,j.lease_token,j.attempts`,
		idgen.New("lease"), lease.Seconds()).Scan(&job.ID, &job.AssetID, &job.StorageKey, &job.LeaseToken, &job.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return job, err
}

func (s *StateStore) FinishAssetCleanup(ctx context.Context, job media.CleanupJob, failure string) error {
	if s == nil || s.pool == nil {
		return errors.New("media cleanup store is not configured")
	}
	if failure == "" {
		command, err := s.pool.Exec(ctx, `UPDATE asset_cleanup_jobs SET status='succeeded',lease_until=NULL,completed_at=clock_timestamp(),last_error=''
			WHERE id=$1 AND lease_token=$2 AND status='running' AND lease_until>clock_timestamp()`, job.ID, job.LeaseToken)
		if err != nil {
			return err
		}
		if command.RowsAffected() != 1 {
			return errors.New("media cleanup lease expired or was replaced")
		}
		return nil
	}
	command, err := s.pool.Exec(ctx, `UPDATE asset_cleanup_jobs SET status='queued',lease_until=NULL,lease_token='',last_error=$3,
		available_at=clock_timestamp()+interval '30 seconds'
		WHERE id=$1 AND lease_token=$2 AND status='running' AND lease_until>clock_timestamp()`, job.ID, job.LeaseToken, failure)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("media cleanup lease expired or was replaced")
	}
	return nil
}
