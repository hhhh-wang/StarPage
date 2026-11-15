package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

var _ editor.DocumentCommandRepository = (*StateStore)(nil)

func authorizeDocumentCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, workID string) (*identity.User, *content.Work, error) {
	if actor.UserID == "" || actor.AdminID != "" {
		return nil, nil, apperr.Unauthorized("请先登录用户账号")
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, actor.UserID, ""); err != nil {
		return nil, nil, err
	}
	var subject string
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR SHARE`, actor.UserID).Scan(&subject); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperr.Unauthorized("用户不可用")
	} else if err != nil {
		return nil, nil, err
	}
	user, _, _, err := readIdentityUser(ctx, tx, actor.UserID)
	if err != nil {
		return nil, nil, err
	}
	if user.Status != identity.StatusActive || user.DeletedAt != nil {
		return nil, nil, apperr.Unauthorized("用户不可用")
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, user.ID, user.OrganizationID); err != nil {
		return nil, nil, err
	}
	if actor.TokenID != "" {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_jti',$1,true)`, actor.TokenID); err != nil {
			return nil, nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM sessions WHERE principal_kind='user' AND user_id=$1 AND access_jti=$2 FOR SHARE`, user.ID, actor.TokenID).Scan(&subject); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, apperr.Unauthorized("登录会话已失效，请重新登录")
		} else if err != nil {
			return nil, nil, err
		}
	}
	if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_command_actor',$1,true),set_config('app.editor_command_work',$2,true)`, user.ID, workID); err != nil {
		return nil, nil, err
	}
	var actualOwner string
	if err := tx.QueryRow(ctx, `SELECT owner_id FROM works WHERE id=$1 AND deleted_at IS NULL`, workID).Scan(&actualOwner); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperr.NotFound("作品不存在")
	} else if err != nil {
		return nil, nil, err
	}
	if actualOwner != user.ID {
		return nil, nil, apperr.Forbidden("无权修改该作品")
	}
	work, err := scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 AND w.owner_id=$2 AND w.deleted_at IS NULL FOR UPDATE OF w`, workID, user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperr.NotFound("作品不存在")
	}
	if err != nil {
		return nil, nil, err
	}
	return user, &work, nil
}

func (s *StateStore) SaveDocumentCommand(ctx context.Context, actor identity.Actor, workID string, input editor.Document) (*editor.SaveResult, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, &editor.ValidationError{Field: "document", Message: "文档包含不可保存的数据"}
	}
	digest := sha256.Sum256(body)
	key := hex.EncodeToString(digest[:])
	var result *editor.SaveResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		user, work, err := authorizeDocumentCommand(ctx, tx, actor, workID)
		if err != nil {
			return nil, err
		}
		var saved editor.SaveResult
		if err := tx.QueryRow(ctx, `SELECT document_revision,updated_at FROM editor_save_receipts WHERE work_id=$1 AND owner_id=$2 AND request_key=$3`, workID, user.ID, key).Scan(&saved.Revision, &saved.UpdatedAt); err == nil {
			saved.UpdatedAt = saved.UpdatedAt.UTC()
			result = &saved
			return nil, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		var documentBody []byte
		var schema int
		var revision int64
		var updatedAt time.Time
		if err := tx.QueryRow(ctx, `SELECT document,schema_version,revision,updated_at FROM editor_documents WHERE work_id=$1 FOR UPDATE`, workID).Scan(&documentBody, &schema, &revision, &updatedAt); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("编辑器文档不存在")
		} else if err != nil {
			return nil, err
		}
		var current editor.Document
		if err := json.Unmarshal(documentBody, &current); err != nil || current.WorkID != workID || current.SchemaVersion != schema || current.Revision != revision || !updatedAt.Equal(current.UpdatedAt.Truncate(time.Microsecond)) {
			return nil, errors.New("committed editor document metadata does not match its structured source")
		}
		var compatible bool
		if err := tx.QueryRow(ctx, `SELECT jsonb_typeof(payload->'works')='object' AND jsonb_typeof(payload->'documents')='object' AND jsonb_typeof(payload->'revisions')='object' AND (payload->'works') ? $2 AND (payload->'documents') ? $2 FROM application_state WHERE id=$1`, applicationStateID, workID).Scan(&compatible); err != nil || !compatible {
			if err != nil {
				return nil, err
			}
			return nil, errors.New("editor compatibility paths are unavailable")
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return nil, err
		}
		var level int
		err = tx.QueryRow(ctx, `SELECT p.level FROM subscriptions s JOIN plans p ON p.id=s.plan_id WHERE s.user_id=$1 AND s.is_current AND s.status='active' AND s.expires_at>$2 FOR SHARE OF s,p`, user.ID, now).Scan(&level)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		prior := current.UpdatedAt
		if work.UpdatedAt.After(prior) {
			prior = work.UpdatedAt
		}
		now = timestamp.Next(prior, now)
		document, err := editor.PrepareSave(current, input, editor.SavePolicy{PageLimit: billing.EditorPageLimit(level), FallbackTitle: work.Title, Now: now, NewID: idgen.New})
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, err
		}
		history := editor.Revision{ID: idgen.New("rev"), WorkID: workID, Revision: document.Revision, Document: document, Label: "自动保存", Automatic: true, CreatedAt: now}
		mediaReferences, err := prepareDocumentCommandMedia(ctx, tx, user, document)
		if err != nil {
			return nil, err
		}
		documentBody, err = json.Marshal(document)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE editor_documents SET schema_version=$2,revision=$3,document=$4::jsonb,updated_by=$5,updated_at=$6 WHERE work_id=$1`, workID, document.SchemaVersion, document.Revision, string(documentBody), user.ID, now); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,label,automatic,schema_version,document,created_by,created_at) VALUES($1,$2,$3,$4,true,$5,$6::jsonb,$7,$8)`, history.ID, workID, history.Revision, history.Label, document.SchemaVersion, string(documentBody), user.ID, now); err != nil {
			return nil, err
		}
		metadata, err := json.Marshal(timestampsFromFields(map[string]any{"updated_at": now}))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE works SET title=$2,page_count=$3,ratio=$4,updated_at=$5,source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($6::jsonb->'values')) WHERE id=$1 AND owner_id=$7`, workID, document.Meta.Title, len(document.Pages), document.Meta.Ratio, now, string(metadata), user.ID); err != nil {
			return nil, err
		}
		if err := syncDocumentCommandMedia(ctx, tx, user, workID, mediaReferences, history.ID); err != nil {
			return nil, err
		}
		work.Title, work.PageCount, work.Ratio, work.UpdatedAt = document.Meta.Title, len(document.Pages), document.Meta.Ratio, now
		result = &editor.SaveResult{Revision: document.Revision, UpdatedAt: now}
		if err := insertEditorReceipt(ctx, tx, &editor.SaveReceipt{WorkID: workID, OwnerID: user.ID, RequestKey: key, Result: *result}); err != nil {
			return nil, err
		}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
			return nil, err
		}
		return []compatibilityPatch{{Path: []string{"documents", workID}, Value: document}, {Path: []string{"works", workID}, Value: work}, {Path: []string{"revisions", workID}, Value: []editor.Revision{history}, Append: true}}, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
