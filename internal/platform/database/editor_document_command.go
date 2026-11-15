package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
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
		current, err := loadCommandDocument(ctx, tx, workID)
		if err != nil {
			return nil, err
		}
		policy, err := editorCommandPolicy(ctx, tx, user, work, current)
		if err != nil {
			return nil, err
		}
		document, err := editor.PrepareSave(current, input, policy)
		if err != nil {
			return nil, err
		}
		history := editor.Revision{ID: idgen.New("rev"), WorkID: workID, Revision: document.Revision, Document: document, Label: "自动保存", Automatic: true, CreatedAt: policy.Now}
		patches, err := commitEditorDocumentChange(ctx, tx, user, work, document, history, true)
		if err != nil {
			return nil, err
		}
		result = &editor.SaveResult{Revision: document.Revision, UpdatedAt: policy.Now}
		if err := insertEditorReceipt(ctx, tx, &editor.SaveReceipt{WorkID: workID, OwnerID: user.ID, RequestKey: key, Result: *result}); err != nil {
			return nil, err
		}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
			return nil, err
		}
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
