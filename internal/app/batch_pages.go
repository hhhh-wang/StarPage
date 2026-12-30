package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type BatchPageGeneration struct {
	Revision        int64    `json:"revision"`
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

type BatchPageConfirmation struct {
	ExpectedRevision  *int64 `json:"expectedRevision"`
	ExpectedTotalCost *int64 `json:"expectedTotalCost"`
}

func (s *Service) EstimateBatchPages(ownerID, workID string) (*BatchPageGeneration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.estimateBatchPagesLocked(ownerID, workID)
}

func (s *Service) estimateBatchPagesLocked(ownerID, workID string) (*BatchPageGeneration, error) {
	if _, err := s.currentWorkLocked(ownerID, workID); err != nil {
		return nil, err
	}
	document := s.documents[workID]
	if document == nil || len(document.Pages) == 0 {
		return nil, apperr.BadRequest("请先完成至少一页内容再批量生成")
	}
	quote, err := s.quoteJobLocked(ownerID, ai.CreateJobInput{Capability: ai.CapPageImage, WorkID: workID})
	if err != nil {
		return nil, err
	}
	account := s.accountViewLocked(ownerID)
	total := quote.Cost * int64(len(document.Pages))
	return &BatchPageGeneration{
		Revision: document.Revision, PageCount: len(document.Pages),
		CostPerPage: quote.Cost, TotalCost: total,
		OriginalCost:    quote.OriginalCost * int64(len(document.Pages)),
		DiscountPercent: quote.DiscountPercent,
		Balance:         account.Balance, CanRun: account.Balance >= total,
	}, nil
}

// 重放时按原批次返回实际建单结果。首批预扣后的余额和成图后的新版号不应阻断原请求。
func (s *Service) originalPageBatchLocked(ownerID, workID, requestID string, expected BatchPageConfirmation) (*BatchPageGeneration, error) {
	var jobs []ai.Job
	hasUnmarkedJob := false
	for _, job := range s.jobsByID {
		if job.OwnerID != ownerID || job.WorkID != workID || job.RequestID != requestID || job.Capability != ai.CapPageImage {
			continue
		}
		if intParameter(job.Input, "batchPageCount", 0) > 0 {
			jobs = append(jobs, copyValue(*job))
		} else {
			hasUnmarkedJob = true
		}
	}
	if len(jobs) == 0 {
		// 旧批次和单页请求没有批次信息，不能据此推断应追加哪些页面。
		if hasUnmarkedJob {
			return nil, apperr.Conflict("该请求已有页面任务，请先在任务中心核对")
		}
		return nil, nil
	}
	if _, err := s.currentWorkLocked(ownerID, workID); err != nil {
		return nil, err
	}
	slices.SortFunc(jobs, func(a, b ai.Job) int {
		return intParameter(a.Input, "batchPageNumber", 0) - intParameter(b.Input, "batchPageNumber", 0)
	})
	first := jobs[0]
	count := intParameter(first.Input, "batchPageCount", 0)
	revision := int64(intParameter(first.Input, "batchRevision", 0))
	if expected.ExpectedRevision != nil && *expected.ExpectedRevision != revision ||
		expected.ExpectedTotalCost != nil && *expected.ExpectedTotalCost != first.Cost*int64(count) {
		return nil, apperr.Conflict("原请求的版本或积分不一致，请先核对本批任务")
	}
	batch := &BatchPageGeneration{
		Jobs: jobs, Revision: revision, PageCount: count, CostPerPage: first.Cost,
		DiscountPercent: first.Discount, Balance: s.accountViewLocked(ownerID).Balance, CanRun: len(jobs) == count,
	}
	for index, job := range jobs {
		if intParameter(job.Input, "batchPageNumber", 0) != index+1 || index >= count ||
			intParameter(job.Input, "batchPageCount", 0) != count || int64(intParameter(job.Input, "batchRevision", 0)) != revision ||
			job.Cost != first.Cost {
			return nil, apperr.Conflict("原批次的任务记录不一致，请先在任务中心核对")
		}
		batch.TotalCost += job.Cost
		batch.OriginalCost += job.OriginalCost
	}
	if !batch.CanRun {
		batch.BlockedReason = "仅找到本批部分任务，请核对结果后再处理剩余页面。"
	}
	return batch, nil
}

// 在同一版文档上生成报价和逐页输入。外部审核和建单在锁外进行。
func (s *Service) preparePageBatch(ownerID, workID, requestID string, expected BatchPageConfirmation) (*BatchPageGeneration, []ai.CreateJobInput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if original, err := s.originalPageBatchLocked(ownerID, workID, requestID, expected); original != nil || err != nil {
		return original, nil, err
	}
	batch, err := s.estimateBatchPagesLocked(ownerID, workID)
	if err != nil {
		return nil, nil, err
	}
	if expected.ExpectedRevision != nil && *expected.ExpectedRevision != batch.Revision {
		return nil, nil, apperr.Conflict("作品已变化，请先核对最新页面再生成")
	}
	if expected.ExpectedTotalCost != nil && *expected.ExpectedTotalCost != batch.TotalCost {
		return nil, nil, apperr.Conflict("批量生成价格已变化，请刷新预估后确认")
	}
	if !batch.CanRun {
		return nil, nil, apperr.InsufficientPoints(fmt.Sprintf("积分不足，批量生成需要 %d 积分，当前余额 %d", batch.TotalCost, batch.Balance))
	}
	work := s.works[workID]
	inputs := make([]ai.CreateJobInput, 0, batch.PageCount)
	for index, page := range s.documents[workID].Pages {
		inputs = append(inputs, ai.CreateJobInput{
			RequestID: requestID, WorkID: workID, Capability: ai.CapPageImage,
			ExpectedCost: &batch.CostPerPage, ExpectedRevision: &batch.Revision,
			BatchPageNumber: index + 1, BatchPageCount: batch.PageCount,
			Prompt: firstNonEmpty(strings.TrimSpace(page.Narration), "根据当前页面内容生成插画"),
			Parameters: map[string]any{
				"pageId": page.ID, "style": work.Style, "ratio": work.Ratio, "target": "page",
			},
		})
	}
	return batch, inputs, nil
}

func (s *Service) GenerateAllPages(ownerID, workID string, requestIDs ...string) (*BatchPageGeneration, error) {
	return s.GeneratePageBatch(ownerID, workID, firstRequestID(requestIDs), BatchPageConfirmation{})
}

func (s *Service) GeneratePageBatch(ownerID, workID, requestID string, expected BatchPageConfirmation) (*BatchPageGeneration, error) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		requestID = idgen.New("req")
	}
	if len(requestID) > 200 || strings.ContainsAny(requestID, "\r\n\t") {
		return nil, apperr.BadRequest("批量生成请求标识无效")
	}
	batch, inputs, err := s.preparePageBatch(ownerID, workID, requestID, expected)
	if err != nil || inputs == nil {
		return batch, err
	}
	batch.TotalCost, batch.OriginalCost = 0, 0
	batch.Jobs = make([]ai.Job, 0, len(inputs))
	for _, input := range inputs {
		job, err := s.CreateJob(ownerID, input)
		if err != nil {
			if len(batch.Jobs) == 0 {
				return nil, err
			}
			batch.CanRun = false
			batch.BlockedReason = "部分页面未能提交：" + err.Error()
			return batch, err
		}
		batch.Jobs = append(batch.Jobs, *job)
		batch.TotalCost += job.Cost
		batch.OriginalCost += job.OriginalCost
	}
	return batch, nil
}

type BatchCancelResult struct {
	Canceled int      `json:"canceled"`
	Skipped  int      `json:"skipped"`
	JobIDs   []string `json:"jobIds"`
}

// 旧入口未携带任务列表时仍按作品取消。新入口只处理用户确认过的本批任务。
func (s *Service) CancelWorkJobs(ownerID, workID string, selected ...string) (*BatchCancelResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.currentWorkLocked(ownerID, workID); err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		for _, job := range s.jobsByID {
			if job.WorkID == workID && job.Capability == ai.CapPageImage && (job.Status == ai.JobQueued || job.Status == ai.JobRunning) {
				selected = append(selected, job.ID)
			}
		}
	}
	result := &BatchCancelResult{JobIDs: make([]string, 0, len(selected))}
	seen := make(map[string]bool, len(selected))
	for _, id := range selected {
		if seen[id] {
			continue
		}
		seen[id] = true
		job := s.jobsByID[id]
		if job == nil || job.OwnerID != ownerID || job.WorkID != workID || job.Capability != ai.CapPageImage ||
			(job.Status != ai.JobQueued && job.Status != ai.JobRunning) {
			result.Skipped++
			continue
		}
		if _, err := s.cancelJobLocked(ownerID, id); err != nil {
			result.Skipped++
			continue
		}
		result.Canceled++
		result.JobIDs = append(result.JobIDs, id)
	}
	return result, nil
}
