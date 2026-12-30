package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) EnsureWriteState(ctx context.Context) error {
	s.mu.RLock()
	blocked := s.stateConflict || s.stateCommitUnconfirmed || s.pendingKnownRollback
	s.mu.RUnlock()
	if blocked {
		return apperr.CommitUnconfirmed()
	}
	if validator, ok := s.stateStore.(interface{ ValidateMutationContext(context.Context) error }); ok {
		if err := validator.ValidateMutationContext(ctx); err != nil {
			if errors.Is(err, database.ErrWorkerLeaseLost) {
				return apperr.WithCause(apperr.Conflict("任务租约已失效，请重新认领后执行"), err)
			}
			return apperr.ServiceUnavailable("任务租约暂时无法核对，请稍后重试")
		}
	}
	if store, ok := s.stateStore.(interface{ CheckRevision(context.Context) error }); ok {
		if err := store.CheckRevision(ctx); err != nil {
			if errors.Is(err, database.ErrStateConflict) {
				s.mu.Lock()
				s.stateConflict = true
				s.mu.Unlock()
			}
			return apperr.CommitUnconfirmed()
		}
	}
	return nil
}

func (s *Service) saveCommittedDocument(userID, workID string, input editor.Document) (*editor.SaveResult, error) {
	inputBody, err := json.Marshal(input)
	if err != nil {
		return nil, apperr.BadRequest("文档包含不可保存的数据")
	}
	digest := sha256.Sum256(inputBody)
	key := hex.EncodeToString(digest[:])
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	if receipt, err := s.documentStore.LoadSaveReceipt(ctx, userID, workID, key); err != nil {
		return nil, err
	} else if receipt != nil {
		return receipt, nil
	}
	if err := s.EnsureWriteState(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	current := s.documents[workID]
	if current == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	now := time.Now().UTC()
	document, err := editor.PrepareSave(*current, input, editor.SavePolicy{PageLimit: s.pageLimitLocked(userID), FallbackTitle: work.Title, Now: now, NewID: idgen.New})
	if err != nil {
		var conflict *editor.RevisionConflictError
		var validation *editor.ValidationError
		if errors.As(err, &conflict) {
			return nil, apperr.Conflict(conflict.Error())
		}
		if errors.As(err, &validation) {
			return nil, apperr.BadRequest(validation.Error())
		}
		return nil, apperr.Internal("文档无法保存")
	}
	workCopy := copyValue(*work)
	workCopy.Title = document.Meta.Title
	workCopy.PageCount = len(document.Pages)
	workCopy.Ratio = document.Meta.Ratio
	workCopy.UpdatedAt = now
	revision := &editor.Revision{ID: idgen.New("rev"), WorkID: workID, Revision: document.Revision, Document: document, Label: "自动保存", Automatic: true, CreatedAt: now}
	state, artworkBodies, artifactBodies := s.snapshotLocked()
	state.Documents = copyValue(s.documents)
	state.Documents[workID] = &document
	state.Works = copyValue(s.works)
	state.Works[workID] = &workCopy
	state.Revisions = copyValue(s.revisions)
	state.Revisions[workID] = append(state.Revisions[workID], revision)
	payload, err := json.Marshal(state)
	if err != nil {
		return nil, apperr.BadRequest("文档无法编码保存")
	}
	if s.dirty {
		if err := s.writeStateBodies(ctx, artworkBodies, artifactBodies, state); err != nil {
			return nil, apperr.ServiceUnavailable("关联文件尚未保存，请稍后重试")
		}
	}
	result := editor.SaveResult{Revision: document.Revision, UpdatedAt: now}
	if err := s.documentStore.SaveEditorState(ctx, applicationStateVersion, payload, editor.SaveReceipt{WorkID: workID, OwnerID: userID, RequestKey: key, Result: result}); err != nil {
		var unknown *database.StateCommitUnconfirmedError
		var conflict *editor.RevisionConflictError
		if errors.Is(err, database.ErrStateConflict) {
			s.stateConflict = true
			s.pendingKnownRollback = true
			return nil, apperr.Conflict("状态已在其他实例更新，本次文档尚未保存，请重新查询核对")
		}
		if errors.As(err, &unknown) {
			s.stateCommitUnconfirmed = true
			s.pendingState = append([]byte(nil), payload...)
			s.pendingReceipt = &editor.SaveReceipt{WorkID: workID, OwnerID: userID, RequestKey: key, Result: result}
			return nil, apperr.CommitUnconfirmed()
		}
		if errors.As(err, &conflict) {
			return nil, apperr.Conflict(conflict.Error())
		}
		return nil, apperr.ServiceUnavailable("文档保存失败，本地版本未推进，请稍后重试")
	}
	if s.dirty {
		s.confirmStateBodiesLocked(state, artworkBodies, artifactBodies)
	}
	s.documents[workID] = &document
	s.works[workID] = &workCopy
	s.revisions[workID] = state.Revisions[workID]
	s.dirty = false
	s.stateRev++
	return &result, nil
}

func (s *Service) BeginStateMutation(ctx context.Context) (func(), error) {
	release, err := s.acquireStateMutation(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.refreshCommittedState(ctx); err != nil {
		release()
		return nil, err
	}
	if err := s.EnsureWriteState(ctx); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func (s *Service) RefreshCommittedState(ctx context.Context) error {
	release, err := s.acquireStateMutation(ctx)
	if err != nil {
		return err
	}
	defer release()
	return s.refreshCommittedState(ctx)
}

func (s *Service) refreshCommittedState(ctx context.Context) error {
	loader, ok := s.stateStore.(interface {
		Load(context.Context) (int, []byte, error)
		CheckRevision(context.Context) error
	})
	if !ok {
		return nil
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	checkErr := loader.CheckRevision(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if checkErr == nil && !s.stateConflict && !s.stateCommitUnconfirmed && !s.pendingKnownRollback {
		return nil
	}
	if checkErr != nil && !errors.Is(checkErr, database.ErrStateConflict) {
		return apperr.ServiceUnavailable("状态暂时无法读取，请稍后重试")
	}
	if s.dirty && !s.pendingKnownRollback && !s.stateCommitUnconfirmed {
		return apperr.CommitUnconfirmed()
	}
	knownOutcome := false
	if s.stateCommitUnconfirmed {
		if resolver, ok := s.stateStore.(interface {
			ResolvePendingCommit(context.Context) (database.StateCommitResolution, error)
		}); ok {
			outcome, err := resolver.ResolvePendingCommit(ctx)
			if err != nil {
				return apperr.ServiceUnavailable("提交结果暂时无法核对，请稍后重试查询")
			}
			knownOutcome = outcome.Known
		}
	}
	version, payload, err := loader.Load(ctx)
	if err != nil || version > applicationStateVersion || len(payload) == 0 {
		s.stateConflict = true
		return apperr.ServiceUnavailable("已保存状态无法读取，请稍后重试")
	}
	var committed persistedState
	if err := json.Unmarshal(payload, &committed); err != nil {
		s.stateConflict = true
		return apperr.ServiceUnavailable("已保存状态无法读取，请稍后重试")
	}
	confirmed := !s.stateCommitUnconfirmed || knownOutcome
	if !confirmed && len(s.pendingState) > 0 {
		var pending persistedState
		if json.Unmarshal(s.pendingState, &pending) == nil {
			pending.SavedAt = committed.SavedAt
			left, _ := json.Marshal(pending)
			right, _ := json.Marshal(committed)
			confirmed = string(left) == string(right)
		}
	}
	if !confirmed && s.pendingReceipt != nil {
		receipt := s.pendingReceipt
		result, err := s.documentStore.LoadSaveReceipt(ctx, receipt.OwnerID, receipt.WorkID, receipt.RequestKey)
		confirmed = err == nil && result != nil && result.Revision == receipt.Result.Revision && result.UpdatedAt.Equal(receipt.Result.UpdatedAt.Truncate(time.Microsecond))
	}
	if err := s.applyPersistedStateMode(committed, false); err != nil {
		s.stateConflict = true
		return apperr.ServiceUnavailable("已保存状态无法恢复，请稍后重试")
	}
	s.stateConflict = false
	s.pendingKnownRollback = false
	if confirmed {
		s.stateCommitUnconfirmed = false
		s.pendingState = nil
		s.pendingReceipt = nil
	}
	return nil
}
