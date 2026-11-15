package app

import (
	"context"
	"errors"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Service) SaveDocumentContext(ctx context.Context, actor identity.Actor, workID string, input editor.Document) (*editor.SaveResult, error) {
	s.mu.RLock()
	repository, direct := s.documentStore.(editor.DocumentCommandRepository)
	s.mu.RUnlock()
	if !direct {
		return s.SaveDocument(actor.UserID, workID, input)
	}
	return runEditorDomainCommand(s, ctx, func() (*editor.SaveResult, error) {
		return repository.SaveDocumentCommand(ctx, actor, workID, input)
	})
}

func runEditorDomainCommand[T any](s *Service, ctx context.Context, execute func() (*T, error)) (*T, error) {
	return runDomainCommand(s, ctx, "编辑操作失败，本地版本未推进，请稍后重试", execute)
}

func runDomainCommand[T any](s *Service, ctx context.Context, failureMessage string, execute func() (*T, error)) (*T, error) {
	if s.currentStateMutation(ctx) == nil {
		release, err := s.acquireStateMutation(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	s.mu.RLock()
	blocked := s.stateCommitUnconfirmed || s.stateConflict || s.pendingKnownRollback
	dirty := s.dirty
	s.mu.RUnlock()
	if blocked {
		return nil, apperr.CommitUnconfirmed()
	}
	if dirty {
		if err := s.Persist(ctx); err != nil {
			return nil, apperr.CommitUnconfirmed()
		}
	}
	if scope := s.currentStateMutation(ctx); scope != nil {
		scope.command.Store(true)
	}
	result, err := execute()
	if err != nil {
		var unknown *database.StateCommitUnconfirmedError
		var conflict *editor.RevisionConflictError
		var validation *editor.ValidationError
		var business *apperr.Error
		var transaction *pgconn.PgError
		switch {
		case errors.As(err, &unknown):
			s.mu.Lock()
			s.stateCommitUnconfirmed = true
			s.pendingState, s.pendingReceipt = nil, nil
			s.mu.Unlock()
			return nil, apperr.CommitUnconfirmed()
		case errors.As(err, &conflict):
			return nil, apperr.Conflict(conflict.Error())
		case errors.As(err, &validation):
			return nil, apperr.BadRequest(validation.Error())
		case errors.As(err, &business):
			return nil, err
		case errors.Is(err, database.ErrWorkerLeaseLost):
			return nil, apperr.WithCause(apperr.Conflict("任务租约已失效，请重新认领后执行"), err)
		case errors.As(err, &transaction) && transaction.Code == "40001":
			return nil, apperr.Conflict("文档或当前权限在提交时发生变化，请查询后重试")
		default:
			return nil, apperr.ServiceUnavailable(failureMessage)
		}
	}
	if err := s.refreshCommittedState(ctx); err != nil {
		s.mu.Lock()
		s.stateConflict, s.pendingKnownRollback = true, true
		s.mu.Unlock()
	}
	return result, nil
}
