package content

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type CurationPatch struct {
	Tags              *[]string  `json:"tags"`
	Style             *string    `json:"style"`
	AgeRange          *string    `json:"ageRange"`
	SeriesID          *string    `json:"seriesId"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
}

func PrepareCuration(work Work, patch CurationPatch) (Work, error) {
	next := work
	next.Tags = append([]string(nil), work.Tags...)
	if patch.Tags != nil {
		if len(*patch.Tags) > 12 {
			return work, errors.New("作品最多设置 12 个标签")
		}
		next.Tags = []string{}
		seen := map[string]bool{}
		for _, tag := range *patch.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || utf8.RuneCountInString(tag) > 20 {
				return work, errors.New("每个标签需为 1–20 个字符")
			}
			if !seen[tag] {
				next.Tags = append(next.Tags, tag)
				seen[tag] = true
			}
		}
	}
	if patch.Style != nil {
		next.Style = strings.TrimSpace(*patch.Style)
		if utf8.RuneCountInString(next.Style) > 40 {
			return work, errors.New("风格最多 40 个字符")
		}
	}
	if patch.AgeRange != nil {
		next.AgeRange = strings.TrimSpace(*patch.AgeRange)
		if utf8.RuneCountInString(next.AgeRange) > 20 {
			return work, errors.New("适龄说明最多 20 个字符")
		}
	}
	if patch.SeriesID != nil {
		next.SeriesID = strings.TrimSpace(*patch.SeriesID)
	}
	return next, nil
}
