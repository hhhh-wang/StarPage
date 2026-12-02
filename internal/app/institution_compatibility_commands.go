package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func institutionCompatibilityContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

func (s *Service) CreateOrgMember(actor identity.Actor, input CreateOrgMemberInput) (*OrgMemberView, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.CreateOrgMemberContext(ctx, actor, input)
}

func (s *Service) ImportOrgMembers(actor identity.Actor, inputs []CreateOrgMemberInput) ([]OrgMemberView, []string) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	result, err := s.ImportOrgMembersContext(ctx, actor, inputs)
	if err != nil {
		return nil, []string{err.Error()}
	}
	if result == nil {
		return nil, nil
	}
	created := make([]OrgMemberView, 0, len(result.Created))
	for _, value := range result.Created {
		created = append(created, OrgMemberView{Member: value.Member, User: value.User})
	}
	return created, result.Failed
}

func (s *Service) SetOrgMemberStatus(actor identity.Actor, memberID, status, expectedStatus string) (*OrgMemberView, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.SetOrgMemberStatusContext(ctx, actor, memberID, identity.OrgMemberStatusInput{Status: status, ExpectedStatus: expectedStatus})
}

func (s *Service) UpdateOrgMemberGuardian(actor identity.Actor, memberID string, input UpdateOrgGuardianInput) (*OrgMemberView, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.UpdateOrgMemberGuardianContext(ctx, actor, memberID, input)
}

func (s *Service) CreateOrgClass(actor identity.Actor, input CreateClassInput) (*education.ClassGroup, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.CreateOrgClassContext(ctx, actor, input)
}

func (s *Service) CreateOrgAssignment(actor identity.Actor, input CreateAssignmentInput) (*education.Assignment, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.CreateOrgAssignmentContext(ctx, actor, input)
}

func (s *Service) SubmitAssignment(userID, assignmentID string, input StudentSubmissionInput) (*education.AssignmentSubmission, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.SubmitAssignmentContext(ctx, identity.Actor{UserID: userID}, assignmentID, input)
}

func (s *Service) ReviewAssignmentSubmission(actor identity.Actor, submissionID string, input ReviewSubmissionInput) (*education.AssignmentSubmission, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.ReviewAssignmentSubmissionContext(ctx, actor, submissionID, input)
}

func (s *Service) FeatureOrgWork(actor identity.Actor, workID string, input OrgFeaturedWorkInput) (*education.OrgFeaturedWork, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.SetInstitutionFeaturedWorkContext(ctx, actor, workID, input, true)
}

func (s *Service) UnfeatureOrgWork(actor identity.Actor, workID string) error {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	_, err := s.SetInstitutionFeaturedWorkContext(ctx, actor, workID, OrgFeaturedWorkInput{}, false)
	return err
}

func (s *Service) UpdateOrgSettings(actor identity.Actor, input UpdateOrgSettingsInput) (*identity.Organization, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.UpdateOrgSettingsContext(ctx, actor, input)
}

func (s *Service) UpsertOrgCourse(actor identity.Actor, courseID string, input OrgCourseInput) (*education.Course, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.UpsertOrgCourseContext(ctx, actor, courseID, input)
}

func (s *Service) UpsertOrgTemplate(actor identity.Actor, templateID string, input OrgTemplateInput) (*education.OrgTemplate, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.UpsertOrgTemplateContext(ctx, actor, templateID, input)
}

func (s *Service) UseOrgTemplateWithKey(actor identity.Actor, templateID, requestKey string) (*education.OrgTemplate, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.UseOrgTemplateWithKeyContext(ctx, actor, templateID, requestKey)
}

func (s *Service) UpsertOrgExhibition(actor identity.Actor, exhibitionID string, input OrgExhibitionInput) (*education.OrgExhibition, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	return s.UpsertOrgExhibitionContext(ctx, actor, exhibitionID, input)
}

func (s *Service) DeleteOrgExhibition(actor identity.Actor, exhibitionID string) error {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	_, err := s.DeleteOrgExhibitionContext(ctx, actor, exhibitionID, education.InstitutionExhibitionDeleteInput{})
	return err
}

func (s *Service) OrgAllocatePoints(actor identity.Actor, input OrgAllocatePointsInput) (map[string]any, error) {
	ctx, cancel := institutionCompatibilityContext()
	defer cancel()
	value, err := s.OrgAllocatePointsContext(ctx, actor, input)
	if err != nil {
		return nil, err
	}
	return orgQuotaLegacyMap(&value.Quota), nil
}
