package cms

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ArticleInput struct {
	Article
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
	WithdrawPublished bool       `json:"withdrawPublished,omitempty"`
}

func (input *ArticleInput) UnmarshalJSON(body []byte) error {
	type articleInput ArticleInput
	var decoded articleInput
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}
	// 撤下是独立命令。即使为空串或 null，也不能同时提交编辑字段。
	if decoded.WithdrawPublished {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil {
			return err
		}
		delete(fields, "withdrawPublished")
		delete(fields, "expectedUpdatedAt")
		if len(fields) != 0 {
			return errors.New("撤下线上版本时不能同时编辑文章")
		}
	}
	*input = ArticleInput(decoded)
	return nil
}

func NormalizeArticleTags(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		key := strings.ToLower(value)
		if value == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, value)
	}
	return result
}

func MediaURL(value string) bool {
	if value == "" {
		return true
	}
	u, err := url.Parse(value)
	return err == nil && u.User == nil && safeURLText(value) && ((strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && u.Host == "") || ((u.Scheme == "https" || u.Scheme == "http") && u.Host != ""))
}
func LocalLink(value string) bool {
	if value == "" {
		return true
	}
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "" && u.Host == "" && u.User == nil && strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && safeURLText(value)
}
func safeURLText(value string) bool {
	return len(value) <= 2048 && !strings.Contains(value, "\\") && strings.IndexFunc(value, unicode.IsControl) < 0
}
func ValidateArticle(input Article) error {
	for _, field := range []struct {
		value string
		max   int
	}{{input.Title, 120}, {input.Summary, 1000}, {input.Content, 100000}, {input.SEOKeywords, 300}} {
		if utf8.RuneCountInString(field.value) > field.max {
			return errors.New("文章字段超过允许长度")
		}
	}
	if strings.TrimSpace(input.Title) == "" {
		return errors.New("文章标题不能为空")
	}
	if input.Type != "" && input.Type != ArticleBlog && input.Type != ArticleChangelog && input.Type != ArticleTutorial {
		return errors.New("文章类型无效")
	}
	if !MediaURL(strings.TrimSpace(input.CoverURL)) {
		return errors.New("封面地址需为站内路径或 HTTP(S)")
	}
	if len(input.Tags) > 12 {
		return errors.New("文章标签最多 12 个")
	}
	for _, tag := range input.Tags {
		if utf8.RuneCountInString(strings.TrimSpace(tag)) > 20 {
			return errors.New("文章标签最多 20 个字符")
		}
	}
	slug := strings.TrimSpace(input.Slug)
	if len(slug) > 120 {
		return errors.New("短链接不能超过 120 字符")
	}
	for _, r := range slug {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return errors.New("短链接仅支持字母、数字、连字符和下划线")
		}
	}
	return nil
}
