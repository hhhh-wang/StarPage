package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func (s *Service) PublishWorkContext(ctx context.Context, actor identity.Actor, workID string, input community.PublicationOptions) (*PublishResult, error) {
	if repository, ok := s.communityStore.(community.PublicationCommands); ok {
		result, err := runEditorDomainCommand(s, ctx, func() (*community.PublicationCommandResult, error) {
			return repository.PublishWorkCommand(ctx, actor, workID, input, s.cfg.ModerationProviderURL != "" || s.moderationProvider != nil)
		})
		if err != nil {
			return nil, err
		}
		return &PublishResult{Publication: *result.Publication, Review: *result.Review, Message: result.Message, TaskID: result.TaskID}, nil
	}
	return s.publishWorkMemory(actor.UserID, workID)
}

func (s *Service) UnpublishWorkContext(ctx context.Context, actor identity.Actor, workID string, input community.PublicationOptions) error {
	if repository, ok := s.communityStore.(community.PublicationCommands); ok {
		_, err := runEditorDomainCommand(s, ctx, func() (*community.PublicationCommandResult, error) {
			return repository.UnpublishWorkCommand(ctx, actor, workID, input)
		})
		return err
	}
	return s.unpublishWorkMemory(actor.UserID, workID)
}

func (s *Service) ReviewPublicationContext(ctx context.Context, actor identity.Actor, reviewID string, approve bool, input community.ReviewInput) (*admin.ReviewItem, error) {
	if repository, ok := s.communityStore.(community.PublicationCommands); ok {
		result, err := runEditorDomainCommand(s, ctx, func() (*community.PublicationCommandResult, error) {
			return repository.ReviewPublicationCommand(ctx, actor, reviewID, approve, input)
		})
		if err != nil {
			return nil, err
		}
		return result.Review, nil
	}
	if approve {
		return s.approveReviewMemory(actor, reviewID, input)
	}
	return s.rejectReviewMemory(actor, reviewID, input)
}

func (s *Service) PublicationCommandContext(ctx context.Context, actor identity.Actor, workID, requestKey string) (*community.PublicationCommandResult, error) {
	if repository, ok := s.communityStore.(community.PublicationCommands); ok {
		value, err := repository.LoadPublicationCommand(ctx, actor, workID, requestKey)
		return value, repositoryReadError(err)
	}
	return nil, nil
}

func (s *Service) processPublicationModeration(ctx context.Context, jobID string, exhausted bool) (*ai.Job, bool, error) {
	repository, ok := s.communityStore.(community.PublicationModerationRepository)
	if !ok {
		return nil, false, nil
	}
	if err := s.RefreshCommittedState(ctx); err != nil {
		return nil, true, err
	}
	s.mu.RLock()
	job := s.jobsByID[jobID]
	internal := job != nil && job.Input["systemKind"] == "publication_moderation"
	s.mu.RUnlock()
	if !internal {
		return nil, false, nil
	}
	plan, err := runEditorDomainCommand(s, ctx, func() (*community.PublicationModerationPlan, error) {
		return repository.StartPublicationModeration(ctx, jobID)
	})
	if err != nil {
		return nil, true, err
	}
	if plan == nil {
		return nil, false, nil
	}
	if ai.IsTerminal(plan.Job.Status) {
		return &plan.Job, true, nil
	}
	var decision *ai.ModerationResult
	var providerErr error
	if !exhausted {
		upstreamCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		decision, providerErr = s.contentModerationProvider().Moderate(upstreamCtx, ai.ModerationRequest{JobID: jobID, RequestID: plan.Job.RequestID, Kind: "text", Text: plan.Text})
		cancel()
	}
	failure := ""
	if providerErr != nil {
		failure = providerErr.Error()
	}
	if exhausted {
		failure = "自动内容审核任务超过最大尝试次数"
	}
	result, err := runEditorDomainCommand(s, ctx, func() (*ai.Job, error) {
		return repository.FinishPublicationModeration(ctx, *plan, decision, failure, exhausted)
	})
	return result, true, err
}
