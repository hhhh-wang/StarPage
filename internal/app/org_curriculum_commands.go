package app

import (
	"context"
	"encoding/json"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) institutionCurriculumCommands() education.InstitutionCurriculumCommands {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repository, _ := s.educationStore.(education.InstitutionCurriculumCommands)
	return repository
}

func (s *Service) UpsertOrgCourseContext(ctx context.Context, actor identity.Actor, courseID string, input OrgCourseInput) (*education.Course, error) {
	if repository := s.institutionCurriculumCommands(); repository != nil {
		return runDomainCommand(s, ctx, "课程保存尚未确认，请先查询原请求和当前课程", func() (*education.Course, error) {
			return repository.UpsertInstitutionCourse(ctx, actor, courseID, input)
		})
	}
	if courseID == "" {
		return s.upsertOrgCourseMemory(actor, courseID, input)
	}
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	body, err := s.institutionMemoryCommand(ctx, actor, input.RequestKey, education.InstitutionCourseUpdate, education.InstitutionCourseDigestInput{CourseID: courseID, Input: input}, func() (any, error) {
		return s.upsertOrgCourseMemory(actor, courseID, input)
	})
	return decodeInstitutionMemoryResult[education.Course](body, err)
}

func (s *Service) UpsertOrgTemplateContext(ctx context.Context, actor identity.Actor, templateID string, input OrgTemplateInput) (*education.OrgTemplate, error) {
	if repository := s.institutionCurriculumCommands(); repository != nil {
		return runDomainCommand(s, ctx, "模板保存尚未确认，请先查询原请求和当前模板", func() (*education.OrgTemplate, error) {
			return repository.UpsertInstitutionTemplate(ctx, actor, templateID, input)
		})
	}
	if templateID == "" {
		return s.upsertOrgTemplateMemory(actor, templateID, input)
	}
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	body, err := s.institutionMemoryCommand(ctx, actor, input.RequestKey, education.InstitutionTemplateUpdate, education.InstitutionTemplateDigestInput{TemplateID: templateID, Input: input}, func() (any, error) {
		return s.upsertOrgTemplateMemory(actor, templateID, input)
	})
	return decodeInstitutionMemoryResult[education.OrgTemplate](body, err)
}

func (s *Service) UseOrgTemplateWithKeyContext(ctx context.Context, actor identity.Actor, templateID, key string) (*education.OrgTemplate, error) {
	if repository := s.institutionCurriculumCommands(); repository != nil {
		return runDomainCommand(s, ctx, "模板使用尚未确认，请查询原请求后核对使用次数", func() (*education.OrgTemplate, error) {
			return repository.UseInstitutionTemplate(ctx, actor, templateID, key)
		})
	}
	return s.useOrgTemplateMemory(actor, templateID, key)
}

func (s *Service) OrgCurriculumCommandResultContext(ctx context.Context, actor identity.Actor, key string) (*education.CurriculumCommandResult, error) {
	s.mu.RLock()
	repository, _ := s.educationStore.(education.InstitutionCurriculumCommandResults)
	s.mu.RUnlock()
	if repository != nil {
		value, err := repository.LoadInstitutionCurriculumCommandResult(ctx, actor, key)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return value, nil
	}
	return s.orgCurriculumCommandResultMemory(actor, key)
}

func (s *Service) orgCurriculumCommandResultMemory(actor identity.Actor, key string) (*education.CurriculumCommandResult, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请提供有效的原请求标识")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err = s.orgActorLocked(actor, "")
	if err != nil {
		return nil, err
	}
	original := s.orgOperations[orgOperationKey(actor, key)]
	if original == nil || education.CurriculumCommandPermission(original.Kind) == "" {
		return nil, nil
	}
	actor, err = s.orgActorLocked(actor, education.CurriculumCommandPermission(original.Kind))
	if err != nil {
		return nil, err
	}
	if err := s.verifyInstitutionMemoryReceiptLocked(actor, original); err != nil {
		return nil, err
	}
	result := &education.CurriculumCommandResult{RequestKey: key, Kind: original.Kind}
	switch original.Kind {
	case education.InstitutionCourseUpdate:
		var value education.Course
		if len(original.Result) == 0 || json.Unmarshal(original.Result, &value) != nil || value.ID != original.ResourceID || value.SchoolID != actor.OrganizationID {
			return nil, apperr.ServiceUnavailable("原课程更新结果暂时无法读取")
		}
		result.Course = &value
	case education.InstitutionTemplateUpdate:
		var value education.OrgTemplate
		if len(original.Result) == 0 || json.Unmarshal(original.Result, &value) != nil || value.ID != original.ResourceID || value.OrganizationID != actor.OrganizationID {
			return nil, apperr.ServiceUnavailable("原模板更新结果暂时无法读取")
		}
		result.Template = &value
	case education.InstitutionCourseCreate:
		value := s.courses[original.ResourceID]
		if value == nil || value.SchoolID != actor.OrganizationID {
			return nil, apperr.Conflict("原课程创建已完成，但当前记录不可读")
		}
		current := copyValue(*value)
		result.Course = &current
	case education.InstitutionTemplateCreate, education.InstitutionTemplateUse:
		value := s.orgTemplates[original.ResourceID]
		if value == nil || value.OrganizationID != actor.OrganizationID || original.Kind == education.InstitutionTemplateUse && value.Status != "published" {
			return nil, apperr.Conflict("原模板操作已完成，但当前记录不可读或未发布")
		}
		current := copyValue(*value)
		result.Template = &current
	}
	return result, nil
}
