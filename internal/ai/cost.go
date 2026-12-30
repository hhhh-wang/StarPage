package ai

import (
	"encoding/json"
	"math"
	"time"
)

const (
	CostReported  = "reported"
	CostEstimated = "estimated"
	CostLocal     = "local"
	CostFallback  = "fallback"
	CostMixed     = "mixed"
)

type AttemptCost struct {
	Micros int64  `json:"micros"`
	Source string `json:"source"`
}

type JobAttempt struct {
	Attempt        int        `json:"attempt"`
	Provider       string     `json:"provider"`
	Model          string     `json:"model"`
	Status         string     `json:"status"`
	Error          string     `json:"error,omitempty"`
	StartedAt      time.Time  `json:"startedAt"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
	TimeoutSeconds int        `json:"timeoutSeconds,omitempty"`
	TimedOut       bool       `json:"timedOut,omitempty"`
	CostMicros     int64      `json:"costMicros"`
	CostSource     string     `json:"costSource,omitempty"`
}

const ExportTimeout = 120 * time.Second

func GenerationTimeout(capability string) time.Duration {
	if capability == CapExport {
		return ExportTimeout
	}
	return 60 * time.Second
}

// 只消费服务端上游响应中的人民币微元整数字段，显式零费用也属于回传值。
func ReportedCost(body []byte) *int64 {
	var response struct {
		CostMicros json.RawMessage `json:"costMicros"`
		Usage      json.RawMessage `json:"usage"`
	}
	if json.Unmarshal(body, &response) != nil {
		return nil
	}
	// 分开解析两个来源，扩展字段格式异常时仍保留合法的顶层账单。
	var amount *int64
	if len(response.CostMicros) > 0 && json.Unmarshal(response.CostMicros, &amount) == nil && amount != nil && *amount >= 0 {
		return amount
	}
	var usage struct {
		CostMicros *int64 `json:"costMicros"`
	}
	if len(response.Usage) == 0 || json.Unmarshal(response.Usage, &usage) != nil || usage.CostMicros == nil || *usage.CostMicros < 0 {
		return nil
	}
	return usage.CostMicros
}

func ProviderCost(reported *int64, estimate int64) AttemptCost {
	if reported != nil && *reported >= 0 {
		return AttemptCost{Source: CostReported, Micros: *reported}
	}
	return AttemptCost{Source: CostEstimated, Micros: estimate}
}

// 每次尝试只在已通过租约检查的结束事务中计入一次，自动重试保留此前发生的费用。
func (job *Job) RecordAttemptCost(execution Execution, cost AttemptCost, timedOut bool) Execution {
	execution.TimedOut = timedOut
	if cost.Source == "" || cost.Micros < 0 || cost.Micros > math.MaxInt64-job.CostMicros {
		return execution
	}
	execution.Cost = cost
	job.CostMicros += cost.Micros
	if job.CostSource != "" && job.CostSource != cost.Source {
		job.CostSource = CostMixed
	} else {
		job.CostSource = cost.Source
	}
	return execution
}
