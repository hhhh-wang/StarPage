package content

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type SeriesCurationPatch struct {
	Title             *string    `json:"title"`
	Description       *string    `json:"description"`
	Tags              *[]string  `json:"tags"`
	Status            *string    `json:"status"`
	Featured          *bool      `json:"featured"`
	Sort              *int       `json:"sort"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
}

func NormalizeCurationCommand(input Command) (Command, error) {
	if input.WorkInput != nil || input.WorkPatch != nil || input.SeriesInput != nil || input.SeriesPatch != nil || input.BookPatch != nil || input.CharacterInput != nil || input.LibraryInput != nil || input.Creative != nil || len(input.WorkOrder) != 0 || input.CharacterID != "" || input.VersionID != "" {
		return input, apperr.BadRequest("内容整理参数不包含作者创作内容")
	}
	switch input.Operation {
	case "curate_work":
		if input.WorkID == "" || input.SeriesID != "" || input.CurationPatch == nil || input.SeriesCurationPatch != nil {
			return input, apperr.BadRequest("请提供作品和分类参数")
		}
		patch := *input.CurationPatch
		prepared, err := PrepareCuration(Work{}, patch)
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		if patch.Tags != nil {
			tags := append([]string{}, prepared.Tags...)
			patch.Tags = &tags
		}
		if patch.Style != nil {
			patch.Style = &prepared.Style
		}
		if patch.AgeRange != nil {
			patch.AgeRange = &prepared.AgeRange
		}
		if patch.SeriesID != nil {
			patch.SeriesID = &prepared.SeriesID
		}
		patch.ExpectedUpdatedAt, err = curationExpected(input.ExpectedUpdatedAt, patch.ExpectedUpdatedAt)
		if err != nil {
			return input, err
		}
		input.ExpectedUpdatedAt, input.CurationPatch = patch.ExpectedUpdatedAt, &patch
	case "curate_series":
		if input.SeriesID == "" || input.WorkID != "" || input.SeriesCurationPatch == nil || input.CurationPatch != nil {
			return input, apperr.BadRequest("请提供系列和整理参数")
		}
		patch := *input.SeriesCurationPatch
		prepared, err := prepareSeriesCurationFields(Series{}, patch)
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		if patch.Title != nil {
			patch.Title = &prepared.Title
		}
		if patch.Description != nil {
			patch.Description = &prepared.Description
		}
		if patch.Tags != nil {
			tags := append([]string{}, prepared.Tags...)
			patch.Tags = &tags
		}
		if patch.Status != nil {
			patch.Status = &prepared.Status
		}
		if patch.Featured != nil {
			patch.Featured = &prepared.Featured
		}
		if patch.Sort != nil {
			patch.Sort = &prepared.Sort
		}
		patch.ExpectedUpdatedAt, err = curationExpected(input.ExpectedUpdatedAt, patch.ExpectedUpdatedAt)
		if err != nil {
			return input, err
		}
		input.ExpectedUpdatedAt, input.SeriesCurationPatch = patch.ExpectedUpdatedAt, &patch
	default:
		return input, apperr.BadRequest("不支持的内容整理操作")
	}
	return input, nil
}

func curationExpected(header, patch *time.Time) (*time.Time, error) {
	if header != nil && header.IsZero() || patch != nil && patch.IsZero() {
		return nil, apperr.BadRequest("原更新时间无效")
	}
	if header != nil && patch != nil && !header.Equal(*patch) {
		return nil, apperr.BadRequest("条件更新时间不一致")
	}
	if header == nil {
		header = patch
	}
	if header == nil {
		return nil, nil
	}
	value := header.UTC()
	return &value, nil
}

func PrepareSeriesCuration(series Series, patch SeriesCurationPatch, now time.Time) (Series, error) {
	next, err := prepareSeriesCurationFields(series, patch)
	if err != nil {
		return series, err
	}
	next.UpdatedAt = NextContentTime(series.UpdatedAt, now)
	return next, nil
}

func prepareSeriesCurationFields(series Series, patch SeriesCurationPatch) (Series, error) {
	next := series
	next.Tags = append([]string(nil), series.Tags...)
	next.WorkOrder = append([]string(nil), series.WorkOrder...)
	if patch.Title != nil {
		next.Title = strings.TrimSpace(*patch.Title)
		if length := utf8.RuneCountInString(next.Title); length < 1 || length > 40 {
			return series, errors.New("系列名称需为 1-40 个字符")
		}
	}
	if patch.Description != nil {
		next.Description = strings.TrimSpace(*patch.Description)
		if utf8.RuneCountInString(next.Description) > 300 {
			return series, errors.New("系列说明最多 300 字")
		}
	}
	if patch.Tags != nil {
		if len(*patch.Tags) > 8 {
			return series, errors.New("系列最多 8 个标签")
		}
		next.Tags = make([]string, 0, len(*patch.Tags))
		seen := map[string]bool{}
		for _, tag := range *patch.Tags {
			tag = strings.TrimSpace(tag)
			key := strings.ToLower(tag)
			if tag != "" && !seen[key] {
				next.Tags = append(next.Tags, tag)
				seen[key] = true
			}
		}
	}
	if patch.Status != nil {
		next.Status = strings.TrimSpace(*patch.Status)
		if next.Status != "draft" && next.Status != "published" && next.Status != "archived" {
			return series, errors.New("系列状态需为 draft、published 或 archived")
		}
	}
	if patch.Featured != nil {
		next.Featured = *patch.Featured
	}
	if patch.Sort != nil {
		if *patch.Sort < 0 || *patch.Sort > 9999 {
			return series, errors.New("系列排序需在 0-9999 之间")
		}
		next.Sort = *patch.Sort
	}
	return next, nil
}
