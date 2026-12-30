package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/video"
)

func (s *server) createVideoProject(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		video.CreateProjectInput
		content.CreativeCommandOptions
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	detail, err := s.service.CreateVideoProjectContext(r.Context(), actorFrom(r), input.CreateProjectInput, contentRequestKey(r, input.RequestKey))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, detail)
}

func (s *server) getVideoProject(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	project, err := s.service.GetVideoProjectContext(r.Context(), userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, project)
}

func (s *server) patchVideoProject(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		video.PatchProjectInput
		content.CreativeCommandOptions
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	project, err := s.service.PatchVideoProjectContext(r.Context(), actorFrom(r), workID, input.PatchProjectInput, contentRequestKey(r, input.RequestKey), input.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, project)
}

func (s *server) generateVideoScript(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.GenerateVideoScript(userID(r), workID, requestID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) generateVideoStoryboard(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.GenerateVideoStoryboard(userID(r), workID, requestID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) generateVideoShot(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	shotID, err := requirePathParam(r, "shotID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.GenerateVideoShot(userID(r), workID, shotID, requestID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) generateVideoCover(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Prompt string `json:"prompt"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	project, err := s.service.GetVideoProjectContext(r.Context(), userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	prompt := input.Prompt
	if prompt == "" {
		prompt = project.CoverTitle + " " + project.Theme
	}
	job, err := s.service.CreateVideoCoverJob(userID(r), workID, prompt, requestID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) videoExportTicket(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	ticket, err := s.service.VideoExportTicket(userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, ticket)
}

func (s *server) videoExportOptions(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	options, err := s.service.VideoExportOptions(userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, options)
}

func (s *server) completeVideoExport(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	ticketID, err := requirePathParam(r, "ticketID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	completed, err := s.service.CompleteBrowserVideoExport(userID(r), workID, ticketID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{"ticketId": ticketID, "completedAt": completed})
}
