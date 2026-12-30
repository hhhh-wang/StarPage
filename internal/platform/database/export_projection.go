package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
)

type exportProjection struct {
	identityProjection
	Sources      map[string]editor.ExportSource `json:"exportSources"`
	VideoSources map[string]video.ExportSource  `json:"videoExportSources"`
	Jobs         map[string]*ai.Job             `json:"jobsById"`
	Artifacts    map[string]media.Artifact      `json:"artifacts"`
	Hashes       map[string]string              `json:"artifactHashes"`
}

func syncExportProjection(ctx context.Context, tx pgx.Tx, payload []byte) error {
	var current exportProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	if err := syncVideoExports(ctx, tx, current); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Sources) {
		source := current.Sources[id]
		if source.JobID != id || source.SchemaVersion != 1 || source.Document.WorkID != source.WorkID {
			return errors.New("export source does not match generation task")
		}
		body, err := json.Marshal(source)
		if err != nil {
			return err
		}
		digest := sha256.Sum256(body)
		fields := map[string]any{"owner_id": source.OwnerID, "work_ref": source.WorkID, "schema_version": 1, "title": source.Title,
			"document": source.Document, "options": source.Options, "source_hash": hex.EncodeToString(digest[:]), "captured_at": source.CapturedAt}
		if exists, err := existingProjectionRowByKey(ctx, tx, "document_export_requests", "job_id", id, fields); err != nil {
			return err
		} else if exists {
			continue
		}
		job := current.Jobs[id]
		if job == nil || job.Capability != ai.CapExport || job.OwnerID != source.OwnerID || job.WorkID != source.WorkID {
			return errors.New("new export source does not match its generation task")
		}
		document, err := json.Marshal(source.Document)
		if err != nil {
			return err
		}
		options, err := json.Marshal(source.Options)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO document_export_requests(job_id,owner_id,work_ref,schema_version,title,document,options,source_hash,captured_at) VALUES($1,$2,$3,1,$4,$5::jsonb,$6::jsonb,$7,$8)`,
			id, source.OwnerID, source.WorkID, source.Title, string(document), string(options), hex.EncodeToString(digest[:]), source.CapturedAt); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Artifacts) {
		artifact := current.Artifacts[id]
		if id != artifact.ID || artifact.OwnerID == "" || path.Base(id) != id {
			return errors.New("export artifact identity is invalid")
		}
		kind := "user"
		if current.Users[artifact.OwnerID] == nil {
			if current.Admins[artifact.OwnerID] == nil {
				return errors.New("export artifact owner is invalid")
			}
			kind = "admin"
		}
		fields := map[string]any{"owner_id": artifact.OwnerID, "principal_kind": kind, "job_ref": artifact.JobID, "schema_version": 1, "metadata": artifact,
			"storage_key": path.Join("state", "artifacts", id+".bin"), "size_bytes": artifact.Size,
			"status": artifact.Status, "created_at": artifact.CreatedAt, "expires_at": artifact.ExpiresAt}
		if exists, err := existingProjectionRow(ctx, tx, "export_artifacts", id, fields); err != nil {
			return err
		} else if exists {
			var hash string
			if err := tx.QueryRow(ctx, `SELECT sha256 FROM export_artifacts WHERE id=$1`, id).Scan(&hash); err != nil {
				return err
			}
			if hash != "" && hash != current.Hashes[id] {
				return errors.New("committed export artifact hash changed")
			}
			if hash == "" && current.Hashes[id] != "" {
				if _, err := tx.Exec(ctx, `UPDATE export_artifacts SET sha256=$2 WHERE id=$1 AND sha256=''`, id, current.Hashes[id]); err != nil {
					return err
				}
			}
			continue
		}
		body, err := json.Marshal(artifact)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO export_artifacts(id,owner_id,principal_kind,job_ref,schema_version,metadata,storage_key,sha256,size_bytes,status,created_at,expires_at)
			VALUES($1,$2,$3,$4,1,$5::jsonb,$6,$7,$8,$9,$10,$11)`, id, artifact.OwnerID, kind, artifact.JobID, string(body), path.Join("state", "artifacts", id+".bin"), current.Hashes[id], artifact.Size, artifact.Status, artifact.CreatedAt, artifact.ExpiresAt); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET export_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func syncVideoExports(ctx context.Context, tx pgx.Tx, current exportProjection) error {
	for _, id := range sortedIDs(current.VideoSources) {
		source := current.VideoSources[id]
		job := current.Jobs[id]
		if source.SchemaVersion != 1 || source.JobID != id || job == nil || job.Capability != ai.CapExport ||
			job.OwnerID != source.Project.OwnerID || job.WorkID != source.Project.WorkID {
			return errors.New("video export source does not match its generation task")
		}
		body, err := json.Marshal(source)
		if err != nil {
			return err
		}
		digest := sha256.Sum256(body)
		hash := hex.EncodeToString(digest[:])
		fields := map[string]any{
			"work_id": job.WorkID, "user_id": job.OwnerID, "format": "mp4",
			"width": source.Width, "height": source.Height, "watermark": source.Watermark,
			"schema_version": 1, "project_snapshot": source, "source_hash": hash, "created_at": source.CapturedAt,
		}
		exists, err := existingProjectionRow(ctx, tx, "video_exports", id, fields)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO video_exports(
			id,work_id,user_id,format,width,height,watermark,created_at,schema_version,project_snapshot,source_hash
		) VALUES($1,$2,$3,'mp4',$4,$5,$6,$7,1,$8::jsonb,$9)`,
			id, job.WorkID, job.OwnerID, source.Width, source.Height, source.Watermark, source.CapturedAt, string(body), hash); err != nil {
			return err
		}
	}
	return nil
}
