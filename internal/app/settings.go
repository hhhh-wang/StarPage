package app

import (
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

// SiteSettings are the operator-editable, non-secret runtime settings. Anything
// that is a credential or infrastructure address stays in environment config.
type SiteSettings = admin.SiteSettings
type SiteSettingsInput = admin.SiteSettingsInput

func defaultSiteSettings() *SiteSettings {
	return &SiteSettings{
		SiteName:             "星页 StarPage",
		SupportEmail:         "",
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
	return copyValue(*s.settings)
}

func (s *Service) UpdateSettings(actor identity.Actor, input SiteSettings) (*SiteSettings, error) {
	return s.SaveSettings(actor, SiteSettingsInput{SiteSettings: input})
}

func (s *Service) SaveSettings(actor identity.Actor, request SiteSettingsInput) (*SiteSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "system.write")
	if err != nil {
		return nil, err
	}
	previous := *defaultSiteSettings()
	if s.settings != nil {
		previous = copyValue(*s.settings)
	}
	if request.ExpectedUpdatedAt != nil && !timestamp.Matches(*request.ExpectedUpdatedAt, previous.UpdatedAt) {
		return nil, apperr.Conflict("站点配置已变化，请重新读取核对")
	}
	prepared, prepareErr := admin.PrepareSettings(previous, request.SiteSettings, firstNonEmpty(actor.DisplayName, actor.AdminID), time.Now().UTC())
	if prepareErr != nil {
		return nil, apperr.BadRequest(prepareErr.Error())
	}
	s.settings = &prepared
	s.auditChangeLocked(actor, "admin.settings.update", "settings", "site", "更新站点配置",
		settingsAuditValue(previous), settingsAuditValue(prepared))
	s.markDirtyLocked()
	result := copyValue(prepared)
	return &result, nil
}

func settingsAuditValue(value SiteSettings) map[string]any {
	return map[string]any{"siteName": value.SiteName, "supportEmail": value.SupportEmail, "supportPhone": value.SupportPhone,
		"icpNumber": value.ICPNumber, "agreementVersion": value.AgreementVersion, "uploadMaxMb": value.UploadMaxMB,
		"pointsValidityDays": value.PointsValidityDays, "allowRegistration": value.AllowRegistration,
		"maintenanceMode": value.MaintenanceMode, "maintenanceNotice": value.MaintenanceNotice,
		"paymentMethods": value.PaymentMethods, "paymentNotice": value.PaymentNotice,
		"shareEnabled": value.ShareEnabled, "shareChannels": value.ShareChannels, "shareMessageTemplate": value.ShareMessageTemplate}
}

// PublicSettings exposes only fields safe for anonymous visitors.
func (s *Service) PublicSettings() map[string]any {
	return publicSettingsView(s.Settings())
}

func publicSettingsView(settings SiteSettings) map[string]any {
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
