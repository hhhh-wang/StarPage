package httpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) getJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.GetJob(userID(r), jobID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, job)
}

func (s *server) listJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.service.ListJobs(userID(r), jobFilter(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, jobs)
}

func (s *server) cancelJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CancelJob(userID(r), jobID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, job)
}

func (s *server) retryJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var confirmed app.JobRetryConfirmation
	if r.ContentLength != 0 {
		confirmed, err = decodeStrictJSON[app.JobRetryConfirmation](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	job, err := s.service.RetryJobConfirmed(userID(r), jobID, requestID(r), confirmed)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) deleteJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.DeleteJob(userID(r), jobID); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) jobEvents(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		token = bearerToken(r)
	}
	if token == "" {
		writeError(w, r, apperr.Unauthorized("请先登录"))
		return
	}
	actor, err := s.service.VerifyUserTokenContext(r.Context(), token)
	if err != nil {
		writeError(w, r, err)
		return
	}
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.GetJob(actor.UserID, jobID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, r, apperr.Internal("当前连接不支持事件流"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	sendJobEvent(w, flusher, "progress", job)
	if isTerminalJob(job.Status) {
		sendJobEvent(w, flusher, "done", job)
		return
	}
	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.service.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		case <-ticker.C:
			job, err := s.service.GetJob(actor.UserID, jobID)
			if err != nil {
				sendJobEvent(w, flusher, "error", map[string]any{"message": err.Error()})
				return
			}
			sendJobEvent(w, flusher, "progress", job)
			if isTerminalJob(job.Status) {
				sendJobEvent(w, flusher, "done", job)
				return
			}
		}
	}
}

func sendJobEvent(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, body)
	flusher.Flush()
}

func isTerminalJob(status string) bool {
	return status == ai.JobSucceeded || status == ai.JobFailed || status == ai.JobCanceled
}

func (s *server) tools(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Tools())
}

func (s *server) tool(w http.ResponseWriter, r *http.Request) {
	toolKey, err := requirePathParam(r, "toolKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	tool, err := s.service.Tool(toolKey)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, tool)
}

func (s *server) runTool(w http.ResponseWriter, r *http.Request) {
	toolKey, err := requirePathParam(r, "toolKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	tool, err := s.service.Tool(toolKey)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if tool.Key == "voice-clone" {
		s.createVoiceClone(w, r)
		return
	}
	input, err := decodeJSON[struct {
		RequestKey   string         `json:"requestKey"`
		ExpectedCost *int64         `json:"expectedCost"`
		WorkID       string         `json:"workId"`
		Prompt       string         `json:"prompt"`
		Provider     string         `json:"provider"`
		Model        string         `json:"model"`
		Parameters   map[string]any `json:"parameters"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:    requestID(r),
		RequestKey:   input.RequestKey,
		ExpectedCost: input.ExpectedCost,
		WorkID:       input.WorkID,
		Capability:   tool.Capability,
		Tool:         tool.Key,
		Prompt:       input.Prompt,
		Provider:     input.Provider,
		Model:        input.Model,
		Parameters:   input.Parameters,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) presets(w http.ResponseWriter, r *http.Request) {
	rows, err := s.service.PresetsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, rows)
}

func (s *server) createPreset(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		Name    string `json:"name"`
		Prompt  string `json:"prompt"`
		ToolKey string `json:"toolKey"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	preset, err := s.service.CreatePresetForTool(userID(r), input.Name, input.Prompt, input.ToolKey)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, preset)
}

func (s *server) markPresetUsed(w http.ResponseWriter, r *http.Request) {
	presetID, err := requirePathParam(r, "presetID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	preset, appErr := s.service.MarkPresetUsed(userID(r), presetID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, preset)
}

func (s *server) adminOfficialPresets(w http.ResponseWriter, r *http.Request) {
	rows, err := s.service.AdminOfficialPresetsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, rows)
}

func (s *server) adminUpsertOfficialPreset(w http.ResponseWriter, r *http.Request) {
	presetID := chi.URLParam(r, "presetID")
	input, err := decodeJSON[ai.Preset](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	preset, appErr := s.service.UpsertOfficialPreset(actorFrom(r), presetID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, preset)
}

func (s *server) adminDeleteOfficialPreset(w http.ResponseWriter, r *http.Request) {
	presetID, err := requirePathParam(r, "presetID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteOfficialPreset(actorFrom(r), presetID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) voices(w http.ResponseWriter, r *http.Request) {
	options, err := s.service.VoiceOptionsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, options)
}

func (s *server) music(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.service.CreativeCatalogContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, catalog.Music)
}

func (s *server) styles(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.service.CreativeCatalogContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, catalog.Styles)
}

func (s *server) characterMotionCatalog(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.CharacterMotionCatalog())
}

func (s *server) cardThemes(w http.ResponseWriter, r *http.Request) {
	values, err := s.service.CardThemesContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, values)
}

func (s *server) createExport(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		WorkID            string `json:"workId"`
		Format            string `json:"format"`
		Resolution        string `json:"resolution"`
		Watermark         bool   `json:"watermark"`
		Bleed             bool   `json:"bleed"`
		IncludeAudio      bool   `json:"includeAudio"`
		RequestKey        string `json:"requestKey"`
		ExpectedCost      *int64 `json:"expectedCost"`
		ExpectedRevision  *int64 `json:"expectedRevision"`
		ExpectedUpdatedAt string `json:"expectedUpdatedAt"`
		NarrationAssetID  string `json:"narrationAssetId"`
		MusicAssetID      string `json:"musicAssetId"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if strings.TrimSpace(input.WorkID) == "" {
		writeError(w, r, apperr.BadRequest("请选择要导出的作品"))
		return
	}
	format := strings.ToLower(firstNonEmptyString(input.Format, "pdf"))
	parameters := map[string]any{
		"format": format, "resolution": firstNonEmptyString(input.Resolution, "1080p"),
		"watermark": input.Watermark, "bleed": input.Bleed, "includeAudio": input.IncludeAudio,
	}
	switch format {
	case "mp4":
		if input.ExpectedRevision != nil {
			writeError(w, r, apperr.BadRequest("视频导出请使用视频项目的更新时间"))
			return
		}
		parameters["expectedUpdatedAt"] = input.ExpectedUpdatedAt
		parameters["narrationAssetId"] = input.NarrationAssetID
		parameters["musicAssetId"] = input.MusicAssetID
	case "pdf", "png", "ppt", "saddle", "capcut":
		if input.ExpectedUpdatedAt != "" || input.NarrationAssetID != "" || input.MusicAssetID != "" {
			writeError(w, r, apperr.BadRequest("视频版本和音轨参数仅适用于 MP4"))
			return
		}
	default:
		writeError(w, r, apperr.BadRequest("暂不支持该导出格式"))
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:        requestID(r),
		RequestKey:       input.RequestKey,
		ExpectedCost:     input.ExpectedCost,
		ExpectedRevision: input.ExpectedRevision,
		WorkID:           input.WorkID,
		Capability:       ai.CapExport,
		Prompt:           "导出 " + format,
		Parameters:       parameters,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) listExports(w http.ResponseWriter, r *http.Request) {
	filter := app.JobFilter{Capability: ai.CapExport, Page: queryInt(r, "page", 1), PageSize: queryInt(r, "pageSize", 20)}
	jobs, err := s.service.ListJobs(userID(r), filter)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, jobs)
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
