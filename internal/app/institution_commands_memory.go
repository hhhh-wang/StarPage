package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) institutionMemoryCommand(ctx context.Context, actor identity.Actor, key, kind string, input any, execute func() (any, error)) (json.RawMessage, error) {
	if s.currentStateMutation(ctx) == nil {
		release, err := s.acquireStateMutation(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if key == "" {
		value, err := execute()
		if err != nil {
			return nil, err
		}
		return json.Marshal(value)
	}
	digest, err := orgInputDigest(education.InstitutionCommandDigest{Kind: kind, Input: input})
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	current, err := s.orgActorLocked(actor, orgadmin.OperationPermission(kind))
	if err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	if err := s.currentInstitutionSessionLocked(current); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	original, err := s.orgOperationLocked(current, key, kind, digest)
	if err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	if original != nil && len(original.Result) > 0 {
		if err := s.verifyInstitutionMemoryReceiptLocked(current, original); err != nil {
			s.mu.RUnlock()
			return nil, err
		}
		body := append(json.RawMessage(nil), original.Result...)
		s.mu.RUnlock()
		return body, nil
	}
	s.mu.RUnlock()
	value, err := execute()
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(value)
	if err != nil {
		return nil, apperr.Internal("机构原结果无法编码")
	}
	resourceID, userID := "", ""
	switch value := value.(type) {
	case *OrgMemberView:
		resourceID, userID = value.Member.ID, value.User.ID
	case *education.AssignmentSubmission:
		resourceID, userID = value.ID, value.StudentID
	case *education.OrgFeaturedWork:
		resourceID = value.WorkID
	case *education.Course:
		resourceID = value.ID
	case *education.OrgTemplate:
		resourceID = value.ID
	case *identity.Organization:
		resourceID = value.ID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordOrgOperationLocked(current, key, kind, digest, resourceID, userID, 0)
	s.orgOperations[orgOperationKey(current, key)].Result = append(json.RawMessage(nil), body...)
	return body, nil
}

func decodeInstitutionMemoryResult[T any](body json.RawMessage, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, apperr.ServiceUnavailable("机构原结果暂时无法读取")
	}
	return &value, nil
}

func (s *Service) setOrgMemberStatusMemory(ctx context.Context, actor identity.Actor, memberID string, input identity.OrgMemberStatusInput) (*OrgMemberView, error) {
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	body, err := s.institutionMemoryCommand(ctx, actor, input.RequestKey, "member.status", struct {
		MemberID string
		Input    identity.OrgMemberStatusInput
	}{memberID, input}, func() (any, error) {
		return s.setOrgMemberStatusLegacyMemory(actor, memberID, input.Status, input.ExpectedStatus)
	})
	return decodeInstitutionMemoryResult[OrgMemberView](body, err)
}

func (s *Service) updateOrgMemberGuardianMemory(ctx context.Context, actor identity.Actor, memberID string, input UpdateOrgGuardianInput) (*OrgMemberView, error) {
	var err error
	input, err = identity.NormalizeOrgGuardianInput(input, true)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	body, err := s.institutionMemoryCommand(ctx, actor, input.RequestKey, "member.guardian", struct {
		MemberID string
		Input    UpdateOrgGuardianInput
	}{memberID, input}, func() (any, error) {
		return s.updateOrgMemberGuardianLegacyMemory(actor, memberID, input)
	})
	return decodeInstitutionMemoryResult[OrgMemberView](body, err)
}

func (s *Service) orgMemberCommandResultMemory(actor identity.Actor, key string) (*OrgMemberView, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err = s.orgActorLocked(actor, "members.write")
	if err != nil {
		return nil, err
	}
	if err := s.currentInstitutionSessionLocked(actor); err != nil {
		return nil, err
	}
	original := s.orgOperations[orgOperationKey(actor, key)]
	if original == nil {
		return nil, apperr.NotFound("尚未找到该成员操作，请继续核对")
	}
	if original.Kind != "member.create" && original.Kind != "member.status" && original.Kind != "member.guardian" {
		return nil, apperr.Forbidden("原请求不属于成员操作")
	}
	member := s.orgMembers[original.ResourceID]
	if member == nil || member.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("原成员当前不可读")
	}
	user := s.users[member.UserID]
	if user == nil || user.OrganizationID != actor.OrganizationID {
		return nil, apperr.NotFound("原成员账号当前不可读")
	}
	if original.Kind == "member.create" {
		return &OrgMemberView{Member: copyValue(*member), User: copyValue(*user)}, nil
	}
	return decodeInstitutionMemoryResult[OrgMemberView](original.Result, nil)
}

func (s *Service) reviewInstitutionSubmissionMemory(ctx context.Context, actor identity.Actor, submissionID string, input ReviewSubmissionInput) (*education.AssignmentSubmission, error) {
	input.Feedback = strings.TrimSpace(input.Feedback)
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	body, err := s.institutionMemoryCommand(ctx, actor, input.RequestKey, "assignment.review", education.InstitutionReviewDigestInput{SubmissionID: submissionID, Input: input}, func() (any, error) {
		return s.reviewAssignmentSubmissionMemory(actor, submissionID, input)
	})
	return decodeInstitutionMemoryResult[education.AssignmentSubmission](body, err)
}

func (s *Service) setInstitutionFeaturedMemory(ctx context.Context, actor identity.Actor, workID string, input OrgFeaturedWorkInput, active bool) (*education.OrgFeaturedWork, error) {
	kind := "featured.set"
	if !active {
		kind = "featured.remove"
	} else {
		var err error
		input, err = education.NormalizeInstitutionFeatured(input)
		if err != nil {
			return nil, err
		}
	}
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	body, err := s.institutionMemoryCommand(ctx, actor, input.RequestKey, kind, education.InstitutionFeaturedDigestInput{WorkID: workID, Input: input, Active: active}, func() (any, error) {
		if active {
			return s.featureOrgWorkMemory(actor, workID, input)
		}
		if err := s.unfeatureOrgWorkMemory(actor, workID); err != nil {
			return nil, err
		}
		return &education.OrgFeaturedWork{WorkID: workID, OrganizationID: actor.OrganizationID}, nil
	})
	return decodeInstitutionMemoryResult[education.OrgFeaturedWork](body, err)
}

func (s *Service) updateInstitutionSettingsMemory(ctx context.Context, actor identity.Actor, input UpdateOrgSettingsInput) (*identity.Organization, error) {
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	body, err := s.institutionMemoryCommand(ctx, actor, input.RequestKey, "settings.update", input, func() (any, error) {
		return s.updateOrgSettingsMemory(actor, input)
	})
	return decodeInstitutionMemoryResult[identity.Organization](body, err)
}

func (s *Service) currentInstitutionSessionLocked(actor identity.Actor) error {
	if actor.TokenID == "" {
		return nil
	}
	now := time.Now().UTC()
	if expiry, exists := s.revokedTokens[actor.TokenID]; exists && expiry.After(now) {
		return apperr.Unauthorized("机构会话已失效，请重新登录")
	}
	for _, record := range s.sessionsByID {
		if record.AccessJTI != actor.TokenID || record.OrganizationID != actor.OrganizationID || record.RevokedAt != nil || !record.ExpiresAt.After(now) {
			continue
		}
		if actor.AdminID != "" && record.OrgAdminID == actor.AdminID || actor.AdminID == "" && actor.UserID != "" && record.UserID == actor.UserID {
			return nil
		}
	}
	return apperr.Unauthorized("机构会话已失效，请重新登录")
}

func (s *Service) verifyInstitutionMemoryReceiptLocked(actor identity.Actor, original *orgadmin.StoredOperation) error {
	if actor.Role != identity.RoleTeacher {
		return nil
	}
	classID := ""
	if original.Kind == "assignment.review" {
		submission := s.assignmentSubmissions[original.ResourceID]
		if submission == nil || submission.OrganizationID != actor.OrganizationID {
			return apperr.NotFound("原作业提交当前不可读")
		}
		assignment := s.assignments[submission.AssignmentID]
		if assignment == nil || assignment.OrganizationID != actor.OrganizationID || assignment.ClassID != submission.ClassID {
			return apperr.NotFound("原作业当前不可读")
		}
		classID = assignment.ClassID
	} else if original.Kind == "assignment.create" {
		assignment := s.assignments[original.ResourceID]
		if assignment == nil || assignment.OrganizationID != actor.OrganizationID {
			return apperr.NotFound("原作业当前不可读")
		}
		classID = assignment.ClassID
	}
	if classID != "" && !s.teacherClassIDsLocked(actor)[classID] {
		return apperr.Forbidden("只能核对当前负责班级的作业操作")
	}
	return nil
}
