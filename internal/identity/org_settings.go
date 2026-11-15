package identity

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type OrgSettingsInput struct {
	Name              string       `json:"name"`
	Contact           string       `json:"contact"`
	Phone             string       `json:"phone"`
	BrandColor        string       `json:"brandColor"`
	MinorPolicy       *MinorPolicy `json:"minorPolicy"`
	ExpectedUpdatedAt *time.Time   `json:"expectedUpdatedAt,omitempty"`
	RequestKey        string       `json:"requestKey,omitempty"`
}

func PrepareOrgSettings(current Organization, input OrgSettingsInput, now time.Time) (Organization, error) {
	next := current
	next.Name, next.Contact, next.Phone = strings.TrimSpace(input.Name), strings.TrimSpace(input.Contact), strings.TrimSpace(input.Phone)
	next.BrandColor = strings.TrimSpace(input.BrandColor)
	if next.Name == "" || utf8.RuneCountInString(next.Name) > 80 || utf8.RuneCountInString(next.Contact) > 30 || utf8.RuneCountInString(next.Phone) > 30 {
		return current, errors.New("机构名称需为 1–80 字，联系人/电话不得超过 30 字")
	}
	if len(next.BrandColor) != 7 || next.BrandColor[0] != '#' {
		return current, errors.New("品牌颜色需为 #RRGGBB 格式")
	}
	for _, char := range strings.ToLower(next.BrandColor[1:]) {
		if !(char >= '0' && char <= '9' || char >= 'a' && char <= 'f') {
			return current, errors.New("品牌颜色需为 #RRGGBB 格式")
		}
	}
	if input.MinorPolicy != nil {
		policy := *input.MinorPolicy
		if policy.DailyGenerationLimit < 0 || policy.DailyGenerationLimit > 100 {
			return current, errors.New("每日生成次数需为 0–100")
		}
		next.MinorPolicy = &policy
	}
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	return next, nil
}
