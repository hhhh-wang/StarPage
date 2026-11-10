package app

import (
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

// SiteSettings are the operator-editable, non-secret runtime settings. Anything
// that is a credential or infrastructure address stays in environment config.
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

func defaultSiteSettings() *SiteSettings {
	return &SiteSettings{
		SiteName:             "星页 StarPage",
		SupportEmail:         "support@starpage.example",
		SupportPhone:         "",
		ICPNumber:            "",
		AgreementVersion:     identity.AgreementVersion,
		UploadMaxMB:          10,
		PointsValidityDays:   365,
		AllowRegistration:    true,
		MaintenanceMode:      false,
		MaintenanceNotice:    "系统维护中，请稍后再试。",
		PaymentMethods:       []string{"wechat"},
		PaymentNotice:        "支付完成后积分与会员权益会自动到账。",
		ShareEnabled:         true,
		ShareChannels:        []string{"native", "wechat", "link"},
		ShareMessageTemplate: "我在星页读到《{{title}}》，推荐给你。",
	}
}

func (s *Service) Settings() SiteSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.settings == nil {
		return *defaultSiteSettings()
	}
	return *s.settings
}

func (s *Service) UpdateSettings(actor identity.Actor, input SiteSettings) (*SiteSettings, error) {
	siteName := strings.TrimSpace(input.SiteName)
	if siteName == "" || len([]rune(siteName)) > 40 {
		return nil, apperr.BadRequest("站点名称需为 1-40 个字符")
	}
	email := strings.TrimSpace(input.SupportEmail)
	if email != "" && !strings.Contains(email, "@") {
		return nil, apperr.BadRequest("客服邮箱格式不正确")
	}
	if input.UploadMaxMB < 1 || input.UploadMaxMB > 100 {
		return nil, apperr.BadRequest("上传上限需在 1-100MB 之间")
	}
	if input.PointsValidityDays < 0 || input.PointsValidityDays > 3650 {
		return nil, apperr.BadRequest("积分有效期需在 0-3650 天之间")
	}
	agreement := strings.TrimSpace(input.AgreementVersion)
	if agreement == "" || len([]rune(agreement)) > 20 {
		return nil, apperr.BadRequest("协议版本需为 1-20 个字符")
	}
	notice := truncateRunes(strings.TrimSpace(input.MaintenanceNotice), 200)
	if input.MaintenanceMode && notice == "" {
		return nil, apperr.BadRequest("维护模式需要填写提示文案")
	}
	paymentValues := input.PaymentMethods
	if paymentValues == nil {
		paymentValues = defaultSiteSettings().PaymentMethods
	}
	paymentMethods, err := normalizeSettingsOptions(paymentValues, []string{"wechat", "alipay"})
	if err != nil || len(paymentMethods) == 0 {
		return nil, apperr.BadRequest("支付方式必须包含 wechat 或 alipay")
	}
	shareValues := input.ShareChannels
	if shareValues == nil {
		shareValues = defaultSiteSettings().ShareChannels
	}
	shareChannels, err := normalizeSettingsOptions(shareValues, []string{"native", "wechat", "weibo", "link"})
	if err != nil {
		return nil, apperr.BadRequest("分享渠道包含不支持的值")
	}
	shareTemplate := truncateRunes(strings.TrimSpace(input.ShareMessageTemplate), 200)
	if input.ShareEnabled && len(shareChannels) == 0 {
		return nil, apperr.BadRequest("开启分享时至少选择一个分享渠道")
	}
	if input.ShareEnabled && shareTemplate == "" {
		return nil, apperr.BadRequest("开启分享时需要填写分享文案模板")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := *defaultSiteSettings()
	if s.settings != nil {
		previous = *s.settings
	}
	settings := &SiteSettings{
		SiteName:             siteName,
		SupportEmail:         email,
		SupportPhone:         truncateRunes(strings.TrimSpace(input.SupportPhone), 30),
		ICPNumber:            truncateRunes(strings.TrimSpace(input.ICPNumber), 60),
		AgreementVersion:     agreement,
		UploadMaxMB:          input.UploadMaxMB,
		PointsValidityDays:   input.PointsValidityDays,
		AllowRegistration:    input.AllowRegistration,
		MaintenanceMode:      input.MaintenanceMode,
		MaintenanceNotice:    notice,
		PaymentMethods:       paymentMethods,
		PaymentNotice:        truncateRunes(strings.TrimSpace(input.PaymentNotice), 200),
		ShareEnabled:         input.ShareEnabled,
		ShareChannels:        shareChannels,
		ShareMessageTemplate: shareTemplate,
		UpdatedAt:            time.Now().UTC(),
		UpdatedBy:            firstNonEmpty(actor.DisplayName, actor.AdminID),
	}
	s.settings = settings
	s.auditChangeLocked(actor, "admin.settings.update", "settings", "site", "更新站点配置",
		map[string]any{
			"siteName": previous.SiteName, "allowRegistration": previous.AllowRegistration,
			"maintenanceMode": previous.MaintenanceMode, "uploadMaxMb": previous.UploadMaxMB,
			"agreementVersion": previous.AgreementVersion, "pointsValidityDays": previous.PointsValidityDays,
			"paymentMethods": previous.PaymentMethods, "shareChannels": previous.ShareChannels,
		},
		map[string]any{
			"siteName": settings.SiteName, "allowRegistration": settings.AllowRegistration,
			"maintenanceMode": settings.MaintenanceMode, "uploadMaxMb": settings.UploadMaxMB,
			"agreementVersion": settings.AgreementVersion, "pointsValidityDays": settings.PointsValidityDays,
			"paymentMethods": settings.PaymentMethods, "shareChannels": settings.ShareChannels,
		})
	result := *settings
	return &result, nil
}

// PublicSettings exposes only fields safe for anonymous visitors.
func (s *Service) PublicSettings() map[string]any {
	settings := s.Settings()
	return map[string]any{
		"siteName":             settings.SiteName,
		"supportEmail":         settings.SupportEmail,
		"supportPhone":         settings.SupportPhone,
		"icpNumber":            settings.ICPNumber,
		"agreementVersion":     settings.AgreementVersion,
		"uploadMaxMb":          settings.UploadMaxMB,
		"pointsValidityDays":   settings.PointsValidityDays,
		"allowRegistration":    settings.AllowRegistration,
		"maintenanceMode":      settings.MaintenanceMode,
		"maintenanceNotice":    settings.MaintenanceNotice,
		"paymentMethods":       settings.PaymentMethods,
		"paymentNotice":        settings.PaymentNotice,
		"shareEnabled":         settings.ShareEnabled,
		"shareChannels":        settings.ShareChannels,
		"shareMessageTemplate": settings.ShareMessageTemplate,
	}
}

func normalizeSettingsOptions(values []string, allowed []string) ([]string, error) {
	allowedSet := make(map[string]bool, len(allowed))
	for _, value := range allowed {
		allowedSet[value] = true
	}
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || seen[value] {
			continue
		}
		if !allowedSet[value] {
			return nil, apperr.BadRequest("配置包含不支持的值")
		}
		seen[value] = true
		result = append(result, value)
	}
	return result, nil
}
