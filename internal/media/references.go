package media

import (
	"encoding/json"
	"net/url"
	"strings"
)

// ReferencesURL 查找结构化字段中的完整素材地址，覆盖嵌套数组/对象，不按子串猜测引用。
// 无法解析结构数据时保守阻止删除，避免损坏已有内容。
func ReferencesURL(value any, target string) bool {
	if target == "" {
		return false
	}
	body, err := json.Marshal(value)
	if err != nil {
		return true
	}
	var decoded any
	if json.Unmarshal(body, &decoded) != nil {
		return true
	}
	return containsURL(decoded, target)
}

func containsURL(value any, target string) bool {
	switch typed := value.(type) {
	case string:
		return sameAssetURL(typed, target)
	case []any:
		for _, item := range typed {
			if containsURL(item, target) {
				return true
			}
		}
	case map[string]any:
		for _, item := range typed {
			if containsURL(item, target) {
				return true
			}
		}
	}
	return false
}

func sameAssetURL(value, target string) bool {
	if value == target {
		return true
	}
	left, leftErr := url.Parse(value)
	right, rightErr := url.Parse(target)
	if leftErr != nil || rightErr != nil || left.Path == "" || left.Path != right.Path {
		return false
	}
	// 同一文件的下载参数和片段不改变其引用身份；绝对地址须匹配来源。
	if left.IsAbs() && right.IsAbs() {
		return strings.EqualFold(left.Scheme, right.Scheme) && strings.EqualFold(left.Host, right.Host)
	}
	return left.Host == "" && !left.IsAbs() && strings.HasPrefix(left.Path, "/")
}
