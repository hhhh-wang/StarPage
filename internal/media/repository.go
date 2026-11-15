package media

import (
	"context"
	"time"
)

type CleanupJob struct {
	ID         string
	AssetID    string
	StorageKey string
	LeaseToken string
	Attempts   int
}

type Repository interface {
	LoadOwnedAssets(context.Context, string, bool) ([]Asset, error)
	LoadAssetReferences(context.Context, string, string) ([]Reference, error)
	ClaimAssetCleanup(context.Context, time.Duration) (*CleanupJob, error)
	FinishAssetCleanup(context.Context, CleanupJob, string) error
}

type Reference struct {
	ResourceType string
	ResourceID   string
}
