package app

import "github.com/hhhh-wang/starpage/internal/identity"

func (s *Service) orgClassStudentCountLocked(organizationID, classID string) int {
	students := map[string]bool{}
	for _, member := range s.orgMembers {
		if member == nil || member.OrganizationID != organizationID || member.Status != identity.StatusActive || member.Role != identity.RoleStudent || !containsString(member.ClassIDs, classID) {
			continue
		}
		user := s.users[member.UserID]
		if user != nil && user.OrganizationID == organizationID && user.Role == identity.RoleStudent && user.Status == identity.StatusActive {
			students[user.ID] = true
		}
	}
	return len(students)
}

func (s *Service) refreshOrgClassCountsLocked(organizationID string) {
	for _, class := range s.classes {
		if class != nil && class.OrganizationID == organizationID {
			class.StudentCount = s.orgClassStudentCountLocked(organizationID, class.ID)
		}
	}
}
