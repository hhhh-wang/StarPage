package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/worker"
	"github.com/hhhh-wang/starpage/internal/video"
)

type JobFilter struct {
	RequestID  string
	RequestKey string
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
	Revision         int64  `json:"revision,omitempty"`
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
	LocalPreview     bool   `json:"localPreview,omitempty"`
}

func isVideoExport(input ai.CreateJobInput) bool {
	return input.Capability == ai.CapExport && strings.EqualFold(stringParameter(input.Parameters, "format", ""), "mp4")
}

// 预估、下单和重试共用计费路径。视频按订阅次数结算，其他任务使用积分价格表。
func (s *Service) quoteJobLocked(ownerID string, input ai.CreateJobInput) (JobEstimate, error) {
	quote := JobEstimate{Capability: input.Capability, Tool: input.Tool}
	if isVideoExport(input) {
		quote.Name, quote.Unit = "视频合成", "次"
		quote.Provider, quote.Model = "renderer", "ffmpeg"
		return quote, nil
	}
	rule, ok := s.pricing[input.Capability]
	if !ok {
		return quote, apperr.BadRequest("该能力尚未配置价格")
	}
	quote.Name, quote.Unit = rule.Name, rule.Unit
	if input.Tool != "" && s.tools[input.Tool].Name != "" {
		tool := s.tools[input.Tool]
		quote.Name = tool.Name
		if input.Tool == "voice-clone" {
			rule = billing.PricingRule{Points: tool.Points, MemberPoints: tool.MemberPoints}
			quote.Unit = "次"
		}
	}
	if ai.UsesImageCanvas(input.Tool) && s.localImagePreview() {
		quote.LocalPreview = true
		quote.Provider, quote.Model = localProvider, localModel
		return quote, nil
	}
	provider, model, err := s.jobRouteLocked(input)
	if err != nil {
		return quote, err
	}
	quote.Provider, quote.Model = provider, model
	resolution := strings.ToLower(stringParameter(input.Parameters, "resolution", ""))
	quote.OriginalCost, quote.Cost, quote.DiscountPercent = s.pricingAmountsLocked(rule, ownerID, quote.Model, resolution)
	return quote, nil
}

func (s *Service) EstimateJob(ownerID string, input ai.CreateJobInput) (*JobEstimate, error) {
	// 余额视图会结算过期积分，需要持有写锁。
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(ownerID)
	if appErr != nil {
		return nil, appErr
	}
	input, toolErr := s.bindJobToolLocked(input)
	if toolErr != nil {
		return nil, toolErr
	}
	if err := s.validateCharacterJobLocked(ownerID, input); err != nil {
		return nil, err
	}
	capability := input.Capability
	toolKey := input.Tool
	if capability == "" {
		return nil, apperr.BadRequest("缺少生成能力类型")
	}
	if input.WorkID != "" {
		if _, appErr := s.currentWorkLocked(ownerID, input.WorkID); appErr != nil {
			return nil, appErr
		}
	}
	quote, err := s.quoteJobLocked(ownerID, input)
	if err != nil {
		return nil, err
	}
	account := s.accountViewLocked(ownerID)
	blockedReason := ""
	if capability == ai.CapTTS {
		if toolKey == "voice-clone" {
			if err := s.voicePermissionLocked(ownerID); err != nil {
				blockedReason = err.Error()
			}
		} else if _, err := s.speechVoiceLocked(ownerID, stringParameter(input.Parameters, "voice", "star-gentle")); err != nil {
			blockedReason = err.Error()
		}
	}
	if input.WorkID != "" && (capability == ai.CapPageImage || capability == ai.CapTTS) {
		if pageID := stringParameter(input.Parameters, "pageId", ""); pageID != "" {
			document := s.documents[input.WorkID]
			if generationPage(document, pageID) == nil {
				return nil, apperr.NotFound("生成目标页面不存在")
			}
			quote.Revision = document.Revision
		}
	}
	if ai.UsesImageCanvas(toolKey) && !quote.LocalPreview && strings.TrimSpace(s.cfg.AIGatewayURL) == "" {
		blockedReason = "图像处理通道暂未配置"
	}
	if isVideoExport(input) {
		if _, err := s.captureVideoExportLocked(ownerID, input); err != nil {
			blockedReason = err.Error()
		}
	} else if capability == ai.CapExport {
		if input.WorkID != "" {
			document, err := s.documentForExportLocked(ownerID, input.WorkID, input.Parameters)
			if err != nil {
				blockedReason = err.Error()
			} else {
				quote.Revision = document.Revision
			}
		}
	} else {
		if err := s.requireGuardianScopeLocked(user, "data_processing", "AI 生成"); err != nil {
			blockedReason = err.Error()
		}
		if blockedReason == "" {
			if err := minorContentError(user, input.Prompt); err != nil {
				blockedReason = err.Error()
			}
		}
	}
	quote.Balance, quote.Held = account.Balance, account.Held
	quote.Sufficient = account.Balance >= quote.Cost
	quote.CanRun = blockedReason == "" && quote.Sufficient
	quote.BlockedReason = blockedReason
	quote.QueueName = capabilityQueue(capability)
	quote.EstimatedSeconds = estimatedJobSeconds(capability)
	return &quote, nil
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
	return s.createJob(ownerID, input, nil)
}

func (s *Service) createJob(ownerID string, input ai.CreateJobInput, sample *VoiceCloneInput) (*ai.Job, error) {
	if input.AdminRetry != nil {
		input.RetryOf = input.AdminRetry.JobID
		if input.RequestID == "" {
			input.RequestID = input.AdminRetry.RequestID
		}
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	if input.RequestID == "" || len(input.RequestID) > 200 || strings.ContainsAny(input.RequestID, "\r\n\t") {
		input.RequestID = idgen.New("req")
	}
	if strings.TrimSpace(input.RequestKey) == "" {
		input.RequestKey = ai.RequestKeyFromTrace(input)
	}
	requestKey, requestHash, requestErr := ai.GenerationRequest(input)
	if requestErr != nil {
		return nil, apperr.BadRequest(requestErr.Error())
	}
	s.mu.RLock()
	_, ownerErr := s.currentUserLocked(ownerID)
	s.mu.RUnlock()
	if ownerErr != nil {
		return nil, ownerErr
	}
	if requestKey != "" && s.generationStore != nil && input.AdminRetry == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		existing, err := s.generationStore.LoadRequestedJob(ctx, ownerID, requestKey)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			if !input.MatchesRequest(existing, requestHash) {
				return nil, apperr.Conflict("生成请求标识已用于其他参数，请先查询原任务")
			}
			return existing, nil
		}
	}
	s.mu.RLock()
	if input.AdminRetry != nil {
		existing, err := s.adminRetryExistingLocked(ownerID, input.AdminRetry)
		if err != nil || existing != nil {
			s.mu.RUnlock()
			return existing, err
		}
	}
	if sample != nil && s.generationStore == nil {
		for _, existing := range s.jobsByID {
			if existing.OwnerID != ownerID || existing.RequestKey != requestKey {
				continue
			}
			result := copyValue(*existing)
			s.mu.RUnlock()
			if !input.MatchesRequest(&result, requestHash) {
				return nil, apperr.Conflict("此请求标识已用于其他录音")
			}
			return &result, nil
		}
	}
	input, toolErr := s.bindJobToolLocked(input)
	if toolErr == nil {
		toolErr = s.validateCharacterJobLocked(ownerID, input)
	}
	if toolErr == nil {
		_, toolErr = s.editAssetsLocked(ownerID, input.Tool, input.Parameters)
	}
	if toolErr == nil {
		toolErr = s.validateVoiceJobLocked(ownerID, input, sample)
	}
	s.mu.RUnlock()
	if toolErr != nil {
		return nil, toolErr
	}
	capability := input.Capability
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
	if requestKey != "" {
		if _, err := s.currentUserLocked(ownerID); err != nil {
			return nil, err
		}
		for _, existing := range s.jobsByID {
			if existing.OwnerID != ownerID || existing.RequestKey != requestKey {
				continue
			}
			if !input.MatchesRequest(existing, requestHash) {
				return nil, apperr.Conflict("生成请求标识已用于其他参数，请先查询原任务")
			}
			result := copyValue(*existing)
			return &result, nil
		}
	}
	// 外部审核期间工具可能被停用；扣分与入队前在同一写锁内再次检查。
	if input.AdminRetry != nil {
		existing, err := s.adminRetryExistingLocked(ownerID, input.AdminRetry)
		if err != nil || existing != nil {
			return existing, err
		}
	}
	input, toolErr = s.bindJobToolLocked(input)
	if toolErr != nil {
		return nil, toolErr
	}
	if err := s.validateCharacterJobLocked(ownerID, input); err != nil {
		return nil, err
	}
	if _, err := s.editAssetsLocked(ownerID, input.Tool, input.Parameters); err != nil {
		return nil, err
	}
	if err := s.validateVoiceJobLocked(ownerID, input, sample); err != nil {
		return nil, err
	}
	if capability == ai.CapCharacter && s.characterGeneratingLocked(stringParameter(input.Parameters, "characterId", "")) {
		return nil, apperr.Conflict("该角色已有进行中的生成任务")
	}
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
		if input.ExpectedRevision != nil {
			document := s.documents[input.WorkID]
			if document == nil || document.Revision != *input.ExpectedRevision {
				return nil, apperr.Conflict("页面已更新，请刷新作品后重新确认")
			}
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
	var exportSource *editor.ExportSource
	var videoSource *video.ExportSource
	if capability == ai.CapExport {
		var exportErr error
		if isVideoExport(input) {
			videoSource, exportErr = s.captureVideoExportLocked(ownerID, input)
		} else {
			exportSource, exportErr = s.captureExportSourceLocked(ownerID, input.WorkID, input.Parameters)
		}
		if exportErr != nil {
			return nil, exportErr
		}
	}
	creativeSource, sourceErr := s.captureCreativeGenerationSourceLocked(ownerID, input)
	if sourceErr != nil {
		return nil, sourceErr
	}
	quote, quoteErr := s.quoteJobLocked(ownerID, input)
	if quoteErr != nil {
		return nil, quoteErr
	}
	provider, model, cost := quote.Provider, quote.Model, quote.Cost
	if input.ExpectedCost != nil && *input.ExpectedCost != cost {
		return nil, apperr.Conflict("生成价格已变化，请重新确认积分")
	}
	if input.AdminRetry != nil && input.AdminRetry.ExpectedCost != cost {
		return nil, apperr.Conflict("重试价格已变化，请重新预估并确认")
	}
	jobID := idgen.New("job")
	var voice *personalVoice
	if sample != nil {
		if sample.ExpectedCost != cost {
			return nil, apperr.Conflict("语音克隆价格已变化，请重新确认积分")
		}
		if s.accountViewLocked(ownerID).Balance < cost {
			return nil, apperr.BadRequest("可用积分不足")
		}
		var err error
		voice, err = s.storeVoiceSampleLocked(ownerID, jobID, input, sample.Recording)
		if err != nil {
			return nil, err
		}
	}
	if err := s.reservePointsLocked(ownerID, cost, capabilityScene(capability), jobID); err != nil {
		if voice != nil {
			s.releaseVoiceSampleLocked(voice)
		}
		return nil, err
	}

	parameters := copyMap(input.Parameters)
	if voice != nil {
		delete(parameters, "sampleHash")
		s.recordVoiceConsentLocked(voice)
	}
	if input.Tool != "" {
		parameters["tool"] = input.Tool
	}
	now := time.Now().UTC()
	if !s.hasPersistentWorkerQueue() {
		// 系统时钟精度可能低于入队速度，避免同刻任务按随机 ID 反转先后次序。
		if !now.After(s.lastMemoryJobAt) {
			now = s.lastMemoryJobAt.Add(time.Nanosecond)
		}
		s.lastMemoryJobAt = now
	}
	job := &ai.Job{
		RequestID:  input.RequestID,
		RequestKey: requestKey, RequestHash: requestHash,
		CreativeSourceStamp: creativeSource,
		RetryOf:             input.RetryOf,
		ID:                  jobID,
		OwnerID:             ownerID,
		WorkID:              input.WorkID,
		Capability:          capability,
		Provider:            provider,
		Model:               model,
		Status:              ai.JobQueued,
		Progress:            0,
		Stage:               "等待执行",
		Input: map[string]any{
			"prompt":     strings.TrimSpace(input.Prompt),
			"parameters": parameters,
			"provider":   provider,
			"model":      model,
		},
		Cost:         cost,
		OriginalCost: quote.OriginalCost,
		Discount:     quote.DiscountPercent,
		QueueName:    capabilityQueue(capability),
		CreatedAt:    now,
	}
	if input.BatchPageCount > 0 && input.ExpectedRevision != nil {
		job.Input["batchPageNumber"] = input.BatchPageNumber
		job.Input["batchPageCount"] = input.BatchPageCount
		job.Input["batchRevision"] = *input.ExpectedRevision
	}
	if s.jobsByID == nil {
		s.jobsByID = map[string]*ai.Job{}
	}
	if s.jobCanceled == nil {
		s.jobCanceled = map[string]bool{}
	}
	s.jobsByID[job.ID] = job
	if exportSource != nil {
		exportSource.JobID = job.ID
		if s.exportSources == nil {
			s.exportSources = map[string]editor.ExportSource{}
		}
		s.exportSources[job.ID] = *exportSource
	}
	if videoSource != nil {
		videoSource.JobID = job.ID
		if s.videoExportSources == nil {
			s.videoExportSources = map[string]video.ExportSource{}
		}
		s.videoExportSources[job.ID] = *videoSource
	}
	if retry := input.AdminRetry; retry != nil {
		job.RetryRequestKey = retry.RequestKey
		job.RetryAdminID = retry.AdminID
		actor, _ := s.contentAdminActorLocked(identity.Actor{AdminID: retry.AdminID, RequestID: retry.RequestID}, "jobs.write")
		s.auditChangeLocked(actor, "admin.job.retry", "job", retry.JobID, "重试生成任务："+retry.Reason, nil, map[string]any{"createdJobId": job.ID, "cost": cost, "requestKey": retry.RequestKey})
	}
	if !s.cfg.ExternalWorker && !s.hasPersistentWorkerQueue() {
		s.enqueue(job.ID)
	}
	s.markDirtyLocked()
	s.recordUserEventLocked(ownerID, "generate", capability)
	result := copyValue(*job)
	return &result, nil
}

func (s *Service) GetJob(ownerID, jobID string) (*ai.Job, error) {
	if s.generationStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.generationStore.LoadJob(ctx, ownerID, jobID)
	}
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

func (s *Service) ListJobs(ownerID string, filter JobFilter) (*JobList, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 || filter.PageSize > 100 {
		filter.PageSize = 20
	}
	if s.generationStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		page, err := s.generationStore.LoadJobPage(ctx, ownerID, ai.JobQuery{RequestID: filter.RequestID, RequestKey: filter.RequestKey, Status: filter.Status, Capability: filter.Capability, Tool: filter.Tool, Page: filter.Page, PageSize: filter.PageSize})
		if err != nil {
			return nil, err
		}
		return &JobList{Items: page.Items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
	}
	var rows []ai.Job
	s.mu.RLock()
	for _, job := range s.jobsByID {
		if job.OwnerID == ownerID {
			rows = append(rows, copyValue(*job))
		}
	}
	s.mu.RUnlock()
	items := make([]ai.Job, 0)
	for _, job := range rows {
		if filter.RequestID != "" && job.RequestID != filter.RequestID {
			continue
		}
		if filter.RequestKey != "" && job.RequestKey != filter.RequestKey {
			continue
		}
		if filter.Status != "" && filter.Status != "all" && job.Status != filter.Status {
			continue
		}
		if filter.Capability != "" && job.Capability != filter.Capability {
			continue
		}
		if filter.Tool != "" && filter.Tool != "all" && jobToolKey(&job) != filter.Tool {
			continue
		}
		items = append(items, job)
	}
	sortJobs(items)
	total := len(items)
	lastPage := 1
	if total > 0 {
		lastPage = (total-1)/filter.PageSize + 1
	}
	if filter.Page > lastPage {
		filter.Page = lastPage
	}
	start := (filter.Page - 1) * filter.PageSize
	if start > total {
		start = total
	}
	end := start + filter.PageSize
	if end > total {
		end = total
	}
	return &JobList{Items: items[start:end], Total: total, Page: filter.Page, PageSize: filter.PageSize}, nil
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
	return s.cancelJobLocked(ownerID, jobID)
}

func (s *Service) cancelJobLocked(ownerID, jobID string) (*ai.Job, error) {
	job := s.jobsByID[jobID]
	if job == nil || job.OwnerID != ownerID {
		return nil, apperr.NotFound("生成任务不存在")
	}
	candidate, err := ai.PrepareCancellation(*job, time.Now())
	if err != nil {
		return nil, err
	}
	if err := s.releasePointsLocked(ownerID, job.Cost, "取消生成任务", job.ID); err != nil {
		return nil, err
	}
	*job = candidate
	s.jobCanceled[job.ID] = true
	s.finishVoiceJobLocked(job, nil)
	delete(s.videoExportSources, job.ID)
	s.markDirtyLocked()
	result := copyValue(*job)
	return &result, nil
}

type JobRetryConfirmation struct {
	ExpectedCost     *int64 `json:"expectedCost"`
	ExpectedRevision *int64 `json:"expectedRevision"`
}

func (s *Service) RetryJob(ownerID, jobID string, requestIDs ...string) (*ai.Job, error) {
	return s.RetryJobConfirmed(ownerID, jobID, firstRequestID(requestIDs), JobRetryConfirmation{})
}

func (s *Service) RetryJobConfirmed(ownerID, jobID, requestID string, confirmed JobRetryConfirmation) (*ai.Job, error) {
	s.mu.RLock()
	job := s.jobsByID[jobID]
	if job == nil || job.OwnerID != ownerID {
		s.mu.RUnlock()
		return nil, apperr.NotFound("生成任务不存在")
	}
	input, err := ai.RetryInput(*job)
	s.mu.RUnlock()
	if err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	if confirmed.ExpectedCost != nil && *confirmed.ExpectedCost < 0 {
		return nil, apperr.BadRequest("确认积分不能为负数")
	}
	if confirmed.ExpectedRevision != nil {
		pageJob := (input.Capability == ai.CapPageImage || input.Capability == ai.CapTTS) && stringParameter(input.Parameters, "pageId", "") != ""
		documentExport := input.Capability == ai.CapExport && !isVideoExport(input)
		if *confirmed.ExpectedRevision < 1 || input.WorkID == "" || (!pageJob && !documentExport) {
			return nil, apperr.BadRequest("当前任务不能使用该文档版本")
		}
	}
	input.RequestID = requestID
	input.RetryOf = jobID
	input.ExpectedRevision = confirmed.ExpectedRevision
	input.ExpectedCost = confirmed.ExpectedCost
	return s.CreateJob(ownerID, input)
}

func firstRequestID(values []string) string {
	if len(values) > 0 {
		return values[0]
	}
	return ""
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
	delete(s.jobExecutions, jobID)
	delete(s.canceledUsage, jobID)
	delete(s.jobCanceled, jobID)
	delete(s.videoExportSources, jobID)
	s.markDirtyLocked()
	return nil
}

func (s *Service) processJob(jobID string) error {
	return s.processMemoryJob(jobID, true)
}

func (s *Service) processMemoryJob(jobID string, fromQueue bool) error {
	if s.ctx != nil && s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	if s.hasPersistentWorkerQueue() {
		return apperr.Conflict("外部任务必须使用当前认领租约执行")
	}
	s.mu.Lock()
	if fromQueue {
		jobID = s.readyMemoryJobLocked(jobID)
	}
	release, err := s.claimMemoryJobLocked(jobID)
	s.mu.Unlock()
	if err != nil || release == nil {
		return err
	}
	defer release()
	parent := s.ctx
	if parent == nil {
		parent = context.Background()
	}
	return s.processJobContext(parent, jobID)
}

func (s *Service) processJobContext(parent context.Context, jobID string) error {
	var started *ai.Job
	var execution ai.Execution
	var plan *generationPlan
	var planErr error
	executionKey, takeover := database.WorkerExecutionKey(parent)
	if !takeover {
		sum := sha256.Sum256([]byte(idgen.New("execution")))
		executionKey = fmt.Sprintf("%x", sum)
	}
	if err := s.runBackgroundStateStepContext(parent, "job start", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		job := s.jobsByID[jobID]
		if job == nil || s.jobCanceled[jobID] {
			return nil
		}
		candidate, nextExecution, changed, err := ai.PrepareExecution(*job, s.jobExecutions[jobID], executionKey, takeover, time.Now())
		if err != nil || !changed {
			return err
		}
		if s.jobExecutions == nil {
			s.jobExecutions = map[string]ai.Execution{}
		}
		if takeover && job.Status == ai.JobRunning {
			s.releaseProviderProbeLocked(job.Provider, s.jobExecutions[jobID].Key)
		}
		*job, execution = candidate, nextExecution
		s.jobExecutions[jobID] = execution
		s.markDirtyLocked()
		value := copyValue(*job)
		started = &value
		return nil
	}); err != nil {
		return err
	}
	if started == nil || !s.wait(jobID, 320*time.Millisecond) {
		return nil
	}
	progressed := false
	if err := s.runBackgroundStateStepContext(parent, "job progress", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		job := s.jobsByID[jobID]
		if job == nil || !ai.ExecutionMatches(*job, s.jobExecutions[jobID], execution) {
			return nil
		}
		job.Progress, job.Stage = 48, "生成内容"
		if job.Capability != ai.CapExport && job.Capability != ai.CapModeration {
			planErr = s.generationAccessLocked(job)
		}
		if planErr == nil {
			plan, planErr = s.prepareGenerationPlanLocked(*job)
		}
		s.markDirtyLocked()
		progressed = true
		return nil
	}); err != nil {
		return err
	}
	if !progressed || !s.wait(jobID, 520*time.Millisecond) {
		return nil
	}
	prepared := preparedGeneration{}
	dispatch := workerDispatch{job: started, execution: execution, plan: plan}
	if planErr == nil {
		var err error
		ctx := context.WithValue(parent, workerDispatchKey{}, &dispatch)
		prepared, err = s.executeWorkerPlan(ctx, started, plan)
		if dispatch.attempt.probe {
			defer s.abandonProviderProbe(dispatch.attempt)
		}
		if err == nil {
			err = dispatch.err
		}
		if err != nil {
			return s.finishStoppedGeneration(parent, &dispatch, err)
		}
		if dispatch.rejected != nil {
			planErr = dispatch.rejected
			plan = nil
			prepared = preparedGeneration{}
		}
	}
	if err := parent.Err(); err != nil {
		return s.finishStoppedGeneration(parent, &dispatch, err)
	}
	if s.ctx != nil && s.ctx.Err() != nil {
		return s.finishStoppedGeneration(parent, &dispatch, s.ctx.Err())
	}
	var canceled bool
	err := s.runBackgroundStateStepContext(parent, "job result", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		job := s.jobsByID[jobID]
		if job == nil || !ai.ExecutionMatches(*job, s.jobExecutions[jobID], execution) {
			canceled = job != nil && job.Status == ai.JobCanceled
			return nil
		}
		if job.Cost > 0 {
			_, settlement, err := billing.PrepareSettlement(*s.accountLocked(job.OwnerID), job.Cost, job.ID, s.reservationLedgerLocked(job.OwnerID, job.ID), time.Now())
			if err != nil {
				return err
			}
			if settlement == nil {
				return apperr.Conflict("当前任务预扣已结束，请先核对积分账本")
			}
		}
		s.markDirtyLocked()
		job.Progress, job.Stage = 82, "保存结果"
		contacted := prepared.contactedProvider()
		upstreamFailed := contacted && prepared.upstreamFailed()
		if upstreamFailed {
			s.recordProviderFailureLocked(dispatch.attempt)
		} else if contacted {
			s.recordProviderSuccessLocked(dispatch.attempt)
		} else if dispatch.attempt.probe {
			s.releaseProviderProbeLocked(job.Provider, execution.Key)
		}
		var output map[string]any
		generationErr := planErr
		if generationErr == nil {
			parameters, _ := plan.Input["parameters"].(map[string]any)
			stamp, err := s.generationSourceStampLocked(*job, parameters)
			if err != nil {
				generationErr = err
			} else if stamp != plan.SourceStamp {
				generationErr = apperr.Conflict("生成期间目标内容已更新，结果未应用。请确认最新内容后重新生成。")
			}
		}
		if generationErr == nil {
			if plan.Voice != nil {
				generationErr = prepared.InputErr
				if generationErr == nil {
					output, generationErr = s.voiceOutputLocked(plan.Voice, prepared.Cloned)
				}
			} else if plan.Video != nil {
				output, generationErr = s.applyVideoExportLocked(*job, plan.Video, prepared.Export)
			} else if job.Capability == ai.CapExport {
				output, generationErr = s.applyDocumentExportLocked(*job, prepared.Export)
			} else {
				output, generationErr = s.generateLocked(started.OwnerID, started.WorkID, started.Capability, plan.Input, prepared)
			}
		}
		cost := s.attemptCost(plan, prepared)
		if generationErr != nil {
			var businessError *apperr.Error
			permanent := errors.As(generationErr, &businessError) && businessError.Status < 500
			retried := false
			if !permanent {
				var transitionErr error
				retried, transitionErr = s.retryJobAfterFailureLocked(job, execution, generationErr, upstreamFailed)
				if errors.Is(transitionErr, errNoJobRoute) {
					generationErr = errNoJobRoute
				} else if transitionErr != nil {
					return transitionErr
				}
			}
			if retried {
				s.jobExecutions[jobID] = job.RecordAttemptCost(execution, cost, prepared.TimedOut)
				return nil
			}
			candidate, transitionErr := ai.PrepareExecutionFailure(*job, s.jobExecutions[jobID], execution, generationErr.Error(), false, "", "", time.Now())
			if transitionErr != nil {
				return transitionErr
			}
			if err := s.releasePointsLocked(started.OwnerID, started.Cost, "生成失败退回", job.ID); err != nil {
				return err
			}
			*job = candidate
			s.jobExecutions[jobID] = job.RecordAttemptCost(execution, cost, prepared.TimedOut)
			s.finishVoiceJobLocked(job, nil)
			s.notifyJobFailureLocked(job)
			return nil
		}
		candidate, err := ai.PrepareExecutionSuccess(*job, s.jobExecutions[jobID], execution, output, job.CostMicros, time.Now())
		if err != nil {
			return err
		}
		if err := s.settlePointsLocked(started.OwnerID, started.Cost, job.ID); err != nil {
			return err
		}
		*job = candidate
		s.finishVoiceJobLocked(job, prepared.Cloned)
		s.jobExecutions[jobID] = job.RecordAttemptCost(execution, cost, prepared.TimedOut)
		delete(s.videoExportSources, job.ID)
		s.addNotificationLocked(started.OwnerID, "job", "生成任务完成", "作品内容已经准备好，可以继续编辑或发布。", jobLink(job))
		return nil
	})
	// 另一实例也可能在读取快照之后抢先提交取消。保留原提交错误，同时核对已提交的终态。
	if dispatch.reportedCost.Source == ai.CostReported && (canceled || err != nil) {
		return s.finishStoppedGeneration(parent, &dispatch, err)
	}
	return err
}

const (
	maxAutomaticAttempts     = 3
	providerFailureThreshold = 3
	providerCircuitCooldown  = 2 * time.Minute
)

// 本地暂时失败沿用有效路由及上游幂等请求。换路只改下一次认领的目标，保留原始请求和预扣。
func (s *Service) retryJobAfterFailureLocked(job *ai.Job, execution ai.Execution, cause error, upstreamFailed bool) (bool, error) {
	nextProvider, nextModel := job.Provider, job.Model
	if job.Capability != ai.CapExport && job.Capability != ai.CapModeration && job.Provider != localProvider &&
		(upstreamFailed || !s.jobRouteAvailableLocked(job)) {
		nextProvider, nextModel = s.failoverRouteLocked(job.Capability, job.Provider, job.Model)
		if nextProvider == "" {
			return false, errNoJobRoute
		}
	}
	if job.Attempts >= maxAutomaticAttempts {
		return false, nil
	}
	candidate, err := ai.PrepareExecutionFailure(*job, s.jobExecutions[job.ID], execution, cause.Error(), true, nextProvider, nextModel, time.Now())
	if err != nil {
		return false, err
	}
	*job = candidate
	job.Stage = fmt.Sprintf("自动重试（第 %d 次）", job.Attempts+1)
	s.markDirtyLocked()
	if !s.cfg.ExternalWorker && !s.hasPersistentWorkerQueue() {
		go s.enqueue(job.ID)
	}
	return true, nil
}

func (s *Service) ProcessJobNow(jobID string) (*ai.Job, error) {
	s.mu.RLock()
	job := s.jobsByID[jobID]
	s.mu.RUnlock()
	if job == nil {
		return nil, apperr.NotFound("生成任务不存在")
	}
	if err := s.processMemoryJob(jobID, false); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	job = s.jobsByID[jobID]
	if job == nil {
		return nil, apperr.NotFound("生成任务不存在")
	}
	result := copyValue(*job)
	return &result, nil
}

func (s *Service) ProcessLeasedJob(ctx context.Context, jobID, leaseToken string) (*ai.Job, error) {
	ctx, err := s.leasedJobContext(ctx, jobID, leaseToken)
	if err != nil {
		return nil, err
	}
	if job, handled, err := s.processPublicationModeration(ctx, jobID, false); handled {
		return job, err
	}
	if err := s.processJobContext(ctx, jobID); err != nil {
		return nil, workerJobError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	job := s.jobsByID[jobID]
	if job == nil {
		return nil, apperr.NotFound("生成任务不存在")
	}
	result := copyValue(*job)
	return &result, nil
}

func (s *Service) leasedJobContext(ctx context.Context, jobID, leaseToken string) (context.Context, error) {
	if s.ctx != nil && s.ctx.Err() != nil {
		return nil, s.ctx.Err()
	}
	if !s.hasPersistentWorkerQueue() {
		return nil, apperr.ServiceUnavailable("当前未启用持久 Worker 队列")
	}
	if strings.TrimSpace(leaseToken) == "" {
		return nil, apperr.Conflict("缺少当前任务租约，请重新认领")
	}
	return database.WithWorkerLease(ctx, jobID, leaseToken), nil
}

func (s *Service) FailLeasedJob(ctx context.Context, jobID, leaseToken string) (*ai.Job, error) {
	ctx, err := s.leasedJobContext(ctx, jobID, leaseToken)
	if err != nil {
		return nil, err
	}
	if job, handled, err := s.processPublicationModeration(ctx, jobID, true); handled {
		return job, err
	}
	var result *ai.Job
	if err := s.runBackgroundStateStepContext(ctx, "worker job failure", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		job := s.jobsByID[jobID]
		if job == nil {
			return apperr.NotFound("生成任务不存在")
		}
		candidate, changed, err := ai.PrepareExecutionAbort(*job, time.Now())
		if err != nil {
			return err
		}
		if changed {
			if err := s.releasePointsLocked(job.OwnerID, job.Cost, "任务执行失败退回", job.ID); err != nil {
				return err
			}
			*job = candidate
			s.finishVoiceJobLocked(job, nil)
			s.notifyJobFailureLocked(job)
			s.markDirtyLocked()
		}
		value := copyValue(*job)
		result = &value
		return nil
	}); err != nil {
		return nil, workerJobError(err)
	}
	return result, nil
}

func workerJobError(err error) error {
	if errors.Is(err, database.ErrCanceledUsageUnconfirmed) {
		return apperr.WithCause(apperr.New(503, worker.CanceledUsageUnconfirmedCode, "任务已取消，供应商用量回执未确认"), err)
	}
	var business *apperr.Error
	if errors.As(err, &business) {
		return err
	}
	if errors.Is(err, database.ErrWorkerLeaseLost) {
		return apperr.WithCause(apperr.Conflict("任务租约已失效，请重新认领后执行"), err)
	}
	var unconfirmed *database.StateCommitUnconfirmedError
	if errors.As(err, &unconfirmed) {
		return apperr.WithCause(apperr.CommitUnconfirmed(), err)
	}
	return apperr.WithCause(apperr.ServiceUnavailable("任务步骤暂未保存，请查询当前任务后重试"), err)
}

func (s *Service) failoverRouteLocked(capability, failedProvider, failedModel string) (string, string) {
	// 同一模型迁移到另一供应商后是新路线，仍可参与当前能力的优先级排序。
	if model := s.models[failedModel]; model != nil && model.ProviderID != failedProvider {
		failedModel = ""
	}
	if model := s.routedModelLocked(capability, "", "", failedModel); model != nil {
		return model.ProviderID, model.ID
	}
	if model := s.routedModelLocked(capability, failedProvider, failedModel, ""); model != nil {
		return model.ProviderID, model.ID
	}
	return "", ""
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
	account := s.accountLocked(userID)
	now := time.Now().UTC()
	s.expireAccountLocked(account, now)
	candidate, entry, err := billing.PrepareReservation(*account, cost, refID, scene, s.reservationLedgerLocked(userID, refID), now)
	if err != nil {
		return err
	}
	if entry != nil {
		*account = candidate
		s.appendLedgerLocked(*entry)
	}
	return nil
}

func (s *Service) settlePointsLocked(userID string, cost int64, refID string) error {
	account := s.accountLocked(userID)
	candidate, entry, err := billing.PrepareSettlement(*account, cost, refID, s.reservationLedgerLocked(userID, refID), time.Now())
	if err != nil {
		return err
	}
	if entry != nil {
		*account = candidate
		s.appendLedgerLocked(*entry)
	}
	return nil
}

func (s *Service) releasePointsLocked(userID string, cost int64, scene, refID string) error {
	account := s.accountLocked(userID)
	candidate, entry, err := billing.PrepareRelease(*account, cost, refID, scene, s.reservationLedgerLocked(userID, refID), time.Now())
	if err != nil {
		return err
	}
	if entry != nil {
		*account = candidate
		s.appendLedgerLocked(*entry)
		s.expireAccountLocked(account, entry.CreatedAt)
	}
	return nil
}

func (s *Service) reservationLedgerLocked(userID, refID string) []billing.LedgerEntry {
	var entries []billing.LedgerEntry
	for _, entry := range s.ledger {
		if entry != nil && entry.UserID == userID && entry.RefID == refID {
			entries = append(entries, *entry)
		}
	}
	return entries
}

const (
	localProvider = "starpage-local"
	localModel    = "starpage-local-v1"
)

func (s *Service) jobModelSupportsLocked(model *ai.ModelInfo, capability string) bool {
	if model == nil || !model.Enabled || s.providers[model.ProviderID] == nil {
		return false
	}
	if capability == ai.CapTTS && model.ProviderID != ai.SpeechProviderID {
		return false
	}
	// 既有目录中，卡牌与审核任务分别借用插画和故事模型。
	return containsString(model.Capabilities, capability) ||
		capability == ai.CapCard && containsString(model.Capabilities, ai.CapImage) ||
		capability == ai.CapModeration && containsString(model.Capabilities, ai.CapStory)
}

func (s *Service) preferModelLocked(candidate, current *ai.ModelInfo, capability string) bool {
	if current == nil {
		return true
	}
	direct := containsString(candidate.Capabilities, capability)
	if direct != containsString(current.Capabilities, capability) {
		return direct
	}
	if candidate.Weight != current.Weight {
		return candidate.Weight > current.Weight
	}
	priority, previous := s.providers[candidate.ProviderID].Priority, s.providers[current.ProviderID].Priority
	if priority != previous {
		return priority < previous
	}
	return candidate.ID < current.ID
}

// 报价、创建与自动重试共用已启用的模型目录及通道状态。
func (s *Service) routedModelLocked(capability, providerID, modelID, exclude string) *ai.ModelInfo {
	var best *ai.ModelInfo
	now := time.Now().UTC()
	for _, model := range s.models {
		if !s.jobModelSupportsLocked(model, capability) || model.ID == exclude {
			continue
		}
		if modelID != "" && model.ID != modelID || providerID != "" && model.ProviderID != providerID {
			continue
		}
		if s.providerRouteableLocked(s.providers[model.ProviderID], now) && s.preferModelLocked(model, best, capability) {
			best = model
		}
	}
	return best
}

func (s *Service) jobRouteLocked(input ai.CreateJobInput) (string, string, error) {
	provider, model := strings.TrimSpace(input.Provider), strings.TrimSpace(input.Model)
	// 历史任务可能来自本地环境。重试时按当前可用通道重新解析。
	if provider == localProvider && model == localModel {
		provider, model = "", ""
	}
	selected := s.routedModelLocked(input.Capability, provider, model, "")
	if selected != nil {
		return selected.ProviderID, selected.ID, nil
	}
	if provider != "" || model != "" {
		return "", "", apperr.BadRequest("所选模型与当前能力或可用供应商不匹配，请重新选择")
	}
	if ai.UsesImageCanvas(input.Tool) || input.Tool == "voice-clone" || input.Capability == ai.CapTTS && isPersonalVoice(input.Parameters) {
		return "", "", apperr.ServiceUnavailable("当前生成通道暂不可用，请稍后重试")
	}
	return localProvider, localModel, nil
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

// 报价、排队只看可用性。旧半开状态没有探测归属，冷却到期后也允许重新探测。
func (s *Service) providerRouteableLocked(provider *ai.Provider, now time.Time) bool {
	if provider == nil || provider.Status != "healthy" || provider.Capacity <= 0 {
		return false
	}
	switch provider.CircuitState {
	case "", "closed":
		return true
	case "half_open":
		if s.providerEpochs[provider.ID] != "" && provider.CircuitRetryAt == nil {
			return false
		}
	case "open":
	default:
		return false
	}
	return provider.CircuitRetryAt == nil || !provider.CircuitRetryAt.After(now)
}

func (s *Service) markProviderAttemptLocked(providerID, executionKey string, deadline time.Time) providerAttempt {
	provider := s.providers[providerID]
	attempt := providerAttempt{providerID: providerID, epoch: s.providerEpochs[providerID]}
	if provider.CircuitState != "open" && provider.CircuitState != "half_open" {
		return attempt
	}
	if s.providerEpochs == nil {
		s.providerEpochs = make(map[string]string)
	}
	attempt.probe, attempt.epoch = true, executionKey
	s.providerEpochs[providerID] = executionKey
	provider.CircuitState = "half_open"
	provider.CircuitRetryAt = nil
	if s.hasPersistentWorkerQueue() && !deadline.IsZero() {
		until := deadline.UTC()
		provider.CircuitRetryAt = &until
	}
	s.markDirtyLocked()
	return attempt
}

func (s *Service) recordProviderFailureLocked(attempt providerAttempt) {
	provider := s.currentProviderAttemptLocked(attempt)
	if provider == nil {
		return
	}
	now := time.Now().UTC()
	provider.LastCheckedAt = now
	if attempt.probe {
		provider.CircuitFailures = providerFailureThreshold
	} else {
		provider.CircuitFailures++
	}
	s.markDirtyLocked()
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
}

func (s *Service) recordProviderSuccessLocked(attempt providerAttempt) {
	provider := s.currentProviderAttemptLocked(attempt)
	if provider == nil || provider.Status != "healthy" {
		return
	}
	provider.CircuitState = "closed"
	provider.CircuitFailures = 0
	provider.CircuitOpenedAt = nil
	provider.CircuitRetryAt = nil
	provider.LastCheckedAt = time.Now().UTC()
	s.markDirtyLocked()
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

func (s *Service) generateLocked(ownerID, workID, capability string, input map[string]any, prepared preparedGeneration) (map[string]any, error) {
	if prepared.InputErr != nil {
		return nil, prepared.InputErr
	}
	prompt, _ := input["prompt"].(string)
	parameters, _ := input["parameters"].(map[string]any)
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
		if gateway, gatewayErr := prepared.Gateway.output(); gatewayErr == nil {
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
			book.Characters[i].ImageURL = gatewayImageURL(book.Characters[i].ImageURL)
			if book.Characters[i].ImageURL == "" {
				book.Characters[i].ImageURL = s.createArtwork(
					book.Characters[i].Name+" "+book.Characters[i].Appearance,
					book.Characters[i].Style,
					"1:1",
					ownerID,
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
		if gateway, gatewayErr := prepared.Gateway.output(); gatewayErr == nil {
			shots = gateway.Shots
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
		if preview := prepared.Preview; preview != nil {
			var err error
			images, err = s.storeEditedImagesLocked(ownerID, &preview.Reference, preview.Pictures)
			if err != nil {
				return nil, err
			}
		} else if gateway, gatewayErr := prepared.Gateway.output(); gatewayErr == nil {
			images = gateway.Images
			if len(images) > count {
				images = images[:count]
			}
		} else if ai.UsesImageCanvas(stringParameter(parameters, "tool", "")) {
			return nil, apperr.ServiceUnavailable("图像处理通道未返回有效结果")
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway image generation failed; using local generator", "error", gatewayErr)
		}
		if len(images) != count && ai.UsesImageCanvas(stringParameter(parameters, "tool", "")) {
			return nil, apperr.ServiceUnavailable("图像处理通道返回的可用图片数量不足")
		}
		if len(images) == 0 {
			images = make([]string, 0, count)
			for i := 0; i < count; i++ {
				imagePrompt := prompt
				if i > 0 {
					imagePrompt = fmt.Sprintf("%s，方案 %d", prompt, i+1)
				}
				images = append(images, s.createArtwork(imagePrompt, style, ratio, ownerID))
			}
		}
		output := map[string]any{
			"images": images,
			"prompt": prompt,
			"style":  style,
		}
		if prepared.Preview != nil {
			output["mode"] = "local-preview"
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
		return s.generateVideoLocked(ownerID, workID, prompt, parameters, prepared.Gateway)
	case ai.CapCard:
		return s.generateCardArtLocked(ownerID, workID, parameters, prepared.Gateway)
	case ai.CapCharacter:
		ratio := stringParameter(parameters, "ratio", "1:1")
		style := stringParameter(parameters, "style", "角色设定")
		imageURL := ""
		if gateway, gatewayErr := prepared.Gateway.output(); gatewayErr == nil {
			imageURL = gateway.Images[0]
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway character generation failed; using local generator", "error", gatewayErr)
		}
		if imageURL == "" {
			imageURL = s.createArtwork("角色形象 "+prompt, style, ratio, ownerID)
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
			if err := s.applyLibraryPortraitLocked(ownerID, characterID, imageURL); err != nil {
				return nil, err
			}
		}
		return map[string]any{"images": []string{imageURL}, "imageUrl": imageURL}, nil
	case ai.CapText:
		answer := ""
		if gateway, gatewayErr := prepared.Gateway.output(); gatewayErr == nil {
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
		voice := stringParameter(parameters, "voice", "star-gentle")
		speed := floatParameter(parameters, "speed", 1)
		audioURL, mode, mimeType, err := s.storePreparedSpeechLocked(ownerID, prepared.Speech)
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
		return nil, apperr.Internal("文档导出必须通过独立渲染步骤执行")
	case ai.CapModeration:
		risk := assessRisk(prompt)
		return map[string]any{"result": "pass", "risk": risk}, nil
	default:
		return nil, fmt.Errorf("不支持的生成能力：%s", capability)
	}
}

func (s *Service) notifyJobFailureLocked(job *ai.Job) {
	delete(s.videoExportSources, job.ID)
	if jobToolKey(job) == "voice-clone" {
		s.addNotificationLocked(job.OwnerID, "job", "个人音色创建失败", "已释放本次预扣积分。请重新确认授权并录制本人声音。", "/tools/voice-clone")
		return
	}
	message := "积分已自动退回。你可以打开任务中心重试。"
	if job.Cost == 0 {
		message = "请在任务中心查看失败原因并重试。"
	}
	s.addNotificationLocked(job.OwnerID, "job", "生成任务失败", message, "/jobs")
}

func jobLink(job *ai.Job) string {
	if job.Capability == ai.CapExport {
		return "/jobs?job=" + job.ID
	}
	if job.WorkID != "" {
		if kind, _ := job.Output["workType"].(string); kind == "video" {
			return "/create/video/" + job.WorkID
		}
		return "/editor/" + job.WorkID
	}
	return "/tools"
}

func sortJobs(items []ai.Job) {
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ID > items[j].ID
	})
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
		return fmt.Errorf("该作品不是星页")
	}
	return nil
}
