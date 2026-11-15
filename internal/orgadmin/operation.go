package orgadmin

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Operation struct {
	RequestKey     string    `json:"requestKey"`
	OrganizationID string    `json:"organizationId"`
	ActorID        string    `json:"actorId"`
	Kind           string    `json:"kind"`
	ResourceID     string    `json:"resourceId"`
	UserID         string    `json:"userId,omitempty"`
	Points         int64     `json:"points,omitempty"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"createdAt"`
}

type StoredOperation struct {
	Operation
	Digest string          `json:"digest"`
	Result json.RawMessage `json:"result,omitempty"`
}

func ValidateRequestKey(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len(value) < 8 || len(value) > 100 {
		return "", errors.New("请求标识需为 8–100 个字符")
	}
	for _, char := range value {
		if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_') {
			return "", errors.New("请求标识只能包含字母、数字、短横线和下划线")
		}
	}
	return value, nil
}
