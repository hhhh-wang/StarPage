package community

import (
	"errors"
	"strings"
)

func ResolveReadingPage(pageIDs []string, pageID string, index int) (string, int, error) {
	if len(pageIDs) == 0 {
		return "", 0, errors.New("作品没有可阅读页面")
	}
	pageID = strings.TrimSpace(pageID)
	if pageID != "" {
		for i, id := range pageIDs {
			if id == pageID {
				return id, i, nil
			}
		}
		return "", 0, errors.New("阅读页不属于该作品")
	}
	if index < 0 {
		index = 0
	}
	if index >= len(pageIDs) {
		index = len(pageIDs) - 1
	}
	return pageIDs[index], index, nil
}

func ReportEvidence(values []string) ([]string, error) {
	result := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	if len(result) > 3 {
		return nil, errors.New("举报证据最多允许 3 张图片")
	}
	return result, nil
}
