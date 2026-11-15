package app

import (
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"net/url"
	"strings"
	"unicode/utf8"
)

func catalogText(value *string, max int, required bool) error {
	if value == nil {
		return nil
	}
	text := strings.TrimSpace(*value)
	if required && text == "" || utf8.RuneCountInString(text) > max {
		return apperr.BadRequest("目录字段为空或超过允许长度")
	}
	return nil
}
func catalogURL(value *string) error {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	if len(*value) > 300 {
		return apperr.BadRequest("资源地址不能超过 300 字符")
	}
	parsed, err := url.Parse(strings.TrimSpace(*value))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil {
		return apperr.BadRequest("资源地址必须是无嵌入凭据的 HTTP(S) URL")
	}
	return nil
}
