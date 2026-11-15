package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
)

type cleanupRepositoryFixture struct {
	job     *media.CleanupJob
	results []string
}

func (*cleanupRepositoryFixture) LoadOwnedAssets(context.Context, string, bool) ([]media.Asset, error) {
	return nil, nil
}
func (*cleanupRepositoryFixture) LoadAssetReferences(context.Context, string, string) ([]media.Reference, error) {
	return nil, nil
}
func (r *cleanupRepositoryFixture) ClaimAssetCleanup(context.Context, time.Duration) (*media.CleanupJob, error) {
	job := r.job
	r.job = nil
	return job, nil
}
func (r *cleanupRepositoryFixture) FinishAssetCleanup(_ context.Context, _ media.CleanupJob, failure string) error {
	r.results = append(r.results, failure)
	return nil
}

func TestConfiguredAssetDeleteKeepsFileUntilCommittedCleanup(t *testing.T) {
	service, asset := mediaFixture(t)
	repository := &cleanupRepositoryFixture{}
	service.mediaStore = repository
	if err := service.DeleteAsset(asset.OwnerID, asset.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(asset.StorageKey); err != nil || !service.dirty {
		t.Fatal("配置仓储后仍在提交前物理删除文件", err)
	}
	repository.job = &media.CleanupJob{ID: "cleanup-test", AssetID: asset.ID, StorageKey: asset.StorageKey, LeaseToken: "lease-test"}
	if processed, err := service.processAssetCleanup(context.Background()); err != nil || !processed {
		t.Fatal(err)
	}
	if _, err := os.Stat(asset.StorageKey); !errors.Is(err, os.ErrNotExist) || len(repository.results) != 1 || repository.results[0] != "" {
		t.Fatal("提交后清理没有记录成功", err)
	}
}

func TestAssetCleanupRejectsDirectoriesAndPathsOutsideUploads(t *testing.T) {
	for _, kind := range []string{"outside", "directory"} {
		t.Run(kind, func(t *testing.T) {
			service, _ := mediaFixture(t)
			path := t.TempDir()
			if kind == "outside" {
				path = filepath.Join(path, "outside.bin")
				if err := os.WriteFile(path, []byte("must remain"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				path = filepath.Join(service.cfg.UploadDir, "directory")
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			repository := &cleanupRepositoryFixture{job: &media.CleanupJob{ID: "cleanup-test", AssetID: "asset-test", StorageKey: path}}
			service.mediaStore = repository
			if processed, err := service.processAssetCleanup(context.Background()); err == nil || !processed {
				t.Fatal("不安全目标仍被清理", err)
			}
			if _, err := os.Stat(path); err != nil || len(repository.results) != 1 || repository.results[0] == "" {
				t.Fatal("不安全目标被删除，或失败没有保留", err)
			}
		})
	}
}

func TestAssetDeleteFilesystemFailureRetainsMetadata(t *testing.T) {
	service, asset := mediaFixture(t)
	asset.StorageKey = filepath.Join(t.TempDir(), "outside.bin")
	if err := os.WriteFile(asset.StorageKey, []byte("must remain"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteAsset(asset.OwnerID, asset.ID); err == nil || service.assets[asset.ID] == nil || len(service.moderation) == 0 {
		t.Fatal("文件清理失败但仍丢弃素材元信息", err)
	}
}
