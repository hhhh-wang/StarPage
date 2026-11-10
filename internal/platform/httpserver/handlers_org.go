package httpserver

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/app"
)

func (s *server) orgDashboard(w http.ResponseWriter, r *http.Request) {
	dashboard, err := s.service.OrgDashboard(actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, dashboard)
}

func (s *server) orgMembers(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgMembers(actorFrom(r), queryString(r, "role", ""), queryString(r, "q", "")))
}

func (s *server) orgCreateMember(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateOrgMemberInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	member, appErr := s.service.CreateOrgMember(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, member)
}

func (s *server) orgImportMembers(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[[]app.CreateOrgMemberInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	success, failures := s.service.ImportOrgMembers(actorFrom(r), input)
	writeSuccess(w, r, http.StatusOK, map[string]any{
		"created": success,
		"failed":  failures,
	})
}

func (s *server) orgUpdateMemberStatus(w http.ResponseWriter, r *http.Request) {
	memberID, err := requirePathParam(r, "memberID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Status string `json:"status"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	member, appErr := s.service.UpdateOrgMemberStatus(actorFrom(r), memberID, input.Status)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, member)
}

func (s *server) orgUpdateMemberGuardian(w http.ResponseWriter, r *http.Request) {
	memberID, err := requirePathParam(r, "memberID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.UpdateOrgGuardianInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	member, appErr := s.service.UpdateOrgMemberGuardian(actorFrom(r), memberID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, member)
}

func (s *server) orgClasses(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgClasses(actorFrom(r)))
}

func (s *server) orgCreateClass(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateClassInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	class, appErr := s.service.CreateOrgClass(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, class)
}

func (s *server) orgCourses(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgCourses(actorFrom(r)))
}

func (s *server) orgTemplates(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgTemplates(actorFrom(r), queryString(r, "q", ""), queryString(r, "status", "")))
}

func (s *server) orgUpsertTemplate(w http.ResponseWriter, r *http.Request) {
	templateID := chi.URLParam(r, "templateID")
	input, err := decodeJSON[app.OrgTemplateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	template, appErr := s.service.UpsertOrgTemplate(actorFrom(r), templateID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, template)
}

func (s *server) orgUseTemplate(w http.ResponseWriter, r *http.Request) {
	templateID, err := requirePathParam(r, "templateID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	template, appErr := s.service.UseOrgTemplate(actorFrom(r), templateID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, template)
}

func (s *server) orgAssignments(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgAssignments(actorFrom(r)))
}

func (s *server) orgCreateAssignment(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateAssignmentInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	assignment, appErr := s.service.CreateOrgAssignment(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, assignment)
}

func (s *server) orgWorks(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgWorks(actorFrom(r)))
}

func (s *server) orgExhibitions(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgExhibitions(actorFrom(r)))
}

func (s *server) orgUpsertExhibition(w http.ResponseWriter, r *http.Request) {
	exhibitionID := chi.URLParam(r, "exhibitionID")
	input, err := decodeJSON[app.OrgExhibitionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	exhibition, appErr := s.service.UpsertOrgExhibition(actorFrom(r), exhibitionID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, exhibition)
}

func (s *server) orgDeleteExhibition(w http.ResponseWriter, r *http.Request) {
	exhibitionID, err := requirePathParam(r, "exhibitionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteOrgExhibition(actorFrom(r), exhibitionID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) orgAssets(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgAssets(actorFrom(r)))
}

func (s *server) orgQuota(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgQuota(actorFrom(r)))
}

func (s *server) orgAllocatePoints(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.OrgAllocatePointsInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.OrgAllocatePoints(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) orgLearningExport(w http.ResponseWriter, r *http.Request) {
	body, filename, appErr := s.service.OrgLearningExport(actorFrom(r))
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *server) orgUpsertCourse(w http.ResponseWriter, r *http.Request) {
	courseID := chi.URLParam(r, "courseID")
	input, err := decodeJSON[app.OrgCourseInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	course, appErr := s.service.UpsertOrgCourse(actorFrom(r), courseID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, course)
}

func (s *server) orgFeaturedWorks(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgFeaturedWorks(actorFrom(r)))
}

func (s *server) orgFeatureWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.OrgFeaturedWorkInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	featured, appErr := s.service.FeatureOrgWork(actorFrom(r), workID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, featured)
}

func (s *server) orgUnfeatureWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.UnfeatureOrgWork(actorFrom(r), workID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) orgAssignmentSubmissions(w http.ResponseWriter, r *http.Request) {
	assignmentID, err := requirePathParam(r, "assignmentID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.OrgAssignmentSubmissions(actorFrom(r), assignmentID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) orgReviewAssignmentSubmission(w http.ResponseWriter, r *http.Request) {
	submissionID, err := requirePathParam(r, "submissionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ReviewSubmissionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	submission, appErr := s.service.ReviewAssignmentSubmission(actorFrom(r), submissionID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, submission)
}

func (s *server) orgUpdateSettings(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.UpdateOrgSettingsInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	organization, appErr := s.service.UpdateOrgSettings(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, organization)
}

func (s *server) orgAudit(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.OrgAudit(actorFrom(r)))
}
