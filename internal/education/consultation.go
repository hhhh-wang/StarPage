package education

import (
	"errors"
	"strings"
	"unicode/utf8"
)

type ConsultationInput struct {
	School     string `json:"school"`
	Contact    string `json:"contact"`
	Phone      string `json:"phone"`
	Needs      string `json:"needs"`
	RequestKey string `json:"requestKey,omitempty"`
}

func NormalizeConsultation(input ConsultationInput) (ConsultationInput, error) {
	input.School, input.Contact = strings.TrimSpace(input.School), strings.TrimSpace(input.Contact)
	input.Phone, input.Needs = strings.TrimSpace(input.Phone), strings.TrimSpace(input.Needs)
	input.RequestKey = strings.TrimSpace(input.RequestKey)
	if input.School == "" || utf8.RuneCountInString(input.School) > 100 {
		return ConsultationInput{}, errors.New("学校或机构名称需为 1-100 个字符")
	}
	if input.Contact == "" || utf8.RuneCountInString(input.Contact) > 40 {
		return ConsultationInput{}, errors.New("联系人需为 1-40 个字符")
	}
	if len(input.Phone) != 11 || input.Phone[0] != '1' || strings.Trim(input.Phone, "0123456789") != "" {
		return ConsultationInput{}, errors.New("请填写有效的 11 位手机号")
	}
	if utf8.RuneCountInString(input.Needs) > 2000 {
		return ConsultationInput{}, errors.New("咨询需求最多 2000 个字符")
	}
	if input.RequestKey != "" {
		if len(input.RequestKey) < 8 || len(input.RequestKey) > 80 {
			return ConsultationInput{}, errors.New("咨询请求标识格式无效")
		}
		for _, char := range input.RequestKey {
			if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_') {
				return ConsultationInput{}, errors.New("咨询请求标识格式无效")
			}
		}
	}
	return input, nil
}
