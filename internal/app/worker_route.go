package app

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

var (
	errJobRouteChanged = errors.New("原生成通道或模型已不可用")
	errNoJobRoute      = errors.New("没有可用的生成通道或模型，请稍后重新提交")
)

type workerDispatchKey struct{}

// 每次执行独有。素材读取和生成均在同一个 Worker 调用栈中，只有真正外发时才认领探测。
type workerDispatch struct {
	job             *ai.Job
	execution       ai.Execution
	plan            *generationPlan
	leaseUntil      time.Time
	waitingForInput bool
	attempt         providerAttempt
	reportedCost    ai.AttemptCost
	rejected        error
	err             error
}

func (s *Service) checkWorkerDispatch(ctx context.Context) error {
	dispatch, _ := ctx.Value(workerDispatchKey{}).(*workerDispatch)
	if dispatch == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	if dispatch.waitingForInput {
		dispatch.leaseUntil, dispatch.err = s.beginWorkerCall(ctx, dispatch.job)
		if dispatch.err != nil {
			return dispatch.err
		}
		dispatch.waitingForInput = false
	}
	dispatch.err = s.runBackgroundStateStepContext(ctx, "job dispatch", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		started, plan := dispatch.job, dispatch.plan
		job := s.jobsByID[started.ID]
		if job == nil || !ai.ExecutionMatches(*job, s.jobExecutions[started.ID], dispatch.execution) {
			return errGenerationStopped
		}
		dispatch.rejected = s.validateDispatchLocked(job, started, plan)
		if dispatch.rejected != nil || job.Provider == localProvider {
			return nil
		}
		if plan.Gateway != nil && s.aiProvider != nil && (plan.Edit == nil || !s.localImagePreview()) ||
			plan.SpeechClient != nil || plan.Voice != nil && s.voiceGateway != nil {
			dispatch.attempt = s.markProviderAttemptLocked(job.Provider, dispatch.execution.Key, dispatch.leaseUntil)
		}
		return nil
	})
	if dispatch.err != nil {
		return dispatch.err
	}
	if dispatch.rejected != nil {
		return dispatch.rejected
	}
	return ctx.Err()
}

// 只复核仍需生效的权限和来源，已入队的任务不重复占用每日次数或预扣积分。
func (s *Service) generationAccessLocked(job *ai.Job) error {
	if err := s.checkUserWriteAllowedLocked(job.OwnerID); err != nil {
		return err
	}
	user := s.users[job.OwnerID]
	if err := s.requireGuardianScopeLocked(user, "data_processing", "AI 生成"); err != nil {
		return err
	}
	parameters, _ := job.Input["parameters"].(map[string]any)
	input, err := s.bindJobToolLocked(ai.CreateJobInput{
		Capability: job.Capability, WorkID: job.WorkID, Tool: jobToolKey(job), Parameters: parameters,
		Prompt: stringParameter(job.Input, "prompt", ""),
	})
	if err != nil {
		return err
	}
	if err := s.validateCharacterJobLocked(job.OwnerID, input); err != nil {
		return err
	}
	if job.Capability == ai.CapCard {
		// 旧任务可能没有来源摘要，仍须核对卡牌、套组与当前作者的归属。
		if _, err := s.captureCreativeGenerationSourceLocked(job.OwnerID, input); err != nil {
			return err
		}
	}
	if job.Capability == ai.CapStory && boolParameter(parameters, "deepThink", false) {
		if err := s.requireFeatureLocked("story.deep_think", job.OwnerID, "深度思考"); err != nil {
			return err
		}
	}
	if err := minorContentError(user, input.Prompt); err != nil {
		return err
	}
	if job.Provider != localProvider && !s.jobRouteAvailableLocked(job) {
		return errJobRouteChanged
	}
	return nil
}

func (s *Service) validateDispatchLocked(job, started *ai.Job, plan *generationPlan) error {
	if err := s.generationAccessLocked(job); err != nil {
		return err
	}
	parameters, _ := plan.Input["parameters"].(map[string]any)
	stamp, err := s.generationSourceStampLocked(*job, parameters)
	if err != nil {
		return err
	}
	if stamp != plan.SourceStamp {
		return apperr.Conflict("排队期间目标内容或授权已更新，请重新确认后生成")
	}
	if job.Provider != started.Provider || job.Model != started.Model {
		return errJobRouteChanged
	}
	if job.Provider == localProvider && plan.Edit != nil && !s.localImagePreview() {
		return apperr.Conflict("图像预览通道已变化，请重新确认后生成")
	}
	return nil
}

func (s *Service) jobRouteAvailableLocked(job *ai.Job) bool {
	model := s.models[job.Model]
	return s.jobModelSupportsLocked(model, job.Capability) && model.ProviderID == job.Provider &&
		s.providerRouteableLocked(s.providers[job.Provider], time.Now().UTC())
}

type providerAttempt struct {
	providerID string
	epoch      string
	probe      bool
}

// 熔断代次和全局状态一同提交。正常调用只能更新自己进入时的闭合代次，
// 半开只有持有这次执行标识的调用能够结束探测。
func (s *Service) currentProviderAttemptLocked(attempt providerAttempt) *ai.Provider {
	provider := s.providers[attempt.providerID]
	if provider == nil || s.providerEpochs[attempt.providerID] != attempt.epoch {
		return nil
	}
	if attempt.probe && provider.CircuitState == "half_open" ||
		!attempt.probe && (provider.CircuitState == "" || provider.CircuitState == "closed") {
		return provider
	}
	return nil
}

func (s *Service) releaseProviderProbeLocked(providerID, key string) {
	provider := s.providers[providerID]
	if provider == nil || provider.CircuitState != "half_open" || key == "" || s.providerEpochs[providerID] != key {
		return
	}
	provider.CircuitState = "open"
	now := time.Now().UTC()
	provider.CircuitRetryAt = &now
	s.markDirtyLocked()
}

// 调用真正返回之后才回收被取消或中断的探测。旧租约可能已失效，单独按探测归属核对，
// 不写任务或账本。进程意外退出时由租约截止时间或同任务接管恢复。
func (s *Service) abandonProviderProbe(attempt providerAttempt) {
	s.mu.RLock()
	active := s.currentProviderAttemptLocked(attempt) != nil
	s.mu.RUnlock()
	if !active {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := s.runStateStep(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.releaseProviderProbeLocked(attempt.providerID, attempt.epoch)
		return nil
	})
	if err != nil && s.logger != nil {
		s.logger.Warn("worker probe release pending")
	}
}
