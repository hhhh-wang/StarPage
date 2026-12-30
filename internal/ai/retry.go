package ai

import (
	"encoding/json"
	"errors"
)

var ErrJobNotRetryable = errors.New("仅失败、取消或已完成的导出任务可以重新提交")
var ErrInvalidRetryInput = errors.New("原任务输入无法用于重试")

// RetryInput 保留工具和计价参数，并隔离旧记录，避免重试丢失工具价格或修改原输入。
func RetryInput(job Job) (CreateJobInput, error) {
	if job.Input["systemKind"] == "publication_moderation" {
		return CreateJobInput{}, errors.New("发布内容审核任务请通过重新提交作品恢复，不能作为普通生成任务重试")
	}
	if job.Status != JobFailed && job.Status != JobCanceled && !(job.Status == JobSucceeded && job.Capability == CapExport) {
		return CreateJobInput{}, ErrJobNotRetryable
	}
	input := CreateJobInput{WorkID: job.WorkID, Capability: job.Capability, Provider: job.Provider, Model: job.Model}
	input.Prompt, _ = job.Input["prompt"].(string)
	if parameters, ok := job.Input["parameters"]; ok && parameters != nil {
		body, err := json.Marshal(parameters)
		if err != nil {
			return CreateJobInput{}, ErrInvalidRetryInput
		}
		if err := json.Unmarshal(body, &input.Parameters); err != nil {
			return CreateJobInput{}, ErrInvalidRetryInput
		}
	}
	if input.Parameters == nil {
		input.Parameters = map[string]any{}
	}
	input.Tool, _ = input.Parameters["tool"].(string)
	if input.Tool == "voice-clone" {
		return CreateJobInput{}, errors.New("请在语音克隆页面重新确认授权并录制本人声音")
	}
	return input, nil
}
