package admin

import (
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type SiteSettings struct {
	SiteName             string    `json:"siteName"`
	SupportEmail         string    `json:"supportEmail"`
	SupportPhone         string    `json:"supportPhone"`
	ICPNumber            string    `json:"icpNumber"`
	AgreementVersion     string    `json:"agreementVersion"`
	UploadMaxMB          int       `json:"uploadMaxMb"`
	PointsValidityDays   int       `json:"pointsValidityDays"`
	AllowRegistration    bool      `json:"allowRegistration"`
	MaintenanceMode      bool      `json:"maintenanceMode"`
	MaintenanceNotice    string    `json:"maintenanceNotice"`
	PaymentMethods       []string  `json:"paymentMethods"`
	PaymentNotice        string    `json:"paymentNotice"`
	ShareEnabled         bool      `json:"shareEnabled"`
	ShareChannels        []string  `json:"shareChannels"`
	ShareMessageTemplate string    `json:"shareMessageTemplate"`
	UpdatedAt            time.Time `json:"updatedAt"`
	UpdatedBy            string    `json:"updatedBy"`
}

type SiteSettingsInput struct {
	SiteSettings
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

func PrepareSettings(current, input SiteSettings, updatedBy string, now time.Time) (SiteSettings, error) {
	for _, field := range []struct {
		value *string
		name  string
		max   int
		min   int
	}{
		{&input.SiteName, "站点名称", 40, 1}, {&input.SupportEmail, "客服邮箱", 254, 0},
		{&input.SupportPhone, "客服电话", 30, 0}, {&input.ICPNumber, "备案号", 60, 0},
		{&input.AgreementVersion, "协议版本", 20, 1}, {&input.MaintenanceNotice, "维护提示", 200, 0},
		{&input.PaymentNotice, "支付提示", 200, 0}, {&input.ShareMessageTemplate, "分享模板", 200, 0},
	} {
		*field.value = strings.TrimSpace(*field.value)
		length := utf8.RuneCountInString(*field.value)
		if length < field.min || length > field.max {
			return SiteSettings{}, errors.New(field.name + "为空或超过允许长度")
		}
	}
	if input.SupportEmail != "" {
		address, err := mail.ParseAddress(input.SupportEmail)
		if err != nil || address.Name != "" || address.Address != input.SupportEmail || strings.ContainsAny(input.SupportEmail, "\r\n\t ") {
			return SiteSettings{}, errors.New("客服邮箱格式不正确")
		}
	}
	if input.UploadMaxMB < 1 || input.UploadMaxMB > 100 {
		return SiteSettings{}, errors.New("上传上限需在 1–100MB 之间")
	}
	if input.PointsValidityDays < 0 || input.PointsValidityDays > 3650 {
		return SiteSettings{}, errors.New("积分有效期需在 0–3650 天之间")
	}
	if input.MaintenanceMode && input.MaintenanceNotice == "" {
		return SiteSettings{}, errors.New("维护模式需要填写提示文案")
	}
	if input.PaymentMethods == nil {
		input.PaymentMethods = current.PaymentMethods
	}
	if input.ShareChannels == nil {
		input.ShareChannels = current.ShareChannels
	}
	var err error
	input.PaymentMethods, err = settingsOptions(input.PaymentMethods, []string{"wechat", "alipay"})
	if err != nil || len(input.PaymentMethods) == 0 {
		return SiteSettings{}, errors.New("至少选择一种支持的支付方式")
	}
	input.ShareChannels, err = settingsOptions(input.ShareChannels, []string{"native", "wechat", "weibo", "link"})
	if err != nil || input.ShareEnabled && (len(input.ShareChannels) == 0 || input.ShareMessageTemplate == "") {
		return SiteSettings{}, errors.New("开启分享需要有效的分享渠道与文案模板")
	}
	input.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	input.UpdatedBy = updatedBy
	return input, nil
}

func settingsOptions(values, allowed []string) ([]string, error) {
	if len(values) > 20 {
		return nil, errors.New("配置选项数量过多")
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || seen[value] {
			continue
		}
		valid := false
		for _, option := range allowed {
			valid = valid || value == option
		}
		if !valid {
			return nil, errors.New("配置选项不受支持")
		}
		seen[value] = true
		result = append(result, value)
	}
	return result, nil
}
