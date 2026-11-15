package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) CreateVersionContext(ctx context.Context, actor identity.Actor, workID string, input editor.CreateVersionInput) (*editor.Revision, error) {
	if repository, direct := s.documentStore.(editor.MutationRepository); direct {
		result, err := runEditorDomainCommand(s, ctx, func() (*editor.CommandResult, error) {
			return repository.CreateVersionCommand(ctx, actor, workID, input)
		})
		if err != nil {
			return nil, err
		}
		return result.Version, nil
	}
	return s.createVersionMemory(actor.UserID, workID, input)
}

func (s *Service) RestoreVersionContext(ctx context.Context, actor identity.Actor, workID, versionID string, input editor.CommandOptions) (*editor.Document, error) {
	if repository, direct := s.documentStore.(editor.MutationRepository); direct {
		result, err := runEditorDomainCommand(s, ctx, func() (*editor.CommandResult, error) {
			return repository.RestoreVersionCommand(ctx, actor, workID, versionID, input)
		})
		if err != nil {
			return nil, err
		}
		return result.Document, nil
	}
	return s.restoreVersionMemory(actor.UserID, workID, versionID, input)
}

func (s *Service) AddPageContext(ctx context.Context, actor identity.Actor, workID string, input editor.AddPageInput) (*editor.Page, error) {
	if repository, direct := s.documentStore.(editor.MutationRepository); direct {
		result, err := runEditorDomainCommand(s, ctx, func() (*editor.CommandResult, error) { return repository.AddPageCommand(ctx, actor, workID, input) })
		if err != nil {
			return nil, err
		}
		return result.Page, nil
	}
	return s.addPageMemory(actor.UserID, workID, input)
}

func (s *Service) DeletePageContext(ctx context.Context, actor identity.Actor, workID, pageID string, input editor.CommandOptions) error {
	if repository, direct := s.documentStore.(editor.MutationRepository); direct {
		_, err := runEditorDomainCommand(s, ctx, func() (*editor.CommandResult, error) {
			return repository.DeletePageCommand(ctx, actor, workID, pageID, input)
		})
		return err
	}
	return s.deletePageMemory(actor.UserID, workID, pageID, input)
}

func (s *Service) EditorCommandContext(ctx context.Context, actor identity.Actor, workID, requestKey string) (*editor.CommandResult, error) {
	if repository, direct := s.documentStore.(editor.MutationRepository); direct {
		result, err := repository.LoadEditorCommand(ctx, actor, workID, requestKey)
		return result, repositoryReadError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.currentWorkLocked(actor.UserID, workID); err != nil {
		return nil, err
	}
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: requestKey})
	if err != nil || options.RequestKey == "" {
		return nil, apperr.BadRequest("请提供有效的原请求标识")
	}
	stored, exists := s.editorCommands[actor.UserID+":"+options.RequestKey]
	if !exists {
		return nil, nil
	}
	if stored.WorkID != workID {
		return nil, apperr.Conflict("原请求标识属于另一作品")
	}
	result := copyValue(stored.CommandResult)
	return &result, nil
}
