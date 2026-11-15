package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

func GenerationRequest(input CreateJobInput) (string, string, error) {
	key := strings.TrimSpace(input.RequestKey)
	if key == "" {
		return "", "", nil
	}
	if len(key) > 100 || strings.ContainsAny(key, "\r\n\t") {
		return "", "", errors.New("生成请求标识格式无效")
	}
	input.RequestKey = ""
	body, err := json.Marshal(input)
	if err != nil {
		return "", "", errors.New("生成参数包含不可保存的数据")
	}
	digest := sha256.Sum256(body)
	return key, hex.EncodeToString(digest[:]), nil
}

func RequestKeyFromTrace(input CreateJobInput) string {
	targets := []string{input.RequestID, input.WorkID, input.Capability, input.Tool}
	if input.AdminRetry != nil {
		targets = append(targets, input.AdminRetry.JobID)
	}
	for _, name := range []string{"pageId", "characterId", "cardId", "shotId", "stage"} {
		value, _ := input.Parameters[name].(string)
		targets = append(targets, value)
	}
	body, _ := json.Marshal(targets)
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}
