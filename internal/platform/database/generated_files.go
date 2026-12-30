package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ media.GeneratedFileRepository = (*StateStore)(nil)

func validGeneratedFile(file media.GeneratedFile) bool {
	if file.ResourceID == "" || file.ResourceID == "." || file.ResourceID == ".." || strings.ContainsAny(file.ResourceID, `/\`) || file.Size <= 0 || file.Size > 128<<20 || len(file.Hash) != 64 || file.URL == "" {
		return false
	}
	if file.Kind == "asset" {
		return file.OwnerID != "" && !strings.ContainsAny(file.OwnerID, `/\`) && path.Clean(file.StorageKey) == file.StorageKey && !strings.Contains(file.StorageKey, "..") &&
			(strings.HasPrefix(file.StorageKey, "users/"+file.OwnerID+"/") || strings.HasPrefix(file.StorageKey, "organizations/") && strings.Contains(file.StorageKey, "/"+file.OwnerID+"/")) && strings.HasPrefix(path.Base(file.StorageKey), file.ResourceID+".")
	}
	if file.Kind == "thumbnail" {
		return strings.HasPrefix(file.StorageKey, "generated-thumbnails/"+file.ResourceID+"-thumb.") && path.Dir(file.StorageKey) == "generated-thumbnails"
	}
	extension, directory := ".bin", "artifacts"
	if file.Kind == "artwork" {
		extension, directory = ".svg", "artworks"
	} else if file.Kind != "artifact" {
		return false
	}
	return file.ResourceID != "" && file.ResourceID != "." && file.ResourceID != ".." && !strings.ContainsAny(file.ResourceID, `/\`) && file.StorageKey == path.Join("state", directory, file.ResourceID+extension) && file.Size > 0 && file.Size <= 128<<20 && len(file.Hash) == 64 && file.URL != ""
}

func (s *StateStore) PrepareGeneratedFiles(ctx context.Context, files []media.GeneratedFile) (map[string]bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := lockStateCommit(ctx, tx); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true),set_config('app.repository_projection','1',true)`); err != nil {
		return nil, err
	}
	writable := map[string]bool{}
	for _, file := range files {
		if !validGeneratedFile(file) {
			return nil, errors.New("generated file metadata is invalid")
		}
		var hash, status, kind, resource, owner, url string
		var size int64
		err := tx.QueryRow(ctx, `SELECT sha256,status,kind,resource_id,owner_id,resource_url,size_bytes FROM generated_file_intents WHERE storage_key=$1 FOR UPDATE`, file.StorageKey).Scan(&hash, &status, &kind, &resource, &owner, &url, &size)
		if err == nil {
			if owner == "" && file.Kind == "artwork" && file.OwnerID != "" && hash == file.Hash && kind == file.Kind && resource == file.ResourceID && url == file.URL && size == file.Size && status == "committed" {
				if err := backfillArtworkOwner(ctx, tx, file.StorageKey, file.OwnerID); err != nil {
					return nil, err
				}
				owner = file.OwnerID
			}
			if hash != file.Hash || kind != file.Kind || resource != file.ResourceID || owner != file.OwnerID || url != file.URL || size != file.Size {
				return nil, errors.New("generated file content cannot be overwritten")
			}
			writable[file.StorageKey] = status != "deleting" && status != "deleted"
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if file.Kind == "artifact" {
			var hash string
			var size int64
			err := tx.QueryRow(ctx, `SELECT sha256,size_bytes FROM export_artifacts WHERE id=$1`, file.ResourceID).Scan(&hash, &size)
			if err == nil && (size != file.Size || hash != "" && hash != file.Hash) {
				return nil, errors.New("committed artifact bytes cannot be changed")
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO generated_file_intents(storage_key,kind,resource_id,owner_id,resource_url,sha256,size_bytes,status,available_at) VALUES($1,$2,$3,$4,$5,$6,$7,'staging',clock_timestamp()+interval '5 minutes')`, file.StorageKey, file.Kind, file.ResourceID, file.OwnerID, file.URL, file.Hash, file.Size); err != nil {
			return nil, err
		}
		writable[file.StorageKey] = true
	}
	return writable, tx.Commit(ctx)
}

func (s *StateStore) WriteGeneratedFile(ctx context.Context, file media.GeneratedFile, write func() error) error {
	if write == nil {
		return errors.New("generated file writer is missing")
	}
	if _, err := s.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true)`); err != nil {
		return err
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM generated_file_intents WHERE storage_key=$1 FOR UPDATE`, file.StorageKey).Scan(&status); err != nil {
		return err
	}
	if status == "deleting" || status == "deleted" {
		return errors.New("generated file is unavailable for writing")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// 创建意图已独立提交；文件行锁让清理跳过正在写入的路径，崩溃后仍能核对孤立文件。
	if err := write(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// 文件登记早于画稿归属字段。仅从已提交的媒体记录补录，不能用本次请求传入的新归属替换旧记录。
func backfillArtworkOwner(ctx context.Context, tx pgx.Tx, storageKey, ownerID string) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.generated_file_owner_backfill','1',true)`); err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `UPDATE generated_file_intents f SET owner_id=r.owner_id
		FROM media_access_resources r
		WHERE f.kind='artwork' AND f.status='committed' AND f.owner_id=''
			AND r.kind=f.kind AND r.id=f.resource_id AND r.storage_key=f.storage_key
			AND r.status='ready' AND r.owner_id<>'' AND r.metadata->>'id'=f.resource_id
			AND r.metadata->>'ownerId'=r.owner_id AND r.metadata->>'url'=f.resource_url
			AND r.metadata->>'hash'=f.sha256 AND (r.metadata->>'size')::bigint=f.size_bytes
			AND ($1='' OR (f.storage_key=$1 AND r.owner_id=$2))`, storageKey, ownerID)
	if err != nil {
		return err
	}
	if storageKey != "" && result.RowsAffected() != 1 {
		return errors.New("generated file content cannot be overwritten")
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.generated_file_owner_backfill','0',true)`)
	return err
}

func syncGeneratedFileProjection(ctx context.Context, tx pgx.Tx, payload []byte, canBackfillOwner bool) error {
	var state struct {
		Artifacts      map[string]media.Artifact  `json:"artifacts"`
		Artworks       map[string]json.RawMessage `json:"artworks"`
		Assets         map[string]json.RawMessage `json:"assets"`
		ArtifactHashes map[string]string          `json:"artifactHashes"`
	}
	if err := json.Unmarshal(payload, &state); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true)`); err != nil {
		return err
	}
	if canBackfillOwner && len(state.Artworks) > 0 {
		if err := backfillArtworkOwner(ctx, tx, "", ""); err != nil {
			return err
		}
	}
	for _, kind := range []string{"artifact", "artwork", "asset", "thumbnail"} {
		ids := []string{}
		if kind == "artifact" {
			ids = sortedIDs(state.Artifacts)
		} else if kind == "artwork" {
			ids = sortedIDs(state.Artworks)
		} else {
			ids = sortedIDs(state.Assets)
		}
		if _, err := tx.Exec(ctx, `UPDATE generated_file_intents SET status='committed',available_at=clock_timestamp()+interval '1 day' WHERE kind=$1 AND resource_id=ANY($2::text[]) AND status='staging'`, kind, ids); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `SELECT kind,resource_id,resource_url FROM generated_file_intents WHERE status IN ('deleting','deleted')`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id, url string
		if err := rows.Scan(&kind, &id, &url); err != nil {
			return err
		}
		present := false
		switch kind {
		case "artifact":
			_, present = state.Artifacts[id]
		case "artwork":
			_, present = state.Artworks[id]
		case "asset", "thumbnail":
			_, present = state.Assets[id]
		}
		if present {
			return errors.New("unavailable generated file cannot be restored")
		}
		refs, err := generatedFileReferences(payload, media.GeneratedFile{Kind: kind, ResourceID: id, URL: url})
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return errors.New("document references an unavailable generated file")
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE application_state SET file_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func generatedFileLeaseHash(key string) string {
	value := sha256.Sum256([]byte(key))
	return hex.EncodeToString(value[:])
}

func (s *StateStore) ClaimGeneratedFileCleanup(ctx context.Context, duration time.Duration) (*media.GeneratedFileCleanup, error) {
	if duration <= 0 || duration > 5*time.Minute {
		duration = time.Minute
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := lockStateCommit(ctx, tx); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true),set_config('app.repository_projection','1',true)`); err != nil {
		return nil, err
	}
	var payload []byte
	if err := tx.QueryRow(ctx, `SELECT payload FROM application_state WHERE id=$1`, applicationStateID).Scan(&payload); err != nil {
		return nil, err
	}
	var state struct {
		Artifacts map[string]media.Artifact  `json:"artifacts"`
		Artworks  map[string]json.RawMessage `json:"artworks"`
	}
	if json.Unmarshal(payload, &state) != nil {
		return nil, errors.New("file cleanup state is invalid")
	}
	rows, err := tx.Query(ctx, `SELECT storage_key,kind,resource_id,owner_id,resource_url,sha256,size_bytes FROM generated_file_intents WHERE
		(status IN ('staging','committed') AND available_at<=clock_timestamp() OR status='deleting' AND lease_expires_at<=clock_timestamp()) ORDER BY available_at,storage_key FOR UPDATE SKIP LOCKED LIMIT 20`)
	if err != nil {
		return nil, err
	}
	candidates := []media.GeneratedFile{}
	for rows.Next() {
		var file media.GeneratedFile
		if err := rows.Scan(&file.StorageKey, &file.Kind, &file.ResourceID, &file.OwnerID, &file.URL, &file.Hash, &file.Size); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, file)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, file := range candidates {
		if !validGeneratedFile(file) {
			return nil, errors.New("file cleanup candidate is invalid")
		}
		live := false
		if file.Kind == "artwork" {
			_, live = state.Artworks[file.ResourceID]
		} else if file.Kind == "artifact" {
			var expires time.Time
			err := tx.QueryRow(ctx, `SELECT expires_at FROM export_artifacts WHERE id=$1`, file.ResourceID).Scan(&expires)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
			live = err == nil && expires.After(time.Now().UTC())
		} else {
			if err := setOwnerContext(ctx, tx, file.OwnerID, ""); err != nil {
				return nil, err
			}
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL AND status<>'deleted')`, file.ResourceID, file.OwnerID).Scan(&live); err != nil {
				return nil, err
			}
		}
		if !live {
			refs, err := generatedFileReferences(payload, file)
			if err != nil {
				return nil, err
			}
			live = len(refs) > 0
		}
		if !live {
			live, err = generatedFileHasHistoricalReference(ctx, tx, file)
			if err != nil {
				return nil, err
			}
		}
		if live {
			if _, err := tx.Exec(ctx, `UPDATE generated_file_intents SET available_at=clock_timestamp()+interval '1 day' WHERE storage_key=$1`, file.StorageKey); err != nil {
				return nil, err
			}
			continue
		}
		key := idgen.New("lease")
		if _, err := tx.Exec(ctx, `UPDATE generated_file_intents SET status='deleting',lease_hash=$2,lease_expires_at=clock_timestamp()+$3::interval,attempts=attempts+1 WHERE storage_key=$1`, file.StorageKey, generatedFileLeaseHash(key), duration.String()); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return &media.GeneratedFileCleanup{GeneratedFile: file, LeaseKey: key}, nil
	}
	return nil, tx.Commit(ctx)
}

func generatedFileHasHistoricalReference(ctx context.Context, tx pgx.Tx, file media.GeneratedFile) (bool, error) {
	query := `SELECT document FROM editor_documents UNION ALL SELECT document FROM editor_revisions
		UNION ALL SELECT snapshot FROM library_character_versions UNION ALL SELECT snapshot FROM publications
		UNION ALL SELECT document FROM document_export_requests`
	exists, err := creativeTableExists(ctx, tx, "card_theme_versions")
	if err != nil {
		return false, err
	}
	if exists {
		query += ` UNION ALL SELECT snapshot FROM card_theme_versions`
	}
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return false, err
		}
		var value any
		if err := json.Unmarshal(body, &value); err != nil {
			return false, err
		}
		if media.ReferencesAsset(value, media.Asset{ID: file.ResourceID, URL: file.URL}) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func generatedFileReferences(payload []byte, file media.GeneratedFile) ([]media.Reference, error) {
	if file.Kind != "artifact" {
		return media.FindSnapshotReferences(payload, media.Asset{ID: file.ResourceID, URL: file.URL})
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(payload, &state); err != nil {
		return nil, err
	}
	var jobs map[string]map[string]any
	if len(state["jobsById"]) > 0 && string(state["jobsById"]) != "null" {
		if err := json.Unmarshal(state["jobsById"], &jobs); err != nil {
			return nil, err
		}
	}
	for _, job := range jobs {
		if job["status"] != "succeeded" {
			continue
		}
		output, _ := job["output"].(map[string]any)
		artifact, _ := output["artifact"].(map[string]any)
		if artifact["id"] == file.ResourceID {
			// 已完成任务保留原下载回执；正文、输入和其他输出的实际引用仍须保护文件。
			delete(output, "artifact")
		}
	}
	if jobs != nil {
		body, err := json.Marshal(jobs)
		if err != nil {
			return nil, err
		}
		state["jobsById"] = body
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	return media.FindSnapshotReferences(encoded, media.Asset{ID: file.ResourceID, URL: file.URL})
}

func (s *StateStore) FinishGeneratedFileCleanup(ctx context.Context, file media.GeneratedFileCleanup, failure string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true)`); err != nil {
		return err
	}
	status := "deleted"
	if failure != "" {
		status = "committed"
	}
	command, err := tx.Exec(ctx, `UPDATE generated_file_intents SET status=$3,last_error=$4,lease_hash='',lease_expires_at=NULL,
		available_at=clock_timestamp()+interval '30 seconds',completed_at=CASE WHEN $3='deleted' THEN clock_timestamp() ELSE completed_at END
		WHERE storage_key=$1 AND status='deleting' AND lease_hash=$2 AND lease_expires_at>clock_timestamp()`, file.StorageKey, generatedFileLeaseHash(file.LeaseKey), status, failure)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("generated file cleanup lease lost")
	}
	return tx.Commit(ctx)
}
