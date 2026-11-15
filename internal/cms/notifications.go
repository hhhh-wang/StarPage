package cms

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type BroadcastInput struct {
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Link        string   `json:"link"`
	Audience    string   `json:"audience"`
	UserIDs     []string `json:"userIds"`
	Kind        string   `json:"kind"`
	ScheduledAt string   `json:"scheduledAt"`
	TemplateID  string   `json:"templateId"`
	Channels    []string `json:"channels"`
	RequestKey  string   `json:"requestKey,omitempty"`
}

func NormalizeBroadcastInput(input BroadcastInput) (BroadcastInput, error) {
	input.Title, input.Body, input.Link = strings.TrimSpace(input.Title), strings.TrimSpace(input.Body), strings.TrimSpace(input.Link)
	input.Audience, input.Kind, input.TemplateID = strings.ToLower(strings.TrimSpace(input.Audience)), strings.TrimSpace(input.Kind), strings.TrimSpace(input.TemplateID)
	if input.Audience == "" {
		input.Audience = "all"
	}
	if input.Audience != "all" && input.Audience != "active" && input.Audience != "members" && input.Audience != "selected" {
		return input, errors.New("通知对象无效")
	}
	if !LocalLink(input.Link) || utf8.RuneCountInString(input.Title) > 60 || utf8.RuneCountInString(input.Body) > 500 || utf8.RuneCountInString(input.Kind) > 40 {
		return input, errors.New("通知标题、正文或站内链接无效")
	}
	if len(input.UserIDs) > 500 {
		return input, errors.New("定向通知最多选择 500 个用户")
	}
	seen := make(map[string]bool, len(input.UserIDs))
	ids := make([]string, 0, len(input.UserIDs))
	for _, value := range input.UserIDs {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		ids = append(ids, value)
	}
	input.UserIDs = ids
	if input.Audience != "selected" {
		input.UserIDs = nil
	} else if len(ids) == 0 {
		return input, errors.New("定向通知需要选择至少一个用户")
	}
	input.ScheduledAt = strings.TrimSpace(input.ScheduledAt)
	if input.ScheduledAt != "" {
		value, err := time.Parse(time.RFC3339Nano, input.ScheduledAt)
		if err != nil {
			return input, errors.New("定时发送时间格式无效")
		}
		input.ScheduledAt = value.UTC().Format(time.RFC3339Nano)
	}
	return input, nil
}
