package app

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

var errGenerationStopped = errors.New("generation is no longer running")

func (s *Service) memoryProviderLocked(job *ai.Job) *ai.Provider {
	if job.Capability == ai.CapExport || job.Capability == ai.CapModeration {
		return nil
	}
	return s.providers[job.Provider]
}

func (s *Service) memoryJobReadyLocked(job *ai.Job) bool {
	if job == nil || job.Status != ai.JobQueued || s.memoryProcessing[job.ID] {
		return false
	}
	provider := s.memoryProviderLocked(job)
	// 无效配置也要交给执行入口处理，才能改派或退回预扣。
	return provider == nil || provider.Capacity <= 0 || s.memoryProviderUse[provider.ID] < provider.Capacity
}

// 通道通知可能丢失或过时。按入队时间挑选最早有空位的任务，与占用名额共用一把锁。
func (s *Service) readyMemoryJobLocked(hint string) string {
	next := s.jobsByID[hint]
	if !s.memoryJobReadyLocked(next) {
		next = nil
	}
	for _, job := range s.jobsByID {
		if !s.memoryJobReadyLocked(job) {
			continue
		}
		if next == nil || job.CreatedAt.Before(next.CreatedAt) || job.CreatedAt.Equal(next.CreatedAt) && job.ID < next.ID {
			next = job
		}
	}
	if next == nil {
		return ""
	}
	return next.ID
}

func (s *Service) claimMemoryJobLocked(jobID string) (func(), error) {
	job := s.jobsByID[jobID]
	if s.memoryProcessing[jobID] || job != nil && job.Status == ai.JobRunning {
		return nil, apperr.Conflict("任务正在执行")
	}
	if !s.memoryJobReadyLocked(job) {
		return nil, nil
	}
	provider := s.memoryProviderLocked(job)
	if provider != nil {
		if s.memoryProviderUse == nil {
			s.memoryProviderUse = make(map[string]int)
		}
		s.memoryProviderUse[provider.ID]++
	}
	if s.memoryProcessing == nil {
		s.memoryProcessing = make(map[string]bool)
	}
	s.memoryProcessing[jobID] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.memoryProcessing, jobID)
		// 失败重试可能已切换路由，归还本次认领时占用的名额。
		if provider != nil {
			s.memoryProviderUse[provider.ID]--
		}
	}, nil
}

func (s *Service) generationWindow(ctx context.Context, job *ai.Job, begin bool) (time.Time, bool, error) {
	if s.workerStore != nil {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if begin {
			return s.workerStore.BeginWorkerGeneration(ctx, job.OwnerID, job.Provider)
		}
		return s.workerStore.WorkerGenerationWindow(ctx, job.OwnerID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.jobsByID[job.ID]
	if current == nil || current.Status != ai.JobRunning {
		return time.Time{}, false, nil
	}
	if begin {
		provider := s.memoryProviderLocked(job)
		if provider != nil && provider.Capacity > 0 && s.memoryCalling[job.Provider] >= provider.Capacity {
			return time.Time{}, false, database.ErrWorkerCapacityBusy
		}
		if s.memoryCalling == nil {
			s.memoryCalling = make(map[string]int)
		}
		s.memoryCalling[job.Provider]++
	}
	return time.Time{}, true, nil
}

// 只有认领后缩容才需要等候。沿用本次尝试和租约，避免反复重排耗尽重试次数。
func (s *Service) beginWorkerCall(ctx context.Context, job *ai.Job) (time.Time, error) {
	for {
		deadline, running, err := s.generationWindow(ctx, job, true)
		if !errors.Is(err, database.ErrWorkerCapacityBusy) {
			if err == nil && !running {
				err = errGenerationStopped
			}
			return deadline, err
		}
		select {
		case <-ctx.Done():
			return time.Time{}, context.Cause(ctx)
		case <-s.ctx.Done():
			return time.Time{}, s.ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (s *Service) executeWorkerPlan(parent context.Context, job *ai.Job, plan *generationPlan) (result preparedGeneration, resultErr error) {
	if job.Capability == ai.CapExport || job.Capability == ai.CapModeration {
		return s.executeGenerationPlan(parent, plan), nil
	}
	// 读取素材时先监视租约。素材就绪后再核对缩容和调用资格，读取失败无需确认上游退出。
	dispatch, _ := parent.Value(workerDispatchKey{}).(*workerDispatch)
	var deadline time.Time
	var err error
	if dispatch != nil && (plan.Edit != nil || plan.Voice != nil) {
		dispatch.waitingForInput = true
		var running bool
		deadline, running, err = s.generationWindow(parent, job, false)
		if err == nil && !running {
			return preparedGeneration{}, errGenerationStopped
		}
	} else {
		deadline, err = s.beginWorkerCall(parent, job)
	}
	if err != nil {
		return preparedGeneration{}, err
	}
	if dispatch != nil {
		dispatch.leaseUntil = deadline
	}
	defer func() {
		if dispatch != nil && dispatch.waitingForInput {
			return
		}
		if store := s.workerStore; store != nil {
			// 取消和停机也要确认调用退出。确认失败时由租约到期回收，保留已完成的生成结果。
			finish, stop := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
			defer stop()
			if err := store.FinishWorkerGeneration(finish); errors.Is(err, database.ErrWorkerLeaseLost) {
				resultErr = err
			} else if err != nil && s.logger != nil {
				s.logger.Warn("worker generation exit confirmation failed")
			}
		} else {
			s.mu.Lock()
			s.memoryCalling[job.Provider]--
			s.mu.Unlock()
		}
	}()
	if !deadline.IsZero() {
		limited, stop := context.WithDeadlineCause(parent, deadline, database.ErrWorkerLeaseLost)
		defer stop()
		parent = limited
	}
	if err := context.Cause(parent); err != nil {
		return preparedGeneration{}, err
	}
	ctx, cancel := context.WithCancelCause(parent)
	stopped := make(chan struct{})
	defer func() {
		cancel(nil)
		<-stopped
	}()
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, running, err := s.generationWindow(ctx, job, false)
				if errors.Is(err, database.ErrWorkerLeaseLost) {
					cancel(err)
					return
				}
				if err == nil && !running {
					cancel(errGenerationStopped)
					return
				}
			}
		}
	}()
	if dispatch == nil || !dispatch.waitingForInput {
		if err := s.checkWorkerDispatch(ctx); err != nil {
			if cause := context.Cause(ctx); cause != nil {
				return preparedGeneration{}, cause
			}
			return preparedGeneration{InputErr: err}, nil
		}
	}
	prepared := s.executeGenerationPlan(ctx, plan)
	// 取消可能先于本次读取结束，也可能在结果事务开始前提交。只留实际通道回传的金额。
	if dispatch != nil && dispatch.attempt.providerID != "" && dispatch.attempt.providerID == job.Provider {
		if cost := s.attemptCost(plan, prepared); cost.Source == ai.CostReported {
			dispatch.reportedCost = cost
		}
	}
	if err := context.Cause(ctx); err != nil {
		return preparedGeneration{}, err
	}
	return prepared, nil
}

// 调用已退出。即使 Worker 同时中断，也只在原租约下核对已提交的取消，保留原执行错误。
func (s *Service) finishStoppedGeneration(parent context.Context, dispatch *workerDispatch, cause error) error {
	if errors.Is(cause, database.ErrWorkerLeaseLost) {
		return cause
	}
	if errors.Is(cause, errGenerationStopped) {
		cause = parent.Err()
	}
	if dispatch.reportedCost.Source != ai.CostReported {
		if cause == nil {
			return s.RefreshCommittedState(parent)
		}
		return cause
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	if err := s.recordCanceledUsage(ctx, dispatch); err != nil {
		if s.logger != nil {
			s.logger.Error("canceled generation usage not confirmed", "job_id", dispatch.job.ID, "attempt", dispatch.execution.Attempt)
		}
		return errors.Join(cause, err)
	}
	return cause
}

// 取消回执只用于供应商对账，不能重新进入结果应用、积分结算或健康观测。
func (s *Service) recordCanceledUsage(ctx context.Context, dispatch *workerDispatch) error {
	if err := s.RefreshCommittedState(ctx); err != nil {
		return err
	}
	if dispatch.reportedCost.Source != ai.CostReported || dispatch.reportedCost.Micros < 0 {
		return database.ErrGenerationUsageConflict
	}
	started := dispatch.job
	execution := dispatch.execution
	s.mu.Lock()
	job := s.jobsByID[started.ID]
	if job == nil || job.Status != ai.JobCanceled {
		s.mu.Unlock()
		return nil
	}
	if !ai.ExecutionMatches(*started, s.jobExecutions[job.ID], execution) || job.Attempts != execution.Attempt ||
		job.StartedAt == nil || started.StartedAt == nil || !job.StartedAt.Equal(*started.StartedAt) || job.CompletedAt == nil ||
		job.OwnerID != started.OwnerID || job.RequestHash != started.RequestHash || job.CreativeSourceStamp != started.CreativeSourceStamp ||
		job.Capability != started.Capability || job.Model != started.Model || job.Provider != started.Provider || job.Provider != dispatch.attempt.providerID {
		s.mu.Unlock()
		return database.ErrWorkerLeaseLost
	}
	execution.Cost = dispatch.reportedCost
	if s.workerStore == nil {
		defer s.mu.Unlock()
		if !s.memoryProcessing[job.ID] {
			return database.ErrWorkerLeaseLost
		}
		if previous, ok := s.canceledUsage[job.ID]; ok {
			if previous != execution {
				return database.ErrGenerationUsageConflict
			}
			return nil
		}
		if s.canceledUsage == nil {
			s.canceledUsage = make(map[string]ai.Execution)
		}
		s.canceledUsage[job.ID] = execution
		return nil
	}
	s.mu.Unlock()
	store, ok := s.workerStore.(interface {
		RecordCanceledGenerationUsage(context.Context, *ai.Job, ai.Execution) error
	})
	if !ok {
		return errors.New("worker store cannot record canceled generation usage")
	}
	return store.RecordCanceledGenerationUsage(ctx, started, execution)
}
