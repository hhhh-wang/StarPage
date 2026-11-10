package app

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type JobFilter struct {
	Status     string
	Capability string
	Tool       string
	Page       int
	PageSize   int
}

type JobList struct {
	Items    []ai.Job `json:"items"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"pageSize"`
}

type JobEstimate struct {
	Capability       string `json:"capability"`
	Tool             string `json:"tool,omitempty"`
	Name             string `json:"name"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	Unit             string `json:"unit"`
	OriginalCost     int64  `json:"originalCost"`
	Cost             int64  `json:"cost"`
	DiscountPercent  int    `json:"discountPercent"`
	Balance          int64  `json:"balance"`
	Held             int64  `json:"held"`
	Sufficient       bool   `json:"sufficient"`
	CanRun           bool   `json:"canRun"`
	BlockedReason    string `json:"blockedReason,omitempty"`
	QueueName        string `json:"queueName"`
	EstimatedSeconds int    `json:"estimatedSeconds"`
}

func (s *Service) EstimateJob(ownerID string, input ai.CreateJobInput) (*JobEstimate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, appErr := s.currentUserLocked(ownerID)
	if appErr != nil {
		return nil, appErr
	}
	capability := strings.TrimSpace(input.Capability)
	toolKey := strings.TrimSpace(input.Tool)
	name := ""
	if toolKey != "" {
		tool, ok := s.tools[toolKey]
		if !ok {
			return nil, apperr.BadRequest("AI 工具不存在")
		}
		if capability == "" {
			capability = tool.Capability
		}
		name = tool.Name
	}
	if capability == "" {
		return nil, apperr.BadRequest("缺少生成能力类型")
	}
	if input.WorkID != "" {
		if _, appErr := s.currentWorkLocked(ownerID, input.WorkID); appErr != nil {
			return nil, appErr
		}
	}
	rule, ok := s.pricing[capability]
	if !ok {
		return nil, apperr.BadRequest("该能力尚未配置价格")
	}
	if name == "" {
		name = rule.Name
	}
	provider, model := s.routeModelLocked(capability)
	if strings.TrimSpace(input.Provider) != "" {
		provider = strings.TrimSpace(input.Provider)
	}
	if strings.TrimSpace(input.Model) != "" {
		model = strings.TrimSpace(input.Model)
	}
	resolution := strings.ToLower(stringParameter(input.Parameters, "resolution", ""))
	originalCost, cost, discount := s.pricingAmountsLocked(rule, ownerID, model, resolution)
	account := s.accountViewLocked(ownerID)
	blockedReason := ""
	if capability != ai.CapExport {
		if err := s.requireGuardianScopeLocked(user, "data_processing", "AI 生成"); err != nil {
			blockedReason = err.Error()
		} else if strings.EqualFold(toolKey, "voice-clone") {
			if err := s.requireGuardianScopeLocked(user, "voice_clone", "语音克隆"); err != nil {
				blockedReason = err.Error()
			}
		}
		if blockedReason == "" {
			if err := minorContentError(user, input.Prompt); err != nil {
				blockedReason = err.Error()
			}
		}
	}
	return &JobEstimate{
		Capability:       capability,
		Tool:             toolKey,
		Name:             name,
		Provider:         provider,
		Model:            model,
		Unit:             rule.Unit,
		OriginalCost:     originalCost,
		Cost:             cost,
		DiscountPercent:  discount,
		Balance:          account.Balance,
		Held:             account.Held,
		Sufficient:       account.Balance >= cost,
		CanRun:           blockedReason == "" && account.Balance >= cost,
		BlockedReason:    blockedReason,
		QueueName:        capabilityQueue(capability),
		EstimatedSeconds: estimatedJobSeconds(capability),
	}, nil
}

func estimatedJobSeconds(capability string) int {
	switch capability {
	case ai.CapStory:
		return 8
	case ai.CapStoryboard:
		return 6
	case ai.CapImage, ai.CapPageImage, ai.CapCharacter, ai.CapImageEdit:
		return 5
	case ai.CapVideo:
		return 12
	case ai.CapTTS:
		return 2
	case ai.CapExport:
		return 10
	default:
		return 4
	}
}

func (s *Service) CreateJob(ownerID string, input ai.CreateJobInput) (*ai.Job, error) {
	capability := strings.TrimSpace(input.Capability)
	if input.Tool != "" {
		s.mu.RLock()
		tool, ok := s.tools[input.Tool]
		s.mu.RUnlock()
		if !ok {
			return nil, apperr.BadRequest("AI 工具不存在")
		}
		if capability == "" {
			capability = tool.Capability
		}
	}
	if capability == "" {
		return nil, apperr.BadRequest("缺少生成能力类型")
	}
	if strings.TrimSpace(input.Prompt) == "" && capability != ai.CapExport {
		return nil, apperr.BadRequest("请先填写创作描述")
	}
	externalRisk, externalReason := "", ""
	if capability != ai.CapExport && strings.TrimSpace(input.Prompt) != "" {
		var moderationErr error
		externalRisk, externalReason, moderationErr = s.moderateExternal("text", input.Prompt, "", "", nil)
		if moderationErr != nil {
			s.logger.Warn("external prompt moderation unavailable", "error", moderationErr)
		}
	}
	if externalRisk == "blocked" {
		return nil, apperr.Forbidden("内容安全审核未通过：" + firstNonEmpty(externalReason, "请修改提示词后再试"))
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	user, err := s.currentUserLocked(ownerID)
	if err != nil {
		return nil, err
	}
	if err := s.checkUserWriteAllowedLocked(ownerID); err != nil {
		return nil, err
	}
	if capability != ai.CapExport {
		if err := s.requireGuardianScopeLocked(user, "data_processing", "AI 生成"); err != nil {
			return nil, err
		}
		if protectedMinor(user) {
			policy := s.minorPolicyLocked(user)
			toolKey := strings.TrimSpace(input.Tool)
			if toolKey == "" {
				toolKey = stringParameter(input.Parameters, "tool", "")
			}
			if strings.EqualFold(toolKey, "voice-clone") && !policy.AllowVoiceClone {
				return nil, apperr.Forbidden("学校当前未成年人策略不允许语音克隆")
			}
			if policy.DailyGenerationLimit > 0 {
				today := chinaNow().Format("2006-01-02")
				count := 0
				for _, existing := range s.jobsByID {
					if existing.OwnerID == ownerID && existing.Capability != ai.CapExport &&
						existing.CreatedAt.In(chinaNow().Location()).Format("2006-01-02") == today {
						count++
					}
				}
				if count >= policy.DailyGenerationLimit {
					return nil, apperr.TooManyRequests(fmt.Sprintf("学校规定未成年人每日最多生成 %d 次，今日额度已用完", policy.DailyGenerationLimit))
				}
			}
		}
		if capability == ai.CapStory && boolParameter(input.Parameters, "deepThink", false) {
			if err := s.requireFeatureLocked("story.deep_think", ownerID, "深度思考"); err != nil {
				return nil, err
			}
		}
		toolKey := strings.TrimSpace(input.Tool)
		if toolKey == "" {
			toolKey = stringParameter(input.Parameters, "tool", "")
		}
		if strings.EqualFold(toolKey, "voice-clone") {
			if err := s.requireGuardianScopeLocked(user, "voice_clone", "语音克隆"); err != nil {
				return nil, err
			}
		}
		if err := minorContentError(user, input.Prompt); err != nil {
			return nil, err
		}
		if protectedMinor(user) && moderationRiskRank(externalRisk) >= moderationRiskRank("high") {
			return nil, apperr.Forbidden("儿童安全审核未通过：" + firstNonEmpty(externalReason, "供应商检测到高风险内容"))
		}
	}
	if input.WorkID != "" {
		if _, err := s.currentWorkLocked(ownerID, input.WorkID); err != nil {
			return nil, err
		}
		if work := s.works[input.WorkID]; work != nil && work.Type == content.WorkTypeVideo && input.Capability == ai.CapVideo {
			project := s.videos[input.WorkID]
			if project == nil {
				return nil, apperr.NotFound("视频项目不存在")
			}
			if err := videoAgreementError(project); err != nil {
				return nil, err
			}
		}
	}
	if capability == ai.CapExport {
		if err := s.validateExportEntitlementLocked(ownerID, input.Parameters); err != nil {
			return nil, apperr.Forbidden(err.Error())
		}
		// 视频导出由独立渲染队列承接，运营可整体关闭该能力。
		if work := s.works[input.WorkID]; work != nil && work.Type == content.WorkTypeVideo {
			if err := s.requireFeatureLocked("export.video", ownerID, "视频导出"); err != nil {
				return nil, err
			}
		}
	}
	rule, ok := s.pricing[capability]
	if !ok {
		return nil, apperr.BadRequest("该能力尚未配置价格")
	}
	provider, model := s.routeModelLocked(capability)
	if strings.TrimSpace(input.Provider) != "" {
		provider = strings.TrimSpace(input.Provider)
	}
	if strings.TrimSpace(input.Model) != "" {
		model = strings.TrimSpace(input.Model)
	}
	resolution := strings.ToLower(stringParameter(input.Parameters, "resolution", ""))
	originalCost, cost, discount := s.pricingAmountsLocked(rule, ownerID, model, resolution)
	if err := s.reservePointsLocked(ownerID, cost, capabilityScene(capability), ""); err != nil {
		return nil, err
	}

	parameters := copyMap(input.Parameters)
	if input.Tool != "" {
		parameters["tool"] = input.Tool
	}
	now := time.Now().UTC()
	s.markProviderAttemptLocked(firstNonEmpty(input.Provider, provider))
	job := &ai.Job{
		ID:         idgen.New("job"),
		OwnerID:    ownerID,
		WorkID:     input.WorkID,
		Capability: capability,
		Provider:   provider,
		Model:      model,
		Status:     ai.JobQueued,
		Progress:   0,
		Stage:      "等待执行",
		Input: map[string]any{
			"prompt":     strings.TrimSpace(input.Prompt),
			"parameters": parameters,
			"provider":   provider,
			"model":      model,
		},
		Cost:         cost,
		OriginalCost: originalCost,
		Discount:     discount,
		QueueName:    capabilityQueue(capability),
		CreatedAt:    now,
	}
	if s.jobsByID == nil {
		s.jobsByID = map[string]*ai.Job{}
	}
	if s.jobCanceled == nil {
		s.jobCanceled = map[string]bool{}
	}
	s.jobsByID[job.ID] = job
	if s.cfg.ExternalWorker {
		s.enqueueExternalJob(job.ID, 0)
	} else {
		s.enqueue(job.ID)
	}
	s.recordUserEventLocked(ownerID, "generate", capability)
	result := copyValue(*job)
	return &result, nil
}

type BatchPageGeneration struct {
	Jobs            []ai.Job `json:"jobs"`
	PageCount       int      `json:"pageCount"`
	CostPerPage     int64    `json:"costPerPage"`
	TotalCost       int64    `json:"totalCost"`
	OriginalCost    int64    `json:"originalCost"`
	DiscountPercent int      `json:"discountPercent"`
	Balance         int64    `json:"balance"`
	CanRun          bool     `json:"canRun"`
	BlockedReason   string   `json:"blockedReason,omitempty"`
}

func (s *Service) EstimateBatchPages(ownerID, workID string) (*BatchPageGeneration, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(ownerID, workID); appErr != nil {
		return nil, appErr
	}
	document := s.documents[workID]
	if document == nil || len(document.Pages) == 0 {
		return nil, apperr.BadRequest("请先完成至少一页内容再批量生成")
	}
	rule, ok := s.pricing[ai.CapPageImage]
	if !ok {
		return nil, apperr.BadRequest("场景生图尚未配置价格")
	}
	_, plan := s.activeSubscriptionLocked(ownerID)
	unitCost := rule.Points
	discount := 0
	if plan != nil && plan.Level > 0 {
		unitCost = rule.MemberPoints
		if rule.Points > 0 {
			discount = int((rule.Points - rule.MemberPoints) * 100 / rule.Points)
		}
	}
	account := s.accountViewLocked(ownerID)
	total := unitCost * int64(len(document.Pages))
	return &BatchPageGeneration{
		PageCount:       len(document.Pages),
		CostPerPage:     unitCost,
		TotalCost:       total,
		OriginalCost:    rule.Points * int64(len(document.Pages)),
		DiscountPercent: discount,
		Balance:         account.Balance,
		CanRun:          account.Balance >= total,
	}, nil
}

// GenerateAllPages queues one page-image job per page. Each job pre-deducts its
// own points, so a partially funded batch cannot leave the account in debt.
func (s *Service) GenerateAllPages(ownerID, workID string) (*BatchPageGeneration, error) {
	s.mu.RLock()
	work := s.works[workID]
	document := s.documents[workID]
	if work == nil || document == nil {
		s.mu.RUnlock()
		return nil, apperr.NotFound("作品或编辑器文档不存在")
	}
	ownerIDCheck := work.OwnerID
	pages := copyValue(document.Pages)
	style := work.Style
	ratio := work.Ratio
	s.mu.RUnlock()
	if ownerIDCheck != ownerID {
		return nil, apperr.Forbidden("无权操作该作品")
	}
	estimate, err := s.EstimateBatchPages(ownerID, workID)
	if err != nil {
		return nil, err
	}
	if !estimate.CanRun {
		return nil, apperr.InsufficientPoints(fmt.Sprintf("积分不足，批量生成需要 %d 积分，当前余额 %d", estimate.TotalCost, estimate.Balance))
	}
	result := &BatchPageGeneration{
		PageCount:       estimate.PageCount,
		CostPerPage:     estimate.CostPerPage,
		TotalCost:       0,
		OriginalCost:    0,
		DiscountPercent: estimate.DiscountPercent,
		Balance:         estimate.Balance,
		CanRun:          true,
		Jobs:            make([]ai.Job, 0, len(pages)),
	}
	for _, page := range pages {
		prompt := strings.TrimSpace(page.Narration)
		if prompt == "" {
			prompt = "根据当前页面内容生成插画"
		}
		job, jobErr := s.CreateJob(ownerID, ai.CreateJobInput{
			WorkID:     workID,
			Capability: ai.CapPageImage,
			Prompt:     prompt,
			Parameters: map[string]any{
				"pageId": page.ID, "style": style, "ratio": ratio, "target": "page",
			},
		})
		if jobErr != nil {
			result.BlockedReason = "部分页面未能提交：" + jobErr.Error()
			return result, jobErr
		}
		result.Jobs = append(result.Jobs, *job)
		result.TotalCost += job.Cost
		result.OriginalCost += job.OriginalCost
	}
	return result, nil
}

func (s *Service) GetJob(ownerID, jobID string) (*ai.Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job := s.jobsByID[jobID]
	if job == nil {
		return nil, apperr.NotFound("生成任务不存在")
	}
	if job.OwnerID != ownerID {
		return nil, apperr.Forbidden("无权查看该任务")
	}
	result := copyValue(*job)
	return &result, nil
}

func (s *Service) ListJobs(ownerID string, filter JobFilter) *JobList {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 || filter.PageSize > 100 {
		filter.PageSize = 20
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]ai.Job, 0)
	for _, job := range s.jobsByID {
		if job.OwnerID != ownerID {
			continue
		}
		if filter.Status != "" && filter.Status != "all" && job.Status != filter.Status {
			continue
		}
		if filter.Capability != "" && job.Capability != filter.Capability {
			continue
		}
		if filter.Tool != "" && filter.Tool != "all" && jobToolKey(job) != filter.Tool {
			continue
		}
		items = append(items, copyValue(*job))
	}
	sortJobs(items)
	total := len(items)
	start := (filter.Page - 1) * filter.PageSize
	if start > total {
		start = total
	}
	end := start + filter.PageSize
	if end > total {
		end = total
	}
	return &JobList{Items: items[start:end], Total: total, Page: filter.Page, PageSize: filter.PageSize}
}

func jobToolKey(job *ai.Job) string {
	if job == nil {
		return ""
	}
	parameters, ok := job.Input["parameters"].(map[string]any)
	if !ok {
		return ""
	}
	return stringParameter(parameters, "tool", "")
}

func (s *Service) CancelJob(ownerID, jobID string) (*ai.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobsByID[jobID]
	if job == nil || job.OwnerID != ownerID {
		return nil, apperr.NotFound("生成任务不存在")
	}
	if job.Status == ai.JobSucceeded || job.Status == ai.JobFailed || job.Status == ai.JobCanceled {
		return nil, apperr.Conflict("当前任务已结束，无法取消")
	}
	now := time.Now().UTC()
	job.Status = ai.JobCanceled
	job.Stage = "已取消"
	job.CompletedAt = &now
	s.jobCanceled[job.ID] = true
	s.releasePointsLocked(ownerID, job.Cost, "取消生成任务", job.ID)
	result := copyValue(*job)
	return &result, nil
}

type BatchCancelResult struct {
	Canceled int      `json:"canceled"`
	Skipped  int      `json:"skipped"`
	JobIDs   []string `json:"jobIds"`
}

// CancelWorkJobs cancels every queued or running page-image job belonging to
// the work. Already finished jobs are skipped, and each canceled job releases
// its own held points through CancelJob so billing stays append-only.
func (s *Service) CancelWorkJobs(ownerID, workID string) (*BatchCancelResult, error) {
	s.mu.RLock()
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		s.mu.RUnlock()
		return nil, apperr.NotFound("作品不存在")
	}
	if work.OwnerID != ownerID {
		s.mu.RUnlock()
		return nil, apperr.Forbidden("无权操作该作品")
	}
	jobIDs := make([]string, 0)
	for _, job := range s.jobsByID {
		if job.WorkID != workID || job.Capability != ai.CapPageImage {
			continue
		}
		if job.Status == ai.JobQueued || job.Status == ai.JobRunning {
			jobIDs = append(jobIDs, job.ID)
		}
	}
	s.mu.RUnlock()

	result := &BatchCancelResult{JobIDs: make([]string, 0, len(jobIDs))}
	for _, jobID := range jobIDs {
		if _, appErr := s.CancelJob(ownerID, jobID); appErr != nil {
			result.Skipped++
			continue
		}
		result.Canceled++
		result.JobIDs = append(result.JobIDs, jobID)
	}
	return result, nil
}

func (s *Service) RetryJob(ownerID, jobID string) (*ai.Job, error) {
	s.mu.RLock()
	job := s.jobsByID[jobID]
	if job == nil || job.OwnerID != ownerID {
		s.mu.RUnlock()
		return nil, apperr.NotFound("生成任务不存在")
	}
	input := ai.CreateJobInput{
		WorkID:     job.WorkID,
		Capability: job.Capability,
		Provider:   job.Provider,
		Model:      job.Model,
	}
	if prompt, ok := job.Input["prompt"].(string); ok {
		input.Prompt = prompt
	}
	if parameters, ok := job.Input["parameters"].(map[string]any); ok {
		input.Parameters = copyMap(parameters)
	}
	s.mu.RUnlock()
	return s.CreateJob(ownerID, input)
}

func (s *Service) DeleteJob(ownerID, jobID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobsByID[jobID]
	if job == nil || job.OwnerID != ownerID {
		return apperr.NotFound("生成任务不存在")
	}
	switch job.Status {
	case ai.JobSucceeded, ai.JobFailed, ai.JobCanceled:
	default:
		return apperr.Conflict("任务仍在执行，不能删除历史记录")
	}
	delete(s.jobsByID, jobID)
	delete(s.jobCanceled, jobID)
	s.markDirtyLocked()
	return nil
}

func (s *Service) processJob(jobID string) {
	s.mu.Lock()
	job := s.jobsByID[jobID]
	if job == nil {
		s.mu.Unlock()
		return
	}
	if job.Status == ai.JobSucceeded || job.Status == ai.JobFailed || job.Status == ai.JobCanceled || s.jobCanceled[job.ID] {
		s.mu.Unlock()
		return
	}
	now := time.Now().UTC()
	job.Status = ai.JobRunning
	job.Progress = 12
	job.Stage = "解析创作参数"
	job.Attempts++
	job.StartedAt = &now
	s.markDirtyLocked()
	ownerID := job.OwnerID
	capability := job.Capability
	input := copyValue(job.Input)
	workID := job.WorkID
	cost := job.Cost
	s.mu.Unlock()

	if !s.wait(jobID, 320*time.Millisecond) {
		return
	}
	s.mu.Lock()
	job = s.jobsByID[jobID]
	if job == nil || job.Status == ai.JobCanceled {
		s.mu.Unlock()
		return
	}
	job.Progress = 48
	job.Stage = "生成内容"
	s.markDirtyLocked()
	s.mu.Unlock()

	if !s.wait(jobID, 520*time.Millisecond) {
		return
	}

	// The local provider is deterministic and performs no network I/O. Business
	// state is committed in one lock so billing and job status cannot diverge.
	s.mu.Lock()
	defer s.mu.Unlock()
	job = s.jobsByID[jobID]
	if job == nil || job.Status == ai.JobCanceled {
		return
	}
	s.markDirtyLocked()
	job.Progress = 82
	job.Stage = "保存结果"

	output, err := s.generateLocked(ownerID, workID, capability, input)
	if err != nil {
		s.recordProviderFailureLocked(job.Provider)
		if s.retryJobAfterFailureLocked(job, err) {
			return
		}
		completedAt := time.Now().UTC()
		job.Status = ai.JobFailed
		job.DeadLetter = true
		job.Progress = 100
		job.Stage = "生成失败"
		job.Error = err.Error()
		job.CompletedAt = &completedAt
		s.releasePointsLocked(ownerID, cost, "生成失败退回", job.ID)
		s.addNotificationLocked(ownerID, "job", "生成任务失败", "积分已自动退回。你可以打开任务中心重试。", "/tools")
		return
	}
	completedAt := time.Now().UTC()
	job.Output = output
	job.Status = ai.JobSucceeded
	job.Progress = 100
	job.Stage = "已完成"
	job.CompletedAt = &completedAt
	job.CostMicros = s.upstreamCostMicrosLocked(job.Model)
	s.recordProviderSuccessLocked(job.Provider)
	s.settlePointsLocked(ownerID, cost, job.ID)
	s.addNotificationLocked(ownerID, "job", "生成任务完成", "作品内容已经准备好，可以继续编辑或发布。", jobLink(job))
}

const (
	maxAutomaticAttempts     = 3
	providerFailureThreshold = 3
	providerCircuitCooldown  = 2 * time.Minute
)

// retryJobAfterFailureLocked performs bounded automatic retries with provider
// failover. The caller already holds s.mu. Points stay reserved across attempts
// and are only released once the job is finally failed.
func (s *Service) retryJobAfterFailureLocked(job *ai.Job, cause error) bool {
	if job.Attempts >= maxAutomaticAttempts {
		return false
	}
	nextProvider, nextModel := s.failoverRouteLocked(job.Capability, job.Provider, job.Model)
	job.Provider = nextProvider
	job.Model = nextModel
	s.markProviderAttemptLocked(nextProvider)
	job.Status = ai.JobQueued
	job.Progress = 0
	job.Stage = fmt.Sprintf("自动重试（第 %d 次）", job.Attempts+1)
	job.Error = cause.Error()
	job.StartedAt = nil
	job.CompletedAt = nil
	s.markDirtyLocked()
	if !s.cfg.ExternalWorker {
		go s.enqueue(job.ID)
	}
	return true
}

func (s *Service) ProcessJobNow(jobID string) (*ai.Job, error) {
	s.mu.RLock()
	job := s.jobsByID[jobID]
	s.mu.RUnlock()
	if job == nil {
		return nil, apperr.NotFound("生成任务不存在")
	}
	s.processJob(jobID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	job = s.jobsByID[jobID]
	if job == nil {
		return nil, apperr.NotFound("生成任务不存在")
	}
	result := copyValue(*job)
	return &result, nil
}

// failoverRouteLocked picks the next eligible model after excluding the one
// that just failed. Providers marked unhealthy are skipped by routeModelLocked.
func (s *Service) failoverRouteLocked(capability, failedProvider, failedModel string) (string, string) {
	bestProvider := ""
	bestModel := ""
	bestWeight := -1
	for _, model := range s.models {
		if !model.Enabled || model.ID == failedModel || model.Weight <= bestWeight {
			continue
		}
		if !containsString(model.Capabilities, capability) {
			continue
		}
		provider := s.providers[model.ProviderID]
		if !s.providerRouteableLocked(provider, time.Now().UTC()) {
			continue
		}
		bestProvider = provider.ID
		bestModel = model.ID
		bestWeight = model.Weight
	}
	if bestProvider != "" {
		return bestProvider, bestModel
	}
	if failedProvider != "" {
		if provider := s.providers[failedProvider]; s.providerRouteableLocked(provider, time.Now().UTC()) {
			return failedProvider, failedModel
		}
	}
	return s.routeModelLocked(capability)
}

// characterConsistencyLocked builds a stable prompt anchor, reference images
// and deterministic seed for scene generation across providers and retries.
func (s *Service) characterConsistencyLocked(workID string) (string, []string, int64) {
	book := s.books[workID]
	if book == nil || len(book.Characters) == 0 {
		return "", nil, 0
	}
	parts := make([]string, 0, 3)
	references := make([]string, 0, 3)
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(workID))
	for index, character := range book.Characters {
		if index >= 3 {
			break
		}
		name := strings.TrimSpace(character.Name)
		if name == "" {
			continue
		}
		_, _ = hasher.Write([]byte(character.ID + "|" + name + "|"))
		if reference := firstNonEmpty(character.RefImageURL, character.ImageURL); reference != "" {
			references = append(references, reference)
		}
		appearance := truncateRunes(strings.TrimSpace(character.Appearance), 60)
		if appearance == "" {
			appearance = truncateRunes(strings.TrimSpace(character.Role), 30)
		}
		if appearance == "" {
			parts = append(parts, name)
		} else {
			parts = append(parts, name+"（"+appearance+"）")
		}
		if len(character.Actions) > 0 {
			parts = append(parts, name+"动作："+strings.Join(character.Actions[:minInt(2, len(character.Actions))], "、"))
		}
		if len(character.Expressions) > 0 {
			parts = append(parts, name+"表情："+strings.Join(character.Expressions[:minInt(2, len(character.Expressions))], "、"))
		}
	}
	seed := int64(hasher.Sum64() & 0x7fffffffffffffff)
	return strings.Join(parts, "；"), references, seed
}

func (s *Service) wait(jobID string, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		return false
	case <-timer.C:
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	job := s.jobsByID[jobID]
	return job != nil && job.Status != ai.JobCanceled
}

func (s *Service) reservePointsLocked(userID string, cost int64, scene, refID string) error {
	if cost <= 0 {
		return nil
	}
	account := s.accountLocked(userID)
	if account.Balance < cost {
		return apperr.InsufficientPoints(fmt.Sprintf("积分不足，本次需要 %d 积分，当前余额 %d", cost, account.Balance))
	}
	account.Balance -= cost
	account.Held += cost
	account.UpdatedAt = time.Now().UTC()
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       userID,
		Type:         billing.LedgerReserve,
		Amount:       -cost,
		BalanceAfter: account.Balance,
		HeldAfter:    account.Held,
		Scene:        scene,
		RefID:        refID,
		Note:         "生成任务预扣",
	})
	return nil
}

func (s *Service) settlePointsLocked(userID string, cost int64, refID string) {
	if cost <= 0 {
		return
	}
	account := s.accountLocked(userID)
	s.consumePointLotsLocked(account, cost)
	account.Held -= cost
	if account.Held < 0 {
		account.Held = 0
	}
	account.LifetimeSpent += cost
	account.UpdatedAt = time.Now().UTC()
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       userID,
		Type:         billing.LedgerSettle,
		Amount:       0,
		BalanceAfter: account.Balance,
		HeldAfter:    account.Held,
		Scene:        "生成任务结算",
		RefID:        refID,
		Note:         "预扣积分已结算",
	})
}

func (s *Service) releasePointsLocked(userID string, cost int64, scene, refID string) {
	if cost <= 0 {
		return
	}
	account := s.accountLocked(userID)
	account.Held -= cost
	if account.Held < 0 {
		account.Held = 0
	}
	account.Balance += cost
	account.UpdatedAt = time.Now().UTC()
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       userID,
		Type:         billing.LedgerRelease,
		Amount:       cost,
		BalanceAfter: account.Balance,
		HeldAfter:    account.Held,
		Scene:        scene,
		RefID:        refID,
		Note:         "预扣积分退回",
	})
}

// routeModelLocked resolves the provider/model for a capability from the
// operator-managed registry: only healthy providers with an enabled model that
// supports the capability are eligible, and the highest weight wins. The static
// table stays as a fallback so a misconfigured registry cannot break generation.
func (s *Service) routeModelLocked(capability string) (string, string) {
	bestProvider := ""
	bestModel := ""
	bestWeight := -1
	for _, model := range s.models {
		if !model.Enabled || model.Weight <= bestWeight {
			continue
		}
		supports := false
		for _, candidate := range model.Capabilities {
			if candidate == capability {
				supports = true
				break
			}
		}
		if !supports {
			continue
		}
		provider := s.providers[model.ProviderID]
		if !s.providerRouteableLocked(provider, time.Now().UTC()) {
			continue
		}
		bestProvider = provider.ID
		bestModel = model.ID
		bestWeight = model.Weight
	}
	if bestProvider != "" {
		return bestProvider, bestModel
	}
	fallbackProvider, fallbackModel := s.defaultProviderLocked(capability)
	if provider := s.providers[fallbackProvider]; !s.providerRouteableLocked(provider, time.Now().UTC()) {
		return "starpage-local", "starpage-local-v1"
	}
	return fallbackProvider, fallbackModel
}

func (s *Service) upstreamCostMicrosLocked(modelID string) int64 {
	if model := s.models[strings.TrimSpace(modelID)]; model != nil {
		return model.UpstreamCostMicros
	}
	return 0
}

func (s *Service) pricingAmountsLocked(rule billing.PricingRule, userID, model, resolution string) (int64, int64, int) {
	standard := rule.Points
	member := rule.MemberPoints
	if variant, ok := rule.ResolutionPrices[strings.ToLower(strings.TrimSpace(resolution))]; ok && strings.TrimSpace(resolution) != "" {
		standard = variant.Points
		member = variant.MemberPoints
	}
	if variant, ok := rule.ModelPrices[strings.ToLower(strings.TrimSpace(model))]; ok && strings.TrimSpace(model) != "" {
		standard = variant.Points
		member = variant.MemberPoints
	}
	cost := standard
	discount := 0
	_, plan := s.activeSubscriptionLocked(userID)
	if plan != nil && plan.Level > 0 {
		cost = member
		if standard > 0 {
			discount = int((standard - member) * 100 / standard)
			if discount < 0 {
				discount = 0
			}
		}
	}
	return standard, cost, discount
}

// providerRouteableLocked applies both operator health and the automatic
// circuit. An expired open circuit is allowed through as a half-open probe; a
// successful job closes it, while another failure reopens it immediately.
func (s *Service) providerRouteableLocked(provider *ai.Provider, now time.Time) bool {
	if provider == nil || provider.Status != "healthy" || provider.Capacity <= 0 {
		return false
	}
	if provider.CircuitState != "open" {
		return true
	}
	return provider.CircuitRetryAt == nil || !provider.CircuitRetryAt.After(now)
}

func (s *Service) markProviderAttemptLocked(providerID string) {
	provider := s.providers[providerID]
	if provider == nil {
		return
	}
	now := time.Now().UTC()
	if provider.CircuitState == "open" && (provider.CircuitRetryAt == nil || !provider.CircuitRetryAt.After(now)) {
		provider.CircuitState = "half_open"
	}
}

func (s *Service) recordProviderFailureLocked(providerID string) {
	provider := s.providers[providerID]
	if provider == nil {
		return
	}
	now := time.Now().UTC()
	provider.LastCheckedAt = now
	if provider.CircuitState == "half_open" {
		provider.CircuitFailures = providerFailureThreshold
	} else {
		provider.CircuitFailures++
	}
	if provider.CircuitFailures < providerFailureThreshold {
		if provider.CircuitState == "" {
			provider.CircuitState = "closed"
		}
		return
	}
	retryAt := now.Add(providerCircuitCooldown)
	provider.CircuitState = "open"
	provider.CircuitOpenedAt = &now
	provider.CircuitRetryAt = &retryAt
	s.markDirtyLocked()
}

func (s *Service) recordProviderSuccessLocked(providerID string) {
	provider := s.providers[providerID]
	if provider == nil || (provider.CircuitState == "" && provider.CircuitFailures == 0) {
		return
	}
	provider.CircuitState = "closed"
	provider.CircuitFailures = 0
	provider.CircuitOpenedAt = nil
	provider.CircuitRetryAt = nil
	provider.LastCheckedAt = time.Now().UTC()
	s.markDirtyLocked()
}

func (s *Service) defaultProviderLocked(capability string) (string, string) {
	switch capability {
	case ai.CapStory, ai.CapStoryboard, ai.CapText, ai.CapModeration:
		return "starpage-text", "starpage-story-v1"
	case ai.CapImage, ai.CapPageImage, ai.CapCharacter, ai.CapImageEdit:
		return "starpage-image", "starpage-illustration-v2"
	case ai.CapCard:
		return "starpage-image", "starpage-illustration-v2"
	case ai.CapVideo:
		return "starpage-video", "starpage-motion-v1"
	case ai.CapTTS:
		return "starpage-audio", "starpage-narration-v1"
	default:
		return "starpage-local", "starpage-local-v1"
	}
}

func capabilityScene(capability string) string {
	switch capability {
	case ai.CapStory:
		return "AI 故事生成"
	case ai.CapStoryboard:
		return "AI 智能分镜"
	case ai.CapPageImage:
		return "AI 场景生图"
	case ai.CapCharacter:
		return "AI 角色形象"
	case ai.CapCard:
		return "AI 卡牌主图"
	case ai.CapTTS:
		return "AI 旁白配音"
	case ai.CapVideo:
		return "AI 视频生成"
	case ai.CapExport:
		return "作品导出"
	default:
		return "AI 创作工具"
	}
}

func capabilityQueue(capability string) string {
	switch capability {
	case ai.CapStory, ai.CapStoryboard, ai.CapText:
		return "queue:text"
	case ai.CapImage, ai.CapPageImage, ai.CapCharacter, ai.CapImageEdit:
		return "queue:image"
	case ai.CapCard:
		return "queue:image"
	case ai.CapVideo:
		return "queue:video"
	case ai.CapTTS:
		return "queue:audio"
	case ai.CapExport:
		return "queue:export"
	default:
		return "queue:default"
	}
}

func (s *Service) generateLocked(ownerID, workID, capability string, input map[string]any) (map[string]any, error) {
	prompt, _ := input["prompt"].(string)
	parameters, _ := input["parameters"].(map[string]any)
	provider, _ := input["provider"].(string)
	model, _ := input["model"].(string)
	switch capability {
	case ai.CapStory:
		if workID == "" {
			return nil, fmt.Errorf("故事生成需要绑定作品")
		}
		book := s.books[workID]
		work := s.works[workID]
		if book == nil || work == nil {
			return nil, fmt.Errorf("作品设定不存在")
		}
		// 重新生成会覆盖故事、角色和分镜；先固化编辑器现状，作者可随时从版本历史恢复。
		if document := s.documents[workID]; document != nil {
			s.addRevisionLocked(document, "AI 重新生成故事前快照", true)
		}
		generated := storyResult{}
		if gateway, gatewayErr := s.callAIGateway(capability, prompt, provider, model, workID, parameters); gatewayErr == nil {
			generated = normalizeGatewayStory(gateway, work.Style)
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway story generation failed; using local generator", "error", gatewayErr)
		}
		if generated.Story == "" {
			generated = generateStory(prompt, book, work.Style)
		}
		book.Synopsis = generated.Synopsis
		book.Moral = generated.Moral
		book.Story = generated.Story
		book.StoryVersion++
		book.Step = maxInt(book.Step, 2)
		book.Characters = generated.Characters
		for i := range book.Characters {
			if len(gatewayImageURLs([]string{book.Characters[i].ImageURL})) == 0 {
				book.Characters[i].ImageURL = s.createArtwork(
					book.Characters[i].Name+" "+book.Characters[i].Appearance,
					book.Characters[i].Style,
					"1:1",
				)
			}
		}
		book.Shots = generated.Shots
		book.UpdatedAt = time.Now().UTC()
		work.UpdatedAt = book.UpdatedAt
		return map[string]any{
			"story":      generated.Story,
			"synopsis":   generated.Synopsis,
			"moral":      generated.Moral,
			"characters": generated.Characters,
			"shots":      generated.Shots,
		}, nil
	case ai.CapStoryboard:
		if workID == "" {
			return nil, fmt.Errorf("分镜生成需要绑定作品")
		}
		book := s.books[workID]
		work := s.works[workID]
		if book == nil || work == nil {
			return nil, fmt.Errorf("作品设定不存在")
		}
		shots := []content.Shot{}
		if gateway, gatewayErr := s.callAIGateway(capability, prompt, provider, model, workID, parameters); gatewayErr == nil {
			shots = gateway.Shots
			for index := range shots {
				if shots[index].ID == "" {
					shots[index].ID = idgen.New("sht")
				}
				if shots[index].Index == 0 {
					shots[index].Index = index + 1
				}
				if shots[index].Status == "" {
					shots[index].Status = "ready"
				}
			}
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway storyboard generation failed; using local generator", "error", gatewayErr)
		}
		if len(shots) == 0 {
			shots = generateStoryboard(book.Story, book.Theme, book.AgeRange)
		}
		book.Shots = shots
		book.Step = maxInt(book.Step, 3)
		book.UpdatedAt = time.Now().UTC()
		work.UpdatedAt = book.UpdatedAt
		return map[string]any{"shots": shots}, nil
	case ai.CapImage, ai.CapPageImage, ai.CapImageEdit:
		count := intParameter(parameters, "count", 1)
		if count < 1 {
			count = 1
		}
		if count > 4 {
			count = 4
		}
		ratio := stringParameter(parameters, "ratio", "4:3")
		style := stringParameter(parameters, "style", "治愈手绘")
		// 场景生图必须带上角色设定，否则同一角色在不同页面会出现外观漂移。
		characterRefs := ""
		var referenceImages []string
		var characterSeed int64
		if capability == ai.CapPageImage && workID != "" {
			characterRefs, referenceImages, characterSeed = s.characterConsistencyLocked(workID)
			if characterRefs != "" {
				prompt = prompt + "。角色设定：" + characterRefs + fmt.Sprintf("。固定角色种子：%d", characterSeed)
			}
		}
		images := []string{}
		if gateway, gatewayErr := s.callAIGateway(capability, prompt, provider, model, workID, parameters); gatewayErr == nil {
			images = gatewayImageURLs(gateway.Images)
			if len(images) == 0 && gateway.ImageURL != "" {
				images = gatewayImageURLs([]string{gateway.ImageURL})
			}
			if len(images) > count {
				images = images[:count]
			}
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway image generation failed; using local generator", "error", gatewayErr)
		}
		if len(images) == 0 {
			images = make([]string, 0, count)
			for i := 0; i < count; i++ {
				imagePrompt := prompt
				if i > 0 {
					imagePrompt = fmt.Sprintf("%s，方案 %d", prompt, i+1)
				}
				images = append(images, s.createArtwork(imagePrompt, style, ratio))
			}
		}
		output := map[string]any{
			"images": images,
			"prompt": prompt,
			"style":  style,
		}
		if characterRefs != "" {
			output["characterRefs"] = characterRefs
			output["referenceImages"] = referenceImages
			output["seed"] = characterSeed
		}
		if workID != "" && (capability == ai.CapPageImage || stringParameter(parameters, "target", "") == "page") {
			pageID := stringParameter(parameters, "pageId", "")
			document := s.documents[workID]
			if document != nil {
				for i := range document.Pages {
					if pageID == "" || document.Pages[i].ID == pageID {
						document.Pages[i].Background = images[0]
						document.Pages[i].AudioStatus = ""
						document.Revision++
						document.UpdatedAt = time.Now().UTC()
						s.addRevisionLocked(document, "AI 生成场景", true)
						if work := s.works[workID]; work != nil {
							work.UpdatedAt = document.UpdatedAt
							if len(document.Pages) == 1 {
								work.CoverURL = images[0]
							}
						}
						break
					}
				}
			}
		}
		return output, nil
	case ai.CapVideo:
		return s.generateVideoLocked(ownerID, workID, prompt, provider, model, parameters)
	case ai.CapCard:
		return s.generateCardArtLocked(ownerID, workID, provider, model, parameters)
	case ai.CapCharacter:
		ratio := stringParameter(parameters, "ratio", "1:1")
		style := stringParameter(parameters, "style", "角色设定")
		imageURL := ""
		if gateway, gatewayErr := s.callAIGateway(capability, prompt, provider, model, workID, parameters); gatewayErr == nil {
			if urls := gatewayImageURLs(gateway.Images); len(urls) > 0 {
				imageURL = urls[0]
			} else if urls := gatewayImageURLs([]string{gateway.ImageURL}); len(urls) > 0 {
				imageURL = urls[0]
			}
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway character generation failed; using local generator", "error", gatewayErr)
		}
		if imageURL == "" {
			imageURL = s.createArtwork("角色形象 "+prompt, style, ratio)
		}
		if workID != "" {
			characterID := stringParameter(parameters, "characterId", "")
			if book := s.books[workID]; book != nil {
				for i := range book.Characters {
					if book.Characters[i].ID == characterID {
						book.Characters[i].ImageURL = imageURL
						book.Characters[i].Status = "ready"
					}
				}
				book.UpdatedAt = time.Now().UTC()
			}
		} else {
			characterID := stringParameter(parameters, "characterId", "")
			if character := s.characters[characterID]; character != nil && character.OwnerID == ownerID {
				character.ImageURL = imageURL
			}
		}
		return map[string]any{"images": []string{imageURL}, "imageUrl": imageURL}, nil
	case ai.CapText:
		answer := ""
		if gateway, gatewayErr := s.callAIGateway(capability, prompt, provider, model, workID, parameters); gatewayErr == nil {
			answer = strings.TrimSpace(gateway.Text)
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway text generation failed; using local generator", "error", gatewayErr)
		}
		if answer == "" {
			answer = generateChatReply(prompt)
		}
		return map[string]any{"text": answer, "reply": answer}, nil
	case ai.CapTTS:
		text := firstNonEmpty(prompt, stringParameter(parameters, "text", ""))
		pageID := stringParameter(parameters, "pageId", "")
		voice := stringParameter(parameters, "voice", "星野 · 温柔女声")
		speed := floatParameter(parameters, "speed", 1)
		providerVoice := voice
		if option, ok := s.voices[voice]; ok && option.ProviderVoiceID != "" {
			providerVoice = option.ProviderVoiceID
		}
		audioURL, mode, mimeType, err := s.synthesizeTTSTrackLocked(ownerID, text, providerVoice, speed)
		if err != nil {
			return nil, err
		}
		if workID != "" && pageID != "" {
			document := s.documents[workID]
			if document != nil {
				for i := range document.Pages {
					if document.Pages[i].ID == pageID {
						document.Pages[i].AudioStatus = "ready"
						document.Pages[i].AudioVoiceID = voice
						document.Pages[i].AudioURL = audioURL
						document.Revision++
						document.UpdatedAt = time.Now().UTC()
						break
					}
				}
			}
		}
		return map[string]any{
			"mode":        mode,
			"text":        text,
			"voice":       voice,
			"speed":       speed,
			"status":      "ready",
			"audioUrl":    audioURL,
			"downloadUrl": audioURL,
			"mimeType":    mimeType,
		}, nil
	case ai.CapExport:
		return s.processExportLocked(ownerID, workID, parameters)
	case ai.CapModeration:
		risk := assessRisk(prompt)
		return map[string]any{"result": "pass", "risk": risk}, nil
	default:
		return nil, fmt.Errorf("不支持的生成能力：%s", capability)
	}
}

func jobLink(job *ai.Job) string {
	if job.WorkID != "" {
		if kind, _ := job.Output["workType"].(string); kind == "video" {
			return "/create/video/" + job.WorkID
		}
		return "/editor/" + job.WorkID
	}
	return "/tools"
}

func sortJobs(items []ai.Job) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].CreatedAt.After(items[j-1].CreatedAt); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

func copyMap(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	return copyValue(input)
}

func stringParameter(values map[string]any, key, fallback string) string {
	if values == nil {
		return fallback
	}
	value, ok := values[key]
	if !ok {
		return fallback
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) != "" {
			return typed
		}
	case fmt.Stringer:
		return typed.String()
	}
	return fallback
}

func intParameter(values map[string]any, key string, fallback int) int {
	if values == nil {
		return fallback
	}
	switch typed := values[key].(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	}
	return fallback
}

func floatParameter(values map[string]any, key string, fallback float64) float64 {
	if values == nil {
		return fallback
	}
	switch typed := values[key].(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	}
	return fallback
}

func maxInt(first, second int) int {
	if first > second {
		return first
	}
	return second
}

func clonePages(pages []editor.Page) []editor.Page {
	return copyValue(pages)
}

func findPage(document *editor.Document, pageID string) *editor.Page {
	if document == nil {
		return nil
	}
	for i := range document.Pages {
		if document.Pages[i].ID == pageID {
			return &document.Pages[i]
		}
	}
	return nil
}

func contextError(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func ensureBookWork(work *content.Work) error {
	if work.Type != content.WorkTypeBook {
		return fmt.Errorf("该作品不是绘本")
	}
	return nil
}
