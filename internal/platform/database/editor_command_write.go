package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
	"github.com/jackc/pgx/v5"
)

func loadCommandDocument(ctx context.Context, tx pgx.Tx, workID string) (editor.Document, error) {
	return readCommittedEditorDocument(ctx, tx, workID, true)
}

func readCommittedEditorDocument(ctx context.Context, tx pgx.Tx, workID string, lock bool) (editor.Document, error) {
	var body []byte
	var schema int
	var revision int64
	var updatedAt time.Time
	query := `SELECT document,schema_version,revision,updated_at FROM editor_documents WHERE work_id=$1`
	if lock {
		query += ` FOR UPDATE`
	}
	err := tx.QueryRow(ctx, query, workID).Scan(&body, &schema, &revision, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return editor.Document{}, apperr.NotFound("编辑器文档不存在")
	}
	if err != nil {
		return editor.Document{}, err
	}
	var document editor.Document
	if err := json.Unmarshal(body, &document); err != nil || document.WorkID != workID || document.SchemaVersion != schema || document.Revision != revision || !updatedAt.Equal(document.UpdatedAt.Truncate(time.Microsecond)) {
		return document, errors.New("committed editor document metadata does not match its structured source")
	}
	return document, nil
}

func requireCompatibleEditorPaths(ctx context.Context, tx pgx.Tx, workID string) error {
	var compatible bool
	err := tx.QueryRow(ctx, `SELECT jsonb_typeof(payload->'works')='object' AND jsonb_typeof(payload->'documents')='object' AND jsonb_typeof(payload->'revisions')='object' AND (payload->'works') ? $2 AND (payload->'documents') ? $2 FROM application_state WHERE id=$1`, applicationStateID, workID).Scan(&compatible)
	if err != nil {
		return err
	}
	if !compatible {
		return errors.New("editor compatibility paths are unavailable")
	}
	return nil
}

func editorCommandPolicy(ctx context.Context, tx pgx.Tx, user *identity.User, work *content.Work, document editor.Document) (editor.SavePolicy, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return editor.SavePolicy{}, err
	}
	var level int
	err := tx.QueryRow(ctx, `SELECT p.level FROM subscriptions s JOIN plans p ON p.id=s.plan_id WHERE s.user_id=$1 AND s.is_current AND s.status='active' AND s.expires_at>$2 FOR SHARE OF s,p`, user.ID, now).Scan(&level)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return editor.SavePolicy{}, err
	}
	prior := document.UpdatedAt
	if work.UpdatedAt.After(prior) {
		prior = work.UpdatedAt
	}
	return editor.SavePolicy{PageLimit: billing.EditorPageLimit(level), FallbackTitle: work.Title, Now: timestamp.Next(prior, now), NewID: idgen.New}, nil
}

func commitEditorDocumentChange(ctx context.Context, tx pgx.Tx, user *identity.User, work *content.Work, document editor.Document, history editor.Revision, replaceCurrent bool) ([]compatibilityPatch, error) {
	if replaceCurrent {
		if err := requireCompatibleEditorPaths(ctx, tx, work.ID); err != nil {
			return nil, err
		}
	} else {
		var compatible bool
		if err := tx.QueryRow(ctx, `SELECT jsonb_typeof(payload->'works')='object' AND jsonb_typeof(payload->'revisions')='object' AND (payload->'works')?$2 FROM application_state WHERE id=$1`, applicationStateID, work.ID).Scan(&compatible); err != nil {
			return nil, err
		}
		if !compatible {
			return nil, errors.New("editor history compatibility paths are unavailable")
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return nil, err
	}
	references, err := prepareDocumentCommandMedia(ctx, tx, user, document)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	if replaceCurrent {
		if _, err := tx.Exec(ctx, `UPDATE editor_documents SET schema_version=$2,revision=$3,document=$4::jsonb,updated_by=$5,updated_at=$6 WHERE work_id=$1`, work.ID, document.SchemaVersion, document.Revision, string(body), user.ID, document.UpdatedAt); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,label,automatic,schema_version,document,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9)`, history.ID, work.ID, history.Revision, history.Label, history.Automatic, document.SchemaVersion, string(body), user.ID, history.CreatedAt); err != nil {
		return nil, err
	}
	patches := []compatibilityPatch{{Path: []string{"revisions", work.ID}, Value: []editor.Revision{history}, Append: true}}
	if replaceCurrent {
		metadata, err := json.Marshal(timestampsFromFields(map[string]any{"updated_at": document.UpdatedAt}))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE works SET title=$2,page_count=$3,ratio=$4,updated_at=$5,source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($6::jsonb->'values')) WHERE id=$1 AND owner_id=$7`, work.ID, document.Meta.Title, len(document.Pages), document.Meta.Ratio, document.UpdatedAt, string(metadata), user.ID); err != nil {
			return nil, err
		}
		work.Title, work.PageCount, work.Ratio, work.UpdatedAt = document.Meta.Title, len(document.Pages), document.Meta.Ratio, document.UpdatedAt
		patches = append(patches, compatibilityPatch{Path: []string{"documents", work.ID}, Value: document}, compatibilityPatch{Path: []string{"works", work.ID}, Value: work})
	}
	if err := syncDocumentCommandMedia(ctx, tx, user, work.ID, references, history.ID, replaceCurrent); err != nil {
		return nil, err
	}
	return patches, nil
}
