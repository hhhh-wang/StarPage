package httpserver

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) processWorkerJob(w http.ResponseWriter, r *http.Request) {
	s.handleWorkerJob(w, r, false)
}

func (s *server) failWorkerJob(w http.ResponseWriter, r *http.Request) {
	s.handleWorkerJob(w, r, true)
}

func (s *server) handleWorkerJob(w http.ResponseWriter, r *http.Request, fail bool) {
	configured := strings.TrimSpace(s.cfg.WorkerToken)
	provided := strings.TrimSpace(r.Header.Get("X-Worker-Token"))
	if configured == "" || subtle.ConstantTimeCompare([]byte(configured), []byte(provided)) != 1 {
		writeError(w, r, apperr.Unauthorized("Worker 凭证无效"))
		return
	}
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var job *ai.Job
	var appErr error
	if fail {
		job, appErr = s.service.FailLeasedJob(r.Context(), jobID, r.Header.Get("X-Worker-Lease"))
	} else {
		job, appErr = s.service.ProcessLeasedJob(r.Context(), jobID, r.Header.Get("X-Worker-Lease"))
	}
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{
		"jobId": job.ID, "status": job.Status, "attempts": job.Attempts,
		"deadLetter": job.DeadLetter, "error": job.Error,
	})
}
