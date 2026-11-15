package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func (s *Service) applyContentModeration(ctx context.Context, actor identity.Actor, input community.ModerationCommand) (*community.ModerationCommandResult, error) {
	if repository, ok := s.communityStore.(community.ModerationCommands); ok {
		return runDomainCommand(s, ctx, "内容处置失败，状态未推进，请稍后重试", func() (*community.ModerationCommandResult, error) {
			return repository.ApplyModerationCommand(ctx, actor, input)
		})
	}
	return s.moderationCommandMemory(actor, input)
}

func (s *Service) AdminTakeDownWorkContext(ctx context.Context, actor identity.Actor, workID string, input community.WorkModerationInput) (*content.Work, error) {
	value, err := s.applyContentModeration(ctx, actor, community.ModerationCommand{Operation: "takedown", WorkID: workID, Reason: input.Reason, RequestKey: input.RequestKey, PublicationID: input.PublicationID, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return nil, err
	}
	return value.Work, nil
}

func (s *Service) AdminRestoreWorkContext(ctx context.Context, actor identity.Actor, workID string, input community.WorkModerationInput) (*content.Work, error) {
	value, err := s.applyContentModeration(ctx, actor, community.ModerationCommand{Operation: "restore", WorkID: workID, Reason: input.Note, RequestKey: input.RequestKey, PublicationID: input.PublicationID, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return nil, err
	}
	return value.Work, nil
}

func (s *Service) AdminBatchTakeDownWorksContext(ctx context.Context, actor identity.Actor, input AdminWorkBatchInput) (*AdminWorkBatchResult, error) {
	value, err := s.applyContentModeration(ctx, actor, community.ModerationCommand{Operation: "batch_takedown", IDs: input.WorkIDs, Reason: input.Reason, RequestKey: input.RequestKey})
	if err != nil {
		return nil, err
	}
	return value.Batch, nil
}

func (s *Service) AdminBatchRestoreWorksContext(ctx context.Context, actor identity.Actor, input AdminWorkBatchInput) (*AdminWorkBatchResult, error) {
	value, err := s.applyContentModeration(ctx, actor, community.ModerationCommand{Operation: "batch_restore", IDs: input.WorkIDs, Reason: input.Note, RequestKey: input.RequestKey})
	if err != nil {
		return nil, err
	}
	return value.Batch, nil
}

func (s *Service) ResolveReportContext(ctx context.Context, actor identity.Actor, reportID string, input ResolveReportInput) (*community.Report, error) {
	value, err := s.applyContentModeration(ctx, actor, community.ModerationCommand{Operation: "report", ReportID: reportID, Action: input.Action, Reason: input.Resolution, RequestKey: input.RequestKey, PublicationID: input.PublicationID, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return nil, err
	}
	return value.Report, nil
}

func (s *Service) BatchResolveReportsContext(ctx context.Context, actor identity.Actor, input BatchReportResolveInput) (*BatchReportResolveResult, error) {
	value, err := s.applyContentModeration(ctx, actor, community.ModerationCommand{Operation: "batch_report", IDs: input.ReportIDs, Action: input.Action, Reason: input.Resolution, RequestKey: input.RequestKey})
	if err != nil {
		return nil, err
	}
	return value.Batch, nil
}

func (s *Service) ModerationCommandContext(ctx context.Context, actor identity.Actor, requestKey string) (*community.ModerationCommandResult, error) {
	if repository, ok := s.communityStore.(community.ModerationCommands); ok {
		value, err := repository.LoadModerationCommand(ctx, actor, requestKey)
		return value, repositoryReadError(err)
	}
	return s.loadModerationCommandMemory(actor, requestKey)
}

func (s *Service) AdminTakeDownWork(actor identity.Actor, workID, reason string) (*content.Work, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.AdminTakeDownWorkContext(ctx, actor, workID, community.WorkModerationInput{Reason: reason})
}

func (s *Service) AdminRestoreWork(actor identity.Actor, workID, note string) (*content.Work, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.AdminRestoreWorkContext(ctx, actor, workID, community.WorkModerationInput{Note: note})
}

func (s *Service) AdminBatchTakeDownWorks(actor identity.Actor, input AdminWorkBatchInput) (*AdminWorkBatchResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.AdminBatchTakeDownWorksContext(ctx, actor, input)
}

func (s *Service) AdminBatchRestoreWorks(actor identity.Actor, input AdminWorkBatchInput) (*AdminWorkBatchResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.AdminBatchRestoreWorksContext(ctx, actor, input)
}

func (s *Service) ResolveReport(actor identity.Actor, reportID string, input ResolveReportInput) (*community.Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.ResolveReportContext(ctx, actor, reportID, input)
}

func (s *Service) BatchResolveReports(actor identity.Actor, input BatchReportResolveInput) (*BatchReportResolveResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.BatchResolveReportsContext(ctx, actor, input)
}
