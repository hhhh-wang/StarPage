package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/worker"
)

type localJobProcessor struct{ service *Service }

func (p localJobProcessor) ProcessJob(ctx context.Context, jobID, token string) (*worker.JobResult, error) {
	job, err := p.service.ProcessLeasedJob(ctx, jobID, token)
	return localJobResult(job), err
}

func (p localJobProcessor) FailJob(ctx context.Context, jobID, token string) (*worker.JobResult, error) {
	job, err := p.service.FailLeasedJob(ctx, jobID, token)
	return localJobResult(job), err
}

func localJobResult(job *ai.Job) *worker.JobResult {
	if job == nil {
		return nil
	}
	return &worker.JobResult{Status: job.Status, Attempts: job.Attempts, DeadLetter: job.DeadLetter, Error: job.Error}
}

func (s *Service) hasPersistentWorkerQueue() bool {
	return s.workerStore != nil
}

func (s *Service) persistentWorker(queue worker.TaskStore) {
	defer s.background.Done()
	runner := &worker.Runner{Store: queue, WorkerID: idgen.New("api-worker"), Lease: 10 * time.Minute, Processor: localJobProcessor{s}, Logger: s.logger}
	_ = runner.Run(s.ctx, time.Second)
}
