package media

import (
	"context"
	"time"
)

type GeneratedFile struct {
	StorageKey string
	Kind       string
	ResourceID string
	OwnerID    string
	URL        string
	Hash       string
	Size       int64
}

type GeneratedFileCleanup struct {
	GeneratedFile
	LeaseKey string
}

type GeneratedFileRepository interface {
	PrepareGeneratedFiles(context.Context, []GeneratedFile) (map[string]bool, error)
	WriteGeneratedFile(context.Context, GeneratedFile, func() error) error
	ClaimGeneratedFileCleanup(context.Context, time.Duration) (*GeneratedFileCleanup, error)
	FinishGeneratedFileCleanup(context.Context, GeneratedFileCleanup, string) error
}
