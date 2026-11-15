package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ editor.MutationRepository = (*StateStore)(nil)

type editorMutation = editor.MutationInput

func (s *StateStore) CreateVersionCommand(ctx context.Context, actor identity.Actor, workID string, input editor.CreateVersionInput) (*editor.CommandResult, error) {
	return s.editorMutation(ctx, actor, editorMutation{WorkID: workID, Operation: editor.CommandCreateVersion, Label: strings.TrimSpace(input.Label), Options: editor.CommandOptions{ExpectedRevision: input.ExpectedRevision, RequestKey: input.RequestKey}})
}

func (s *StateStore) RestoreVersionCommand(ctx context.Context, actor identity.Actor, workID, versionID string, options editor.CommandOptions) (*editor.CommandResult, error) {
	return s.editorMutation(ctx, actor, editorMutation{WorkID: workID, Operation: editor.CommandRestore, TargetID: versionID, Options: options})
}

func (s *StateStore) AddPageCommand(ctx context.Context, actor identity.Actor, workID string, input editor.AddPageInput) (*editor.CommandResult, error) {
	return s.editorMutation(ctx, actor, editorMutation{WorkID: workID, Operation: editor.CommandAddPage, Page: &input, Options: editor.CommandOptions{ExpectedRevision: input.ExpectedRevision, RequestKey: input.RequestKey}})
}

func (s *StateStore) DeletePageCommand(ctx context.Context, actor identity.Actor, workID, pageID string, options editor.CommandOptions) (*editor.CommandResult, error) {
	return s.editorMutation(ctx, actor, editorMutation{WorkID: workID, Operation: editor.CommandDeletePage, TargetID: pageID, Options: options})
}

func (s *StateStore) editorMutation(ctx context.Context, actor identity.Actor, input editorMutation) (*editor.CommandResult, error) {
	options, err := editor.NormalizeCommandOptions(input.Options)
	if err != nil {
		return nil, err
	}
	input.Options = options
	if input.Page != nil {
		input.Page.RequestKey = options.RequestKey
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(body)
	digest := hex.EncodeToString(hash[:])
	key := options.RequestKey
	if key == "" {
		key = idgen.New("edit")
	}
	var result *editor.CommandResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		user, work, err := authorizeDocumentCommand(ctx, tx, actor, input.WorkID)
		if err != nil {
			return nil, err
		}
		if saved, err := loadEditorCommandReceipt(ctx, tx, user.ID, key); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.WorkID != input.WorkID || saved.Operation != input.Operation || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他编辑操作，请查询原结果")
			}
			result = &saved.CommandResult
			return nil, nil
		}
		current, err := loadCommandDocument(ctx, tx, work.ID)
		if err != nil {
			return nil, err
		}
		if err := editor.CheckCommandRevision(current, options); err != nil {
			return nil, err
		}
		policy, err := editorCommandPolicy(ctx, tx, user, work, current)
		if err != nil {
			return nil, err
		}
		var document editor.Document
		var history editor.Revision
		replaceCurrent := input.Operation != editor.CommandCreateVersion
		result = &editor.CommandResult{RequestKey: key, WorkID: work.ID, Operation: input.Operation, CommittedAt: policy.Now}
		switch input.Operation {
		case editor.CommandCreateVersion:
			history, err = editor.PrepareVersion(current, editor.CreateVersionInput{Label: input.Label, ExpectedRevision: options.ExpectedRevision}, policy.Now, idgen.New)
			document = current
			result.Version = &history
		case editor.CommandRestore:
			var target editor.Revision
			var source []byte
			err = tx.QueryRow(ctx, `SELECT id,work_id,revision,label,automatic,document,created_at FROM editor_revisions WHERE id=$1 AND work_id=$2`, input.TargetID, work.ID).Scan(&target.ID, &target.WorkID, &target.Revision, &target.Label, &target.Automatic, &source, &target.CreatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.NotFound("版本不存在")
			}
			if err == nil {
				err = json.Unmarshal(source, &target.Document)
			}
			if err == nil {
				document, err = editor.PrepareRestore(current, target, options, policy)
				history.Label = fmt.Sprintf("恢复到版本 %d", target.Revision)
			}
		case editor.CommandAddPage:
			var page editor.Page
			document, page, err = editor.PrepareAddPage(current, *input.Page, policy)
			result.Page = &page
			history.Label, history.Automatic = "新增页面", true
		case editor.CommandDeletePage:
			exists := false
			for _, page := range current.Pages {
				exists = exists || page.ID == input.TargetID
			}
			if !exists {
				return nil, apperr.NotFound("页面不存在")
			}
			document, err = editor.PrepareDeletePage(current, input.TargetID, options, policy)
			result.Deleted = true
			history.Label, history.Automatic = "删除页面", true
		default:
			return nil, errors.New("unsupported editor mutation")
		}
		if err != nil {
			return nil, err
		}
		if replaceCurrent {
			history.ID, history.WorkID, history.Revision, history.Document, history.CreatedAt = idgen.New("rev"), work.ID, document.Revision, document, policy.Now
			result.Document = &document
		}
		result.Revision, result.UpdatedAt = document.Revision, document.UpdatedAt
		patches, err := commitEditorDocumentChange(ctx, tx, user, work, document, history, replaceCurrent)
		if err != nil {
			return nil, err
		}
		stored := editor.StoredCommand{CommandResult: *result, OwnerID: user.ID, Digest: digest}
		if err := insertEditorCommandReceipt(ctx, tx, stored); err != nil {
			return nil, err
		}
		var parentValid bool
		if err := tx.QueryRow(ctx, `SELECT jsonb_typeof(COALESCE(NULLIF(payload->'editorCommands','null'::jsonb),'{}'::jsonb))='object' FROM application_state WHERE id=$1`, applicationStateID).Scan(&parentValid); err != nil {
			return nil, err
		}
		if !parentValid {
			return nil, errors.New("editor command compatibility source is invalid")
		}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
			return nil, err
		}
		return append(patches, compatibilityPatch{Path: []string{"editorCommands", user.ID + ":" + key}, Value: stored, CreateParent: true}), nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func loadEditorCommandReceipt(ctx context.Context, tx pgx.Tx, ownerID, requestKey string) (*editor.StoredCommand, error) {
	var result editor.StoredCommand
	var body []byte
	var createdAt time.Time
	err := tx.QueryRow(ctx, `SELECT owner_id,work_id,operation,input_hash,result,created_at FROM editor_command_receipts WHERE owner_id=$1 AND request_key=$2`, ownerID, requestKey).Scan(&result.OwnerID, &result.WorkID, &result.Operation, &result.Digest, &body, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var decoded editor.CommandResult
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, err
	}
	if decoded.WorkID != result.WorkID || decoded.Operation != result.Operation || decoded.RequestKey != requestKey || !createdAt.Equal(decoded.CommittedAt.Truncate(time.Microsecond)) {
		return nil, errors.New("editor command receipt result differs from its identity")
	}
	result.CommandResult = decoded
	if err := validateStoredEditorCommand(result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *StateStore) LoadEditorCommand(ctx context.Context, actor identity.Actor, workID, requestKey string) (*editor.CommandResult, error) {
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: requestKey})
	if err != nil || options.RequestKey == "" {
		return nil, apperr.BadRequest("请提供有效的原请求标识")
	}
	var result *editor.CommandResult
	err = s.readUser(ctx, actor, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_command_actor',$1,true),set_config('app.editor_command_work',$2,true)`, actor.UserID, workID); err != nil {
			return err
		}
		var work content.Work
		if err := tx.QueryRow(ctx, `SELECT id,owner_id FROM works WHERE id=$1 AND deleted_at IS NULL`, workID).Scan(&work.ID, &work.OwnerID); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("作品不存在")
		} else if err != nil {
			return err
		}
		if work.OwnerID != actor.UserID {
			return apperr.Forbidden("无权查询该作品编辑操作")
		}
		stored, err := loadEditorCommandReceipt(ctx, tx, actor.UserID, options.RequestKey)
		if err != nil {
			return err
		}
		if stored != nil {
			if stored.WorkID != workID {
				return apperr.Conflict("原请求标识属于另一作品")
			}
			result = &stored.CommandResult
		}
		return nil
	})
	return result, err
}
