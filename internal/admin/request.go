package admin

import (
	"errors"
	"strings"
)

func RequestKey(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len(value) < 16 || len(value) > 128 {
		return "", errors.New("请求标识需为 16–128 字符")
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == ':') {
			return "", errors.New("请求标识格式无效")
		}
	}
	return value, nil
}
