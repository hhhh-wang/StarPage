package content

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

type WorkPatch struct {
	Title             *string    `json:"title"`
	Subtitle          *string    `json:"subtitle"`
	CoverURL          *string    `json:"coverUrl"`
	Tags              *[]string  `json:"tags"`
	SeriesID          *string    `json:"seriesId"`
	Style             *string    `json:"style"`
	AgeRange          *string    `json:"ageRange"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

type SeriesInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type SeriesPatch struct {
	Title             *string    `json:"title"`
	Description       *string    `json:"description"`
	Tags              *[]string  `json:"tags"`
	CoverURL          *string    `json:"coverUrl"`
	Status            *string    `json:"status"`
	WorkOrder         *[]string  `json:"workOrder,omitempty"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

func PrepareWorkInput(input CreateWorkInput) (CreateWorkInput, error) {
	input.Type = strings.TrimSpace(input.Type)
	if input.Type == "" {
		input.Type = WorkTypeBook
	}
	switch input.Type {
	case WorkTypeBook, WorkTypeVideo, WorkTypeImage, WorkTypeCard, WorkTypeAudio:
	default:
		return input, errors.New("不支持的作品类型")
	}
	for _, field := range []struct {
		value *string
		name  string
		limit int
	}{
		{&input.Title, "作品标题", 80}, {&input.Subtitle, "作品副标题", 160}, {&input.Theme, "创作主题", 2000},
		{&input.Genre, "故事类型", 40}, {&input.AgeRange, "适龄说明", 20}, {&input.Language, "内容语言", 20}, {&input.Style, "画面风格", 40},
	} {
		*field.value = strings.TrimSpace(*field.value)
		if utf8.RuneCountInString(*field.value) > field.limit {
			return input, errors.New(field.name + "超出允许长度")
		}
	}
	input.Ratio = strings.TrimSpace(input.Ratio)
	if input.Ratio == "" {
		input.Ratio = "4:3"
	}
	switch input.Ratio {
	case "1:1", "16:9", "9:16", "4:3", "3:4":
	default:
		return input, errors.New("不支持的画面比例")
	}
	input.SeriesID = strings.TrimSpace(input.SeriesID)
	var err error
	input.Tags, err = normalizeContentTags(input.Tags)
	return input, err
}

func PrepareWorkPatch(work Work, patch WorkPatch, now time.Time) (Work, error) {
	next, err := PrepareCuration(work, CurationPatch{Tags: patch.Tags, Style: patch.Style, AgeRange: patch.AgeRange, SeriesID: patch.SeriesID})
	if err != nil {
		return work, err
	}
	for _, field := range []struct {
		input *string
		value *string
		name  string
		limit int
		min   int
	}{
		{patch.Title, &next.Title, "作品标题", 80, 1}, {patch.Subtitle, &next.Subtitle, "作品副标题", 160, 0},
	} {
		if field.input == nil {
			continue
		}
		*field.value = strings.TrimSpace(*field.input)
		length := utf8.RuneCountInString(*field.value)
		if length < field.min || length > field.limit {
			return work, errors.New(field.name + "长度不符合要求")
		}
	}
	if patch.CoverURL != nil {
		next.CoverURL = strings.TrimSpace(*patch.CoverURL)
		if err := validateContentURL(next.CoverURL); err != nil {
			return work, err
		}
	}
	next.UpdatedAt = NextContentTime(work.UpdatedAt, now)
	return next, nil
}

func PrepareSeriesInput(input SeriesInput) (SeriesInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	if length := utf8.RuneCountInString(input.Title); length < 1 || length > 40 {
		return input, errors.New("系列名称需为 1–40 个字符")
	}
	if utf8.RuneCountInString(input.Description) > 300 {
		return input, errors.New("系列说明最多 300 个字符")
	}
	if len(input.Tags) > 8 {
		return input, errors.New("系列最多设置八个标签")
	}
	var err error
	input.Tags, err = normalizeContentTags(input.Tags)
	return input, err
}

func PrepareSeriesPatch(series Series, patch SeriesPatch, now time.Time) (Series, error) {
	next := series
	next.Tags = append([]string(nil), series.Tags...)
	next.WorkOrder = append([]string(nil), series.WorkOrder...)
	if patch.Title != nil {
		next.Title = strings.TrimSpace(*patch.Title)
		if length := utf8.RuneCountInString(next.Title); length < 1 || length > 40 {
			return series, errors.New("系列名称需为 1–40 个字符")
		}
	}
	if patch.Description != nil {
		next.Description = strings.TrimSpace(*patch.Description)
		if utf8.RuneCountInString(next.Description) > 300 {
			return series, errors.New("系列说明最多 300 个字符")
		}
	}
	if patch.Tags != nil {
		if len(*patch.Tags) > 8 {
			return series, errors.New("系列最多设置八个标签")
		}
		var err error
		next.Tags, err = normalizeContentTags(*patch.Tags)
		if err != nil {
			return series, err
		}
	}
	if patch.CoverURL != nil {
		next.CoverURL = strings.TrimSpace(*patch.CoverURL)
		if err := validateContentURL(next.CoverURL); err != nil {
			return series, err
		}
	}
	if patch.Status != nil {
		next.Status = strings.TrimSpace(*patch.Status)
		if next.Status != "draft" && next.Status != "published" {
			return series, errors.New("系列状态需为 draft 或 published")
		}
	}
	if patch.WorkOrder != nil {
		if len(*patch.WorkOrder) > 10000 {
			return series, errors.New("系列作品顺序超出允许数量")
		}
		next.WorkOrder = append([]string(nil), (*patch.WorkOrder)...)
	}
	next.UpdatedAt = NextContentTime(series.UpdatedAt, now)
	return next, nil
}

func normalizeContentTags(tags []string) ([]string, error) {
	if len(tags) > 12 {
		return nil, errors.New("作品最多设置 12 个标签")
	}
	result := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if length := utf8.RuneCountInString(tag); length < 1 || length > 20 {
			return nil, errors.New("每个标签需为 1–20 个字符")
		}
		if !seen[tag] {
			result = append(result, tag)
			seen[tag] = true
		}
	}
	return result, nil
}

func validateContentURL(value string) error {
	if value == "" {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil || len(value) > 2048 || parsed.User != nil || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "\r\n\\") {
		return errors.New("封面地址格式无效")
	}
	if strings.HasPrefix(value, "/") && parsed.Scheme == "" && parsed.Host == "" {
		return nil
	}
	if (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
		return nil
	}
	return errors.New("封面地址需为站内路径或 HTTP(S) 地址")
}

func NextContentTime(previous, now time.Time) time.Time {
	now = now.UTC().Truncate(time.Microsecond)
	if !now.After(previous) {
		return previous.Truncate(time.Microsecond).Add(time.Microsecond)
	}
	return now
}
