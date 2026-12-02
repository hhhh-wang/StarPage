package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func (s *Service) orgMemberCommands() identity.OrgMemberCommands {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repository, _ := s.identityStore.(identity.OrgMemberCommands)
	return repository
}

func (s *Service) institutionCommands() education.InstitutionCommands {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repository, _ := s.educationStore.(education.InstitutionCommands)
	return repository
}

func memberCommandView(value *identity.MemberProfile) *OrgMemberView {
	if value == nil {
		return nil
	}
	return &OrgMemberView{Member: value.Member, User: value.User}
}

func (s *Service) CreateOrgMemberContext(ctx context.Context, actor identity.Actor, input CreateOrgMemberInput) (*OrgMemberView, error) {
	if repository := s.orgMemberCommands(); repository != nil {
		value, err := runDomainCommand(s, ctx, "机构成员创建尚未确认，请先查询原请求", func() (*identity.MemberProfile, error) {
			return repository.CreateOrgMemberCommand(ctx, actor, input)
		})
		return memberCommandView(value), err
	}
	return s.createOrgMemberMemory(actor, input)
}

func (s *Service) ImportOrgMembersContext(ctx context.Context, actor identity.Actor, inputs []CreateOrgMemberInput) (*identity.OrgMemberImportResult, error) {
	if repository := s.orgMemberCommands(); repository != nil {
		return runDomainCommand(s, ctx, "机构成员导入尚未确认，请按原行请求核对", func() (*identity.OrgMemberImportResult, error) {
			return repository.ImportOrgMembersCommand(ctx, actor, inputs)
		})
	}
	if err := s.RequireOrgPermission(actor, "members.write"); err != nil {
		return nil, err
	}
	created, failed := s.importOrgMembersMemory(actor, inputs)
	result := &identity.OrgMemberImportResult{Created: make([]identity.MemberProfile, 0, len(created)), Failed: failed}
	for _, value := range created {
		result.Created = append(result.Created, identity.MemberProfile{Member: value.Member, User: value.User})
	}
	return result, nil
}

func (s *Service) SetOrgMemberStatusContext(ctx context.Context, actor identity.Actor, memberID string, input identity.OrgMemberStatusInput) (*OrgMemberView, error) {
	if repository := s.orgMemberCommands(); repository != nil {
		value, err := runDomainCommand(s, ctx, "机构成员状态尚未确认，请查询原请求和当前成员", func() (*identity.MemberProfile, error) {
			return repository.SetOrgMemberStatusCommand(ctx, actor, memberID, input)
		})
		return memberCommandView(value), err
	}
	return s.setOrgMemberStatusMemory(ctx, actor, memberID, input)
}

func (s *Service) UpdateOrgMemberGuardianContext(ctx context.Context, actor identity.Actor, memberID string, input UpdateOrgGuardianInput) (*OrgMemberView, error) {
	if repository := s.orgMemberCommands(); repository != nil {
		value, err := runDomainCommand(s, ctx, "监护资料更新尚未确认，请先核对原请求", func() (*identity.MemberProfile, error) {
			return repository.UpdateOrgMemberGuardianCommand(ctx, actor, memberID, input)
		})
		return memberCommandView(value), err
	}
	return s.updateOrgMemberGuardianMemory(ctx, actor, memberID, input)
}

func (s *Service) OrgMemberCommandResultContext(ctx context.Context, actor identity.Actor, key string) (*OrgMemberView, error) {
	if repository, ok := s.identityRepository().(identity.OrgMemberCommandResults); ok {
		value, err := repository.LoadOrgMemberCommandResult(ctx, actor, key)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return memberCommandView(value), nil
	}
	return s.orgMemberCommandResultMemory(actor, key)
}

func (s *Service) CreateOrgClassContext(ctx context.Context, actor identity.Actor, input CreateClassInput) (*education.ClassGroup, error) {
	if repository := s.institutionCommands(); repository != nil {
		return runDomainCommand(s, ctx, "班级创建尚未确认，请先查询原请求", func() (*education.ClassGroup, error) {
			return repository.CreateInstitutionClass(ctx, actor, input)
		})
	}
	return s.createOrgClassMemory(actor, input)
}

func (s *Service) CreateOrgAssignmentContext(ctx context.Context, actor identity.Actor, input CreateAssignmentInput) (*education.Assignment, error) {
	if repository := s.institutionCommands(); repository != nil {
		return runDomainCommand(s, ctx, "作业创建尚未确认，请先查询原请求", func() (*education.Assignment, error) {
			return repository.CreateInstitutionAssignment(ctx, actor, input)
		})
	}
	return s.createOrgAssignmentMemory(actor, input)
}

func (s *Service) SetLessonCompletionContext(ctx context.Context, actor identity.Actor, courseID, lessonID string, completed bool) (*CourseLearningProgress, error) {
	if repository := s.institutionCommands(); repository != nil {
		return runDomainCommand(s, ctx, "课时进度暂未确认，请先读取当前进度", func() (*education.LearningProgress, error) {
			return repository.SetLessonCompletion(ctx, actor, courseID, lessonID, completed)
		})
	}
	return s.setCourseLessonCompletion(actor.UserID, courseID, lessonID, completed)
}

func (s *Service) SubmitAssignmentContext(ctx context.Context, actor identity.Actor, assignmentID string, input StudentSubmissionInput) (*education.AssignmentSubmission, error) {
	if repository := s.institutionCommands(); repository != nil {
		return runDomainCommand(s, ctx, "作业提交尚未确认，请先查询当前提交", func() (*education.AssignmentSubmission, error) {
			return repository.SubmitInstitutionAssignment(ctx, actor, assignmentID, input)
		})
	}
	return s.submitAssignmentMemory(actor.UserID, assignmentID, input)
}

func (s *Service) ReviewAssignmentSubmissionContext(ctx context.Context, actor identity.Actor, submissionID string, input ReviewSubmissionInput) (*education.AssignmentSubmission, error) {
	if repository := s.institutionCommands(); repository != nil {
		return runDomainCommand(s, ctx, "作业点评尚未确认，请查询原请求与当前提交", func() (*education.AssignmentSubmission, error) {
			return repository.ReviewInstitutionSubmission(ctx, actor, submissionID, input)
		})
	}
	return s.reviewInstitutionSubmissionMemory(ctx, actor, submissionID, input)
}

func (s *Service) SetInstitutionFeaturedWorkContext(ctx context.Context, actor identity.Actor, workID string, input OrgFeaturedWorkInput, active bool) (*education.OrgFeaturedWork, error) {
	if repository := s.institutionCommands(); repository != nil {
		return runDomainCommand(s, ctx, "机构推荐操作尚未确认，请查询原请求", func() (*education.OrgFeaturedWork, error) {
			return repository.SetInstitutionFeaturedWork(ctx, actor, workID, input, active)
		})
	}
	return s.setInstitutionFeaturedMemory(ctx, actor, workID, input, active)
}

func (s *Service) UpdateOrgSettingsContext(ctx context.Context, actor identity.Actor, input UpdateOrgSettingsInput) (*identity.Organization, error) {
	if repository := s.institutionCommands(); repository != nil {
		return runDomainCommand(s, ctx, "机构设置保存尚未确认，请核对原请求与当前设置", func() (*identity.Organization, error) {
			return repository.UpdateInstitutionSettings(ctx, actor, input)
		})
	}
	return s.updateInstitutionSettingsMemory(ctx, actor, input)
}
