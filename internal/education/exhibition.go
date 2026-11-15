package education

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type InstitutionExhibitionInput struct {
	Title             string     `json:"title"`
	Description       string     `json:"description"`
	CoverURL          string     `json:"coverUrl"`
	WorkIDs           []string   `json:"workIds"`
	StartAt           time.Time  `json:"startAt"`
	EndAt             time.Time  `json:"endAt"`
	Status            string     `json:"status"`
	Sort              int        `json:"sort"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	RequestKey        string     `json:"requestKey,omitempty"`
}

func PrepareInstitutionExhibition(current OrgExhibition, input InstitutionExhibitionInput, now time.Time) (OrgExhibition, error) {
	next := current
	next.Title, next.Description, next.CoverURL, next.Status = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.TrimSpace(input.CoverURL), strings.TrimSpace(input.Status)
	if next.Title == "" || utf8.RuneCountInString(next.Title) > 80 || utf8.RuneCountInString(next.Description) > 500 {
		return current, errors.New("展映标题需为 1–80 字，说明不得超过 500 字")
	}
	if next.Status == "" {
		next.Status = "draft"
	}
	if next.Status != "draft" && next.Status != "published" && next.Status != "archived" || input.Sort < 0 || input.Sort > 100000 {
		return current, errors.New("展映状态或排序无效，顺序需为 0–100000")
	}
	if !courseMediaURL(next.CoverURL) {
		return current, errors.New("展映封面需为安全站内路径或 HTTP(S) 地址")
	}
	next.StartAt, next.EndAt = input.StartAt, input.EndAt
	if next.StartAt.IsZero() {
		next.StartAt = now
	}
	if next.EndAt.IsZero() {
		next.EndAt = next.StartAt.AddDate(0, 0, 7)
	}
	if !next.EndAt.After(next.StartAt) {
		return current, errors.New("展映结束时间必须晚于开始时间")
	}
	next.WorkIDs = append([]string(nil), input.WorkIDs...)
	next.Sort = input.Sort
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	return next, nil
}
