package app

import (
	"context"
	"encoding/json"
	"time"
)

func (s *Service) enqueueExternalJob(jobID string, delay time.Duration) {
	if s.stateStore == nil {
		s.logger.Error("external worker mode requires a database task store", "job_id", jobID)
		return
	}
	payload, _ := json.Marshal(map[string]string{"jobId": jobID})
	store := s.stateStore
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := store.EnqueueWorkerTask(ctx, jobID, "ai_job", payload, time.Now().UTC().Add(delay)); err != nil {
			s.logger.Error("enqueue external worker task failed", "job_id", jobID, "error", err)
		}
	}()
}
