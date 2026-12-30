package ai

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

// Execution stores a hash of the internal lease, separately from the public job.
type Execution struct {
	Key      string      `json:"key"`
	Attempt  int         `json:"attempt"`
	Cost     AttemptCost `json:"cost,omitzero"`
	TimedOut bool        `json:"timedOut,omitempty"`
}

func IsTerminal(status string) bool {
	return status == JobSucceeded || status == JobFailed || status == JobCanceled
}

func PrepareExecution(job Job, previous Execution, key string, takeover bool, now time.Time) (Job, Execution, bool, error) {
	if IsTerminal(job.Status) {
		return job, previous, false, nil
	}
	if job.Status != JobQueued && job.Status != JobRunning {
		return Job{}, Execution{}, false, apperr.Conflict("任务状态不允许开始生成")
	}
	if len(key) != 64 || strings.Trim(key, "0123456789abcdef") != "" {
		return Job{}, Execution{}, false, apperr.BadRequest("任务执行标识无效")
	}
	if previous.Key == key || job.Status == JobRunning && !takeover {
		return Job{}, Execution{}, false, apperr.Conflict("任务正在执行，请查询当前进度")
	}
	if job.Attempts < 0 || job.Attempts == math.MaxInt {
		return Job{}, Execution{}, false, apperr.Conflict("任务尝试次数无效")
	}
	job.Status, job.Progress, job.Stage = JobRunning, 12, "解析创作参数"
	job.Attempts++
	started := now.UTC()
	job.StartedAt, job.CompletedAt = &started, nil
	return job, Execution{Key: key, Attempt: job.Attempts}, true, nil
}

func ExecutionMatches(job Job, actual, expected Execution) bool {
	return job.Status == JobRunning && actual.Key != "" && actual == expected && job.Attempts == expected.Attempt
}

func PrepareExecutionSuccess(job Job, actual, expected Execution, output map[string]any, costMicros int64, now time.Time) (Job, error) {
	if !ExecutionMatches(job, actual, expected) {
		return Job{}, apperr.Conflict("任务执行已失效，不能保存旧结果")
	}
	if costMicros < 0 {
		return Job{}, apperr.BadRequest("任务成本无效")
	}
	body, err := json.Marshal(output)
	if err != nil {
		return Job{}, apperr.BadRequest("任务结果无法保存")
	}
	var copied map[string]any
	if err := json.Unmarshal(body, &copied); err != nil {
		return Job{}, apperr.BadRequest("任务结果无法保存")
	}
	completed := now.UTC()
	job.Output, job.Status, job.Progress, job.Stage = copied, JobSucceeded, 100, "已完成"
	job.Error, job.DeadLetter, job.CostMicros = "", false, costMicros
	job.CompletedAt = &completed
	return job, nil
}

func PrepareExecutionFailure(job Job, actual, expected Execution, reason string, retry bool, provider, model string, now time.Time) (Job, error) {
	if !ExecutionMatches(job, actual, expected) {
		return Job{}, apperr.Conflict("任务执行已失效，不能写入旧失败结果")
	}
	job.Error = reason
	if retry {
		job.Provider, job.Model = provider, model
		job.Status, job.Progress, job.Stage = JobQueued, 0, "等待自动重试"
		job.StartedAt, job.CompletedAt = nil, nil
		return job, nil
	}
	completed := now.UTC()
	job.Status, job.DeadLetter, job.Progress, job.Stage = JobFailed, true, 100, "生成失败"
	job.CompletedAt = &completed
	return job, nil
}

func PrepareCancellation(job Job, now time.Time) (Job, error) {
	if job.Status != JobQueued && job.Status != JobRunning {
		return Job{}, apperr.Conflict("当前任务已结束，无法取消")
	}
	completed := now.UTC()
	job.Status, job.Progress, job.Stage = JobCanceled, 100, "已取消"
	job.CompletedAt = &completed
	return job, nil
}

func PrepareExecutionAbort(job Job, now time.Time) (Job, bool, error) {
	if IsTerminal(job.Status) {
		return job, false, nil
	}
	if job.Status != JobQueued && job.Status != JobRunning {
		return Job{}, false, apperr.Conflict("任务状态不允许终止执行")
	}
	completed := now.UTC()
	job.Status, job.DeadLetter, job.Progress, job.Stage = JobFailed, true, 100, "执行失败"
	job.Error = "任务多次执行未能完成，预扣积分已退回。"
	job.CompletedAt = &completed
	return job, true, nil
}

func ValidateTransition(previous, next Job) error {
	if previous.ID != next.ID || previous.OwnerID != next.OwnerID || previous.WorkID != next.WorkID || previous.Capability != next.Capability || previous.RequestID != next.RequestID ||
		previous.RequestKey != next.RequestKey || previous.RequestHash != next.RequestHash || previous.RetryOf != next.RetryOf || previous.RetryRequestKey != next.RetryRequestKey || previous.RetryAdminID != next.RetryAdminID ||
		previous.Cost != next.Cost || previous.OriginalCost != next.OriginalCost || previous.Discount != next.Discount || !previous.CreatedAt.Equal(next.CreatedAt) || !reflect.DeepEqual(previous.Input, next.Input) {
		return apperr.Conflict("任务原始请求与预扣信息不可改写")
	}
	if IsTerminal(previous.Status) {
		if !reflect.DeepEqual(previous, next) {
			return apperr.Conflict("已结束任务不可改写")
		}
		return nil
	}
	allowed := previous.Status == JobQueued && (next.Status == JobQueued || next.Status == JobRunning || next.Status == JobCanceled || next.Status == JobFailed) ||
		previous.Status == JobRunning && (next.Status == JobRunning || next.Status == JobQueued || IsTerminal(next.Status))
	if !allowed || next.Attempts < previous.Attempts || next.Attempts-previous.Attempts > 1 || next.Attempts > previous.Attempts && next.Status != JobRunning {
		return apperr.Conflict("任务状态转换或尝试次数无效")
	}
	return nil
}
