package httpserver

import (
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) orgDashboard(w http.ResponseWriter, r *http.Request) {
	dashboard, err := s.service.OrgDashboardContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, dashboard)
}

func (s *server) orgMembers(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.OrgMembersContext(r.Context(), actorFrom(r), queryString(r, "role", ""), queryString(r, "q", ""))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) orgCreateMember(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateOrgMemberInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	member, appErr := s.service.CreateOrgMemberContext(r.Context(), actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, member)
}

func (s *server) orgImportMembers(w http.ResponseWriter, r *http.Request) {
	if err := s.service.RequireOrgPermission(actorFrom(r), "members.write"); err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[[]app.CreateOrgMemberInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if len(input) == 0 || len(input) > 100 {
		writeError(w, r, apperr.BadRequest("批量导入需为 1–100 行"))
		return
	}
	result, appErr := s.service.ImportOrgMembersContext(r.Context(), actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{
		"created": result.Created,
		"failed":  result.Failed,
	})
}

func (s *server) orgUpdateMemberStatus(w http.ResponseWriter, r *http.Request) {
	memberID, err := requirePathParam(r, "memberID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[identity.OrgMemberStatusInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	member, appErr := s.service.SetOrgMemberStatusContext(r.Context(), actorFrom(r), memberID, input)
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
	member, appErr := s.service.UpdateOrgMemberGuardianContext(r.Context(), actorFrom(r), memberID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, member)
}

func (s *server) orgClasses(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.OrgClassesContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) orgCreateClass(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateClassInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	class, appErr := s.service.CreateOrgClassContext(r.Context(), actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, class)
}

func (s *server) orgCourses(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.OrgCoursesContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) orgTemplates(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.OrgTemplatesContext(r.Context(), actorFrom(r), queryString(r, "q", ""), queryString(r, "status", ""))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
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
	requestKey := ""
	if r.ContentLength != 0 {
		input, decodeErr := decodeJSON[struct {
			RequestKey string `json:"requestKey"`
		}](w, r)
		if decodeErr != nil {
			writeError(w, r, decodeErr)
			return
		}
		requestKey = input.RequestKey
	}
	template, appErr := s.service.UseOrgTemplateWithKey(actorFrom(r), templateID, requestKey)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, template)
}

func (s *server) orgAssignments(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.OrgAssignmentsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) orgCreateAssignment(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateAssignmentInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	assignment, appErr := s.service.CreateOrgAssignmentContext(r.Context(), actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, assignment)
}

func (s *server) orgWorks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.service.OrgWorksContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, rows)
}

func (s *server) orgExhibitions(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.OrgExhibitionsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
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
	values, err := s.service.OrgAssetsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, values)
}

func (s *server) orgQuota(w http.ResponseWriter, r *http.Request) {
	quota, err := s.service.OrgQuotaContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, quota)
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
	body, filename, appErr := s.service.OrgLearningExportContext(r.Context(), actorFrom(r))
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "private, no-store")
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
	rows, err := s.service.OrgFeaturedWorksContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, rows)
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
	featured, appErr := s.service.SetInstitutionFeaturedWorkContext(r.Context(), actorFrom(r), workID, input, true)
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
	input := app.OrgFeaturedWorkInput{RequestKey: queryString(r, "requestKey", "")}
	if _, appErr := s.service.SetInstitutionFeaturedWorkContext(r.Context(), actorFrom(r), workID, input, false); appErr != nil {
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
	result, appErr := s.service.OrgAssignmentSubmissionsContext(r.Context(), actorFrom(r), assignmentID)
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
	input, err := decodeJSON[struct {
		Score               *int       `json:"score"`
		Feedback            string     `json:"feedback"`
		ExpectedSubmittedAt *time.Time `json:"expectedSubmittedAt"`
		ExpectedReviewedAt  *string    `json:"expectedReviewedAt"`
		RequestKey          string     `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if input.Score == nil {
		writeError(w, r, apperr.BadRequest("请填写评分，0 为有效分数"))
		return
	}
	submission, appErr := s.service.ReviewAssignmentSubmissionContext(r.Context(), actorFrom(r), submissionID, app.ReviewSubmissionInput{Score: *input.Score, Feedback: input.Feedback, ExpectedSubmittedAt: input.ExpectedSubmittedAt, ExpectedReviewedAt: input.ExpectedReviewedAt, RequestKey: input.RequestKey})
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
	organization, appErr := s.service.UpdateOrgSettingsContext(r.Context(), actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, organization)
}

func (s *server) orgAudit(w http.ResponseWriter, r *http.Request) {
	values, err := s.service.OrgAuditContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, values)
}

func (s *server) orgOperation(w http.ResponseWriter, r *http.Request) {
	if err := s.service.RequireOrgPermission(actorFrom(r), ""); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.Persist(r.Context()); err != nil {
		writeError(w, r, apperr.CommitUnconfirmed())
		return
	}
	operation, err := s.service.OrgOperationContext(r.Context(), actorFrom(r), chi.URLParam(r, "requestKey"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, operation)
}

func (s *server) orgWorkPreview(w http.ResponseWriter, r *http.Request) {
	preview, err := s.service.OrgWorkPreviewContext(r.Context(), actorFrom(r), chi.URLParam(r, "workID"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, preview)
}
