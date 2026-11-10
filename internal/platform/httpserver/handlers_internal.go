package httpserver

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) processWorkerJob(w http.ResponseWriter, r *http.Request) {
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
	job, appErr := s.service.ProcessJobNow(jobID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{
		"jobId": job.ID, "status": job.Status, "attempts": job.Attempts,
		"deadLetter": job.DeadLetter, "error": job.Error,
	})
}
