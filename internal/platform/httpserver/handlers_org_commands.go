package httpserver

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) orgUpsertCourseCommand(w http.ResponseWriter, r *http.Request) {
	courseID := chi.URLParam(r, "courseID")
	input, err := decodeStrictJSON[app.OrgCourseInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := requireOrgCommandRequestKey(input.RequestKey); err != nil {
		writeError(w, r, err)
		return
	}
	if err := requireOrgCommandExpectedUpdatedAt(courseID, input.ExpectedUpdatedAt); err != nil {
		writeError(w, r, err)
		return
	}
	course, appErr := s.service.UpsertOrgCourseContext(r.Context(), actorFrom(r), courseID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if course == nil {
		writeError(w, r, apperr.ServiceUnavailable("课程保存结果暂时无法读取"))
		return
	}
	writeSuccess(w, r, http.StatusOK, course)
}

func (s *server) orgCurriculumCommandResult(w http.ResponseWriter, r *http.Request) {
	requestKey, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.OrgCurriculumCommandResultContext(r.Context(), actorFrom(r), requestKey)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if result == nil {
		writeError(w, r, apperr.NotFound("原课程或模板操作不存在"))
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) orgUpsertTemplateCommand(w http.ResponseWriter, r *http.Request) {
	templateID := chi.URLParam(r, "templateID")
	input, err := decodeStrictJSON[app.OrgTemplateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := requireOrgCommandRequestKey(input.RequestKey); err != nil {
		writeError(w, r, err)
		return
	}
	if err := requireOrgCommandExpectedUpdatedAt(templateID, input.ExpectedUpdatedAt); err != nil {
		writeError(w, r, err)
		return
	}
	template, appErr := s.service.UpsertOrgTemplateContext(r.Context(), actorFrom(r), templateID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if template == nil {
		writeError(w, r, apperr.ServiceUnavailable("模板保存结果暂时无法读取"))
		return
	}
	writeSuccess(w, r, http.StatusOK, template)
}

func (s *server) orgUseTemplateCommand(w http.ResponseWriter, r *http.Request) {
	templateID, err := requirePathParam(r, "templateID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	requestKey := ""
	if r.ContentLength != 0 {
		input, decodeErr := decodeStrictJSON[struct {
			RequestKey string `json:"requestKey"`
		}](w, r)
		if decodeErr != nil {
			writeError(w, r, decodeErr)
			return
		}
		requestKey = input.RequestKey
	}
	if err := requireOrgCommandRequestKey(requestKey); err != nil {
		writeError(w, r, err)
		return
	}
	template, appErr := s.service.UseOrgTemplateWithKeyContext(r.Context(), actorFrom(r), templateID, requestKey)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if template == nil {
		writeError(w, r, apperr.ServiceUnavailable("模板使用结果暂时无法读取"))
		return
	}
	writeSuccess(w, r, http.StatusOK, template)
}

func (s *server) orgUpsertExhibitionCommand(w http.ResponseWriter, r *http.Request) {
	exhibitionID := chi.URLParam(r, "exhibitionID")
	input, err := decodeStrictJSON[app.OrgExhibitionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := requireOrgCommandRequestKey(input.RequestKey); err != nil {
		writeError(w, r, err)
		return
	}
	if err := validateOrgExhibitionHTTPInput(input, exhibitionID); err != nil {
		writeError(w, r, err)
		return
	}
	exhibition, appErr := s.service.UpsertOrgExhibitionContext(r.Context(), actorFrom(r), exhibitionID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if exhibition == nil {
		writeError(w, r, apperr.ServiceUnavailable("展映保存结果暂时无法读取"))
		return
	}
	writeSuccess(w, r, http.StatusOK, exhibition)
}

func (s *server) orgDeleteExhibitionCommand(w http.ResponseWriter, r *http.Request) {
	exhibitionID, err := requirePathParam(r, "exhibitionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input := education.InstitutionExhibitionDeleteInput{}
	if r.ContentLength != 0 {
		input, err = decodeStrictJSON[education.InstitutionExhibitionDeleteInput](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	if err := requireOrgCommandRequestKey(input.RequestKey); err != nil {
		writeError(w, r, err)
		return
	}
	if input.ExpectedUpdatedAt == nil {
		writeError(w, r, apperr.BadRequest("更新或删除机构资源必须携带 expectedUpdatedAt"))
		return
	}
	result, appErr := s.service.DeleteOrgExhibitionContext(r.Context(), actorFrom(r), exhibitionID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if result == nil {
		writeError(w, r, apperr.ServiceUnavailable("展映删除结果暂时无法读取"))
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) orgExhibitionCommandResult(w http.ResponseWriter, r *http.Request) {
	requestKey, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.OrgExhibitionCommandResultContext(r.Context(), actorFrom(r), requestKey)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if result == nil {
		writeError(w, r, apperr.NotFound("原展映操作不存在"))
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func requireOrgCommandRequestKey(value string) error {
	if strings.TrimSpace(value) == "" {
		return apperr.BadRequest("机构写操作必须携带 requestKey")
	}
	return nil
}

func requireOrgCommandExpectedUpdatedAt(resourceID string, expected *time.Time) error {
	if resourceID != "" && expected == nil {
		return apperr.BadRequest("更新机构资源必须携带 expectedUpdatedAt")
	}
	return nil
}

func validateOrgExhibitionHTTPInput(input app.OrgExhibitionInput, exhibitionID string) error {
	if input.StartAt.IsZero() || input.EndAt.IsZero() {
		return apperr.BadRequest("展映开始和结束时间不能为空")
	}
	seen := make(map[string]struct{}, len(input.WorkIDs))
	for _, value := range input.WorkIDs {
		key := strings.TrimSpace(value)
		if _, exists := seen[key]; exists {
			return apperr.BadRequest("展映作品不能重复")
		}
		seen[key] = struct{}{}
	}
	return requireOrgCommandExpectedUpdatedAt(exhibitionID, input.ExpectedUpdatedAt)
}

func (s *server) orgAllocatePointsCommand(w http.ResponseWriter, r *http.Request) {
	input, err := decodeStrictJSON[app.OrgAllocatePointsInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := requireOrgCommandRequestKey(input.RequestKey); err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.OrgAllocatePointsContext(r.Context(), actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if result == nil {
		writeError(w, r, apperr.ServiceUnavailable("积分分配结果暂时无法读取"))
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) orgQuotaCommandResult(w http.ResponseWriter, r *http.Request) {
	requestKey, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.OrgQuotaCommandContext(r.Context(), actorFrom(r), requestKey)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if result == nil {
		writeError(w, r, apperr.NotFound("原积分分配操作不存在"))
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}
