package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) institutionExhibitionCommands() education.InstitutionExhibitionCommands {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repository, _ := s.educationStore.(education.InstitutionExhibitionCommands)
	return repository
}

func (s *Service) UpsertOrgExhibitionContext(ctx context.Context, actor identity.Actor, id string, input OrgExhibitionInput) (*education.OrgExhibition, error) {
	var result *education.InstitutionExhibitionCommandResult
	var err error
	if repository := s.institutionExhibitionCommands(); repository != nil {
		result, err = runDomainCommand(s, ctx, "展映保存尚未确认，请先核对原请求和当前展映", func() (*education.InstitutionExhibitionCommandResult, error) {
			return repository.UpsertInstitutionExhibition(ctx, actor, id, input)
		})
	} else {
		result, err = s.upsertOrgExhibitionCommandMemory(ctx, actor, id, input)
	}
	if err != nil {
		return nil, err
	}
	expectedKind := "exhibition.update"
	if id == "" {
		expectedKind = "exhibition.create"
	}
	if result == nil || result.Exhibition == nil {
		return nil, apperr.ServiceUnavailable("展映保存结果暂时无法读取")
	}
	if err := education.ValidateInstitutionExhibitionResult(*result, actor.OrganizationID, input.RequestKey, expectedKind, result.ExhibitionID); err != nil {
		return nil, apperr.ServiceUnavailable("展映保存回执与原请求不一致")
	}
	return result.Exhibition, nil
}

func (s *Service) DeleteOrgExhibitionContext(ctx context.Context, actor identity.Actor, id string, input education.InstitutionExhibitionDeleteInput) (*education.InstitutionExhibitionCommandResult, error) {
	var result *education.InstitutionExhibitionCommandResult
	var err error
	if repository := s.institutionExhibitionCommands(); repository != nil {
		result, err = runDomainCommand(s, ctx, "展映删除尚未确认，请先核对原请求", func() (*education.InstitutionExhibitionCommandResult, error) {
			return repository.DeleteInstitutionExhibition(ctx, actor, id, input)
		})
	} else {
		result, err = s.deleteOrgExhibitionCommandMemory(ctx, actor, id, input)
	}
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, apperr.ServiceUnavailable("展映删除结果暂时无法读取")
	}
	if err := education.ValidateInstitutionExhibitionResult(*result, actor.OrganizationID, input.RequestKey, "exhibition.delete", id); err != nil {
		return nil, apperr.ServiceUnavailable("展映删除回执与原请求不一致")
	}
	return result, nil
}

func (s *Service) OrgExhibitionCommandResultContext(ctx context.Context, actor identity.Actor, key string) (*education.InstitutionExhibitionCommandResult, error) {
	if repository := s.institutionExhibitionCommands(); repository != nil {
		value, err := repository.LoadInstitutionExhibitionCommand(ctx, actor, key)
		return value, repositoryReadError(err)
	}
	return s.loadOrgExhibitionCommandMemory(ctx, actor, key)
}
