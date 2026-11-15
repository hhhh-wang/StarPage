package app

import "github.com/hhhh-wang/starpage/internal/platform/apperr"

// Early snapshots used a code or a second random key for a few collections; the business ID remains authoritative.
func legacyRecord[T any](records map[string]*T, id string, recordID func(*T) string) (*T, error) {
	var result *T
	for _, value := range records {
		if value == nil || recordID(value) != id {
			continue
		}
		if result != nil {
			return nil, apperr.Conflict("历史记录标识重复，请先核对数据")
		}
		result = value
	}
	return result, nil
}
