package identity

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type OrganizationInput struct {
	Name           string `json:"name"`
	Code           string `json:"code"`
	Contact        string `json:"contact"`
	Phone          string `json:"phone"`
	QuotaPoints    int64  `json:"quotaPoints"`
	StorageQuotaMB int64  `json:"storageQuotaMb"`
	PlanID         string `json:"planId"`
	Status         string `json:"status"`
	AdminUsername  string `json:"adminUsername"`
	AdminPassword  string `json:"adminPassword"`
}

type OrganizationPatch struct {
	QuotaPoints       *int64     `json:"quotaPoints"`
	StorageQuotaMB    *int64     `json:"storageQuotaMb"`
	PlanID            *string    `json:"planId"`
	Status            *string    `json:"status"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

func NormalizeOrganizationInput(input OrganizationInput) (OrganizationInput, error) {
	input.Name, input.Contact, input.Phone = strings.TrimSpace(input.Name), strings.TrimSpace(input.Contact), strings.TrimSpace(input.Phone)
	input.Code, input.AdminUsername = strings.ToUpper(strings.TrimSpace(input.Code)), strings.ToLower(strings.TrimSpace(input.AdminUsername))
	input.Status, input.PlanID = strings.TrimSpace(input.Status), strings.TrimSpace(input.PlanID)
	if input.Status == "" {
		input.Status = StatusActive
	}
	if utf8.RuneCountInString(input.Name) < 1 || utf8.RuneCountInString(input.Name) > 80 || utf8.RuneCountInString(input.Contact) > 30 || utf8.RuneCountInString(input.Phone) > 30 {
		return input, errors.New("机构名称、联系人或电话为空或超过允许长度")
	}
	validCode := func(value string, min, max int) bool {
		if len(value) < min || len(value) > max {
			return false
		}
		for _, r := range strings.ToLower(value) {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
				return false
			}
		}
		return true
	}
	if !validCode(input.Code, 2, 20) || !validCode(input.AdminUsername, 3, 32) {
		return input, errors.New("机构编码需为 2–20 字符、管理员账号需为 3–32 字符，只支持字母数字及短横线/下划线")
	}
	if err := ValidateAdminPassword(input.AdminPassword); err != nil {
		return input, err
	}
	if input.Status != StatusActive && input.Status != StatusDisabled || input.QuotaPoints < 0 || input.QuotaPoints > 1_000_000_000 || input.StorageQuotaMB < 0 || input.StorageQuotaMB > 1024*1024 {
		return input, errors.New("机构状态、积分额度或存储额度无效")
	}
	if input.StorageQuotaMB == 0 {
		input.StorageQuotaMB = 10240
	}
	return input, nil
}
