package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func (s *Service) memoryEditorCommand(userID string, input editor.MutationInput) (*editor.CommandResult, error) {
	options, err := editor.NormalizeCommandOptions(input.Options)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.Options = options
	if input.Page != nil {
		input.Page.RequestKey = options.RequestKey
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, apperr.BadRequest("编辑操作包含不可保存的数据")
	}
	hash := sha256.Sum256(body)
	digest := hex.EncodeToString(hash[:])
	key := options.RequestKey
	if key == "" {
		key = idgen.New("edit")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work, err := s.currentWorkLocked(userID, input.WorkID)
	if err != nil {
		return nil, err
	}
	if s.stateConflict || s.stateCommitUnconfirmed || s.pendingKnownRollback {
		return nil, apperr.CommitUnconfirmed()
	}
	if old, exists := s.editorCommands[userID+":"+key]; exists {
		if old.WorkID != input.WorkID || old.Operation != input.Operation || old.Digest != digest {
			return nil, apperr.Conflict("原请求标识已用于其他编辑操作，请查询原结果")
		}
		result := copyValue(old.CommandResult)
		return &result, nil
	}
	current := s.documents[work.ID]
	if current == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	if err := editor.CheckCommandRevision(*current, options); err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	prior := current.UpdatedAt
	if work.UpdatedAt.After(prior) {
		prior = work.UpdatedAt
	}
	policy := editor.SavePolicy{PageLimit: s.pageLimitLocked(userID), FallbackTitle: work.Title, Now: timestamp.Next(prior, time.Now().UTC()), NewID: idgen.New}
	result := editor.CommandResult{RequestKey: key, WorkID: work.ID, Operation: input.Operation, CommittedAt: policy.Now}
	var document editor.Document
	var history editor.Revision
	replaceCurrent := input.Operation != editor.CommandCreateVersion
	switch input.Operation {
	case editor.CommandCreateVersion:
		history, err = editor.PrepareVersion(*current, editor.CreateVersionInput{Label: input.Label, ExpectedRevision: options.ExpectedRevision}, policy.Now, idgen.New)
		document = history.Document
		result.Version = &history
	case editor.CommandRestore:
		var target *editor.Revision
		for _, revision := range s.revisions[work.ID] {
			if revision.ID == input.TargetID {
				target = revision
				break
			}
		}
		if target == nil {
			return nil, apperr.NotFound("版本不存在")
		}
		document, err = editor.PrepareRestore(*current, *target, options, policy)
		history.Label = fmt.Sprintf("恢复到版本 %d", target.Revision)
	case editor.CommandAddPage:
		var page editor.Page
		document, page, err = editor.PrepareAddPage(*current, *input.Page, policy)
		result.Page = &page
		history.Label, history.Automatic = "新增页面", true
	case editor.CommandDeletePage:
		found := false
		for _, page := range current.Pages {
			found = found || page.ID == input.TargetID
		}
		if !found {
			return nil, apperr.NotFound("页面不存在")
		}
		document, err = editor.PrepareDeletePage(*current, input.TargetID, options, policy)
		result.Deleted = true
		history.Label, history.Automatic = "删除页面", true
	}
	if err != nil {
		var conflict *editor.RevisionConflictError
		if errors.As(err, &conflict) {
			return nil, apperr.Conflict(err.Error())
		}
		return nil, apperr.BadRequest(err.Error())
	}
	if replaceCurrent {
		history.ID, history.WorkID, history.Revision, history.Document, history.CreatedAt = idgen.New("rev"), work.ID, document.Revision, document, policy.Now
		result.Document = &document
		cache := copyValue(document)
		s.documents[work.ID] = &cache
		work.Title, work.PageCount, work.Ratio, work.UpdatedAt = document.Meta.Title, len(document.Pages), document.Meta.Ratio, document.UpdatedAt
	}
	historyCopy := copyValue(history)
	s.revisions[work.ID] = append(s.revisions[work.ID], &historyCopy)
	result.Revision, result.UpdatedAt = document.Revision, document.UpdatedAt
	if s.editorCommands == nil {
		s.editorCommands = map[string]editor.StoredCommand{}
	}
	s.editorCommands[userID+":"+key] = editor.StoredCommand{CommandResult: copyValue(result), OwnerID: userID, Digest: digest}
	s.markDirtyLocked()
	copy := copyValue(result)
	return &copy, nil
}
