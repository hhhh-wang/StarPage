package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ media.ArtifactRepository = (*StateStore)(nil)

func readArtifact(ctx context.Context, tx pgx.Tx, kind, ownerID, id string) (*media.StoredArtifact, error) {
	var result media.StoredArtifact
	var metadata []byte
	if err := tx.QueryRow(ctx, `SELECT metadata,storage_key,sha256 FROM export_artifacts WHERE id=$1 AND principal_kind=$2 AND ($3='' OR owner_id=$3) AND status='ready' AND expires_at>clock_timestamp()`,
		id, kind, ownerID).Scan(&metadata, &result.StorageKey, &result.Hash); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("导出产物不存在或已过期")
	} else if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(metadata, &result.Artifact); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *StateStore) LoadUserArtifact(ctx context.Context, ownerID, id string) (*media.StoredArtifact, error) {
	var result *media.StoredArtifact
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var err error
		result, err = readArtifact(ctx, tx, "user", ownerID, id)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminArtifact(ctx context.Context, actor identity.Actor, id string) (*media.StoredArtifact, error) {
	var result *media.StoredArtifact
	err := s.readPlatform(ctx, actor, "operations", "data.export", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = readArtifact(ctx, tx, "admin", "", id)
		return err
	})
	return result, err
}
