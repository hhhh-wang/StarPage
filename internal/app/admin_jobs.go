package app

import (
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type AdminJobFilter = ai.AdministrationJobQuery
type AdminRetryInput struct {
	RequestKey   string `json:"requestKey"`
	ExpectedCost *int64 `json:"expectedCost"`
	Reason       string `json:"reason"`
}

func (s *Service) AdminJobPage(filter AdminJobFilter) JobList {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.adminJobPageLocked(filter, "")
}

func (s *Service) adminJobPageLocked(filter AdminJobFilter, actorID string) JobList {
	rows := []ai.Job{}
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	for _, job := range s.jobsByID {
		if filter.Status != "" && filter.Status != "all" && job.Status != filter.Status || filter.Capability != "" && filter.Capability != "all" && job.Capability != filter.Capability {
			continue
		}
		if filter.RequestKey != "" && (job.RetryRequestKey != filter.RequestKey || actorID != "" && job.RetryAdminID != actorID) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(job.ID+" "+job.OwnerID+" "+job.WorkID+" "+job.Model), query) {
			continue
		}
		rows = append(rows, copyValue(*job))
	}
	sortJobs(rows)
	size := filter.PageSize
	if size < 1 {
		size = 20
	}
	if size > 60 {
		size = 60
	}
	page, size, start, end := community.PageBounds(len(rows), filter.Page, size)
	return JobList{Items: rows[start:end], Total: len(rows), Page: page, PageSize: size}
}

func (s *Service) AdminJob(jobID string) (*ai.Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job := s.jobsByID[jobID]
	if job == nil {
		return nil, apperr.NotFound("任务不存在")
	}
	result := copyValue(*job)
	return &result, nil
}

func (s *Service) AdminRetryEstimate(actor identity.Actor, jobID string) (*JobEstimate, error) {
	s.mu.RLock()
	_, err := s.contentAdminActorLocked(actor, "jobs.write")
	job := s.jobsByID[jobID]
	if err == nil && job == nil {
		err = apperr.NotFound("任务不存在")
	}
	var input ai.CreateJobInput
	owner := ""
	if err == nil {
		owner = job.OwnerID
		input, err = ai.RetryInput(*job)
		if err == nil {
			err = s.adminRetryRouteLocked(job)
		}
		if err == nil {
			err = s.checkUserWriteAllowedLocked(owner)
		}
	}
	s.mu.RUnlock()
	if err != nil {
		if errors.Is(err, ai.ErrJobNotRetryable) || errors.Is(err, ai.ErrInvalidRetryInput) {
			return nil, apperr.Conflict(err.Error())
		}
		return nil, err
	}
	return s.EstimateJob(owner, input)
}

func (s *Service) adminRetryExistingLocked(ownerID string, retry *ai.AdminRetryContext) (*ai.Job, error) {
	if _, err := s.contentAdminActorLocked(identity.Actor{AdminID: retry.AdminID}, "jobs.write"); err != nil {
		return nil, err
	}
	for _, job := range s.jobsByID {
		if job.RetryRequestKey == retry.RequestKey && job.RetryAdminID == retry.AdminID {
			if job.RetryOf != retry.JobID || job.OwnerID != ownerID {
				return nil, apperr.Conflict("重试标识已用于其他任务")
			}
			value := copyValue(*job)
			return &value, nil
		}
	}
	job := s.jobsByID[retry.JobID]
	if job == nil || job.OwnerID != ownerID {
		return nil, apperr.NotFound("原任务不存在")
	}
	if _, err := ai.RetryInput(*job); err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	if err := s.adminRetryRouteLocked(job); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s *Service) adminRetryRouteLocked(job *ai.Job) error {
	if model := s.models[job.Model]; model != nil {
		if !model.Enabled || model.ProviderID != job.Provider {
			return apperr.Conflict("原任务模型已停用或变更渠道，请核对配置")
		}
		supported := false
		for _, capability := range model.Capabilities {
			if capability == job.Capability {
				supported = true
			}
		}
		if !supported {
			return apperr.Conflict("原任务模型不再支持该能力")
		}
	}
	if provider := s.providers[job.Provider]; provider != nil && !s.providerRouteableLocked(provider, time.Now().UTC()) {
		return apperr.Conflict("原任务供应商当前不可用，请先核对路由配置")
	}
	return nil
}

func (s *Service) RetryAdminJob(actor identity.Actor, jobID string, request AdminRetryInput) (*ai.Job, error) {
	key := strings.TrimSpace(request.RequestKey)
	if len(key) < 16 || len(key) > 100 {
		return nil, apperr.BadRequest("请提供 16–100 位唯一重试标识")
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return nil, apperr.BadRequest("重试标识格式无效")
		}
	}
	reason, err := identity.AdministrationReason(request.Reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if request.ExpectedCost == nil || *request.ExpectedCost < 0 {
		return nil, apperr.BadRequest("请先确认重试预扣积分")
	}
	s.mu.RLock()
	job := s.jobsByID[jobID]
	if job == nil {
		s.mu.RUnlock()
		return nil, apperr.NotFound("任务不存在")
	}
	owner := job.OwnerID
	retry := &ai.AdminRetryContext{JobID: jobID, AdminID: actor.AdminID, RequestKey: key, ExpectedCost: *request.ExpectedCost, Reason: reason, RequestID: actor.RequestID}
	existing, err := s.adminRetryExistingLocked(owner, retry)
	if err != nil || existing != nil {
		s.mu.RUnlock()
		return existing, err
	}
	input, err := ai.RetryInput(*job)
	s.mu.RUnlock()
	if err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	input.AdminRetry = retry
	return s.CreateJob(owner, input)
}
