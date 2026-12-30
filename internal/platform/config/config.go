package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

// Config contains process-level settings required by the API and worker.
// Secrets are injected through environment variables and never committed.
type Config struct {
	Environment                string
	HTTPAddr                   string
	DatabaseURL                string
	DatabaseSchema             string
	RedisURL                   string
	AllowedOrigins             []string
	PublicBaseURL              string
	SessionSecret              string
	AdminSessionSecret         string
	OrgSessionSecret           string
	AdminTwoFactorCode         string
	AdminMFAEncryptionKey      string
	BootstrapAdminPassword     string
	NotarySigningKey           string
	PaymentWebhookKey          string
	TTSProviderURL             string
	TTSProviderToken           string
	VoiceCloneProviderURL      string
	VoiceCloneProviderToken    string `json:"-"`
	AlertWebhookURL            string
	AlertWebhookToken          string
	SlowRequest                time.Duration
	SMSProviderURL             string
	SMSProviderToken           string `json:"-"`
	SMSWebhookURL              string
	SMSWebhookToken            string
	WeChatWebhookURL           string
	WeChatWebhookToken         string
	NotificationPrivateHosts   []string
	SMTPAddr                   string
	SMTPUsername               string
	SMTPPassword               string
	SMTPFrom                   string
	ExpressWebhookURL          string
	ExpressWebhookToken        string
	ModerationProviderURL      string
	ModerationProviderToken    string
	ImageTranscoderURL         string
	ImageTranscoderToken       string
	AssetCDNBaseURL            string
	ExportArchiveURL           string
	ExportArchiveToken         string
	ObjectStorageBrokerURL     string
	ObjectStorageBrokerToken   string
	AIGatewayURL               string
	AIGatewayToken             string
	AIUpstreamPrivateHosts     []string
	RendererURL                string
	RendererToken              string
	RendererPrivateHosts       []string
	RendererNodePath           string
	RendererWorkerPath         string
	RendererFontDirectory      string
	MediaUpstreamPrivateHosts  []string
	WeChatPayBaseURL           string
	WeChatPayMchID             string
	WeChatPayAppID             string
	WeChatPaySerialNo          string
	WeChatPayPrivateKeyPEM     string
	WeChatPayAPIv3Key          string
	WeChatPayPlatformCertPEM   string
	WeChatPayNotifyURL         string
	DisableMockPayments        bool
	WeChatPayAllowInsecureHTTP bool
	ExternalWorker             bool
	WorkerToken                string
	WorkerAPIURL               string
	UploadDir                  string
	ChromePath                 string
	FFprobePath                string
	FFmpegPath                 string
	GlobalAPILimit             int
	GlobalAPIWindow            time.Duration
}

func Load() Config {
	environment := valueOrDefault("APP_ENV", "development")
	legacyAdminCode := "246810"
	if strings.EqualFold(strings.TrimSpace(environment), "production") {
		legacyAdminCode = ""
	}
	return Config{
		Environment:                environment,
		HTTPAddr:                   valueOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL:                os.Getenv("DATABASE_URL"),
		DatabaseSchema:             valueOrDefault("DATABASE_SCHEMA", "public"),
		RedisURL:                   os.Getenv("REDIS_URL"),
		AllowedOrigins:             splitCSV(valueOrDefault("ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5180,http://localhost:5181,http://localhost:5182")),
		PublicBaseURL:              strings.TrimRight(valueOrDefault("PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		SessionSecret:              valueOrDefault("SESSION_SECRET", "starpage-local-session-secret"),
		AdminSessionSecret:         valueOrDefault("ADMIN_SESSION_SECRET", "starpage-local-admin-session-secret"),
		OrgSessionSecret:           valueOrDefault("ORG_SESSION_SECRET", "starpage-local-org-session-secret"),
		AdminTwoFactorCode:         valueOrDefault("ADMIN_2FA_CODE", legacyAdminCode),
		AdminMFAEncryptionKey:      os.Getenv("ADMIN_MFA_ENCRYPTION_KEY"),
		BootstrapAdminPassword:     os.Getenv("ADMIN_BOOTSTRAP_PASSWORD"),
		NotarySigningKey:           valueOrDefault("NOTARY_SIGNING_KEY", "starpage-local-notary-signing-key"),
		PaymentWebhookKey:          valueOrDefault("PAYMENT_WEBHOOK_KEY", "starpage-local-payment-webhook-key"),
		TTSProviderURL:             strings.TrimRight(valueOrDefault("TTS_PROVIDER_URL", ""), "/"),
		TTSProviderToken:           os.Getenv("TTS_PROVIDER_TOKEN"),
		VoiceCloneProviderURL:      strings.TrimSpace(os.Getenv("VOICE_CLONE_PROVIDER_URL")),
		VoiceCloneProviderToken:    strings.TrimSpace(os.Getenv("VOICE_CLONE_PROVIDER_TOKEN")),
		AlertWebhookURL:            strings.TrimRight(valueOrDefault("ALERT_WEBHOOK_URL", ""), "/"),
		AlertWebhookToken:          os.Getenv("ALERT_WEBHOOK_TOKEN"),
		SlowRequest:                time.Duration(intValueOrDefault("SLOW_REQUEST_MS", 2000, 1)) * time.Millisecond,
		SMSProviderURL:             strings.TrimSpace(os.Getenv("SMS_PROVIDER_URL")),
		SMSProviderToken:           strings.TrimSpace(os.Getenv("SMS_PROVIDER_TOKEN")),
		SMSWebhookURL:              strings.TrimRight(valueOrDefault("SMS_WEBHOOK_URL", ""), "/"),
		SMSWebhookToken:            os.Getenv("SMS_WEBHOOK_TOKEN"),
		WeChatWebhookURL:           strings.TrimRight(valueOrDefault("WECHAT_WEBHOOK_URL", ""), "/"),
		WeChatWebhookToken:         os.Getenv("WECHAT_WEBHOOK_TOKEN"),
		NotificationPrivateHosts:   splitCSV(os.Getenv("NOTIFICATION_UPSTREAM_PRIVATE_HOSTS")),
		SMTPAddr:                   os.Getenv("SMTP_ADDR"),
		SMTPUsername:               os.Getenv("SMTP_USERNAME"),
		SMTPPassword:               os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:                   os.Getenv("SMTP_FROM"),
		ExpressWebhookURL:          strings.TrimRight(valueOrDefault("EXPRESS_WEBHOOK_URL", ""), "/"),
		ExpressWebhookToken:        os.Getenv("EXPRESS_WEBHOOK_TOKEN"),
		ModerationProviderURL:      strings.TrimRight(valueOrDefault("MODERATION_PROVIDER_URL", ""), "/"),
		ModerationProviderToken:    os.Getenv("MODERATION_PROVIDER_TOKEN"),
		ImageTranscoderURL:         strings.TrimRight(valueOrDefault("IMAGE_TRANSCODER_URL", ""), "/"),
		ImageTranscoderToken:       os.Getenv("IMAGE_TRANSCODER_TOKEN"),
		AssetCDNBaseURL:            strings.TrimRight(valueOrDefault("ASSET_CDN_BASE_URL", ""), "/"),
		ExportArchiveURL:           strings.TrimRight(valueOrDefault("EXPORT_ARCHIVE_URL", ""), "/"),
		ExportArchiveToken:         os.Getenv("EXPORT_ARCHIVE_TOKEN"),
		ObjectStorageBrokerURL:     strings.TrimRight(valueOrDefault("OBJECT_STORAGE_BROKER_URL", ""), "/"),
		ObjectStorageBrokerToken:   os.Getenv("OBJECT_STORAGE_BROKER_TOKEN"),
		AIGatewayURL:               strings.TrimRight(valueOrDefault("AI_GATEWAY_URL", ""), "/"),
		AIGatewayToken:             os.Getenv("AI_GATEWAY_TOKEN"),
		AIUpstreamPrivateHosts:     splitCSV(os.Getenv("AI_UPSTREAM_PRIVATE_HOSTS")),
		RendererURL:                strings.TrimRight(valueOrDefault("RENDERER_URL", ""), "/"),
		RendererToken:              os.Getenv("RENDERER_TOKEN"),
		RendererPrivateHosts:       splitCSV(os.Getenv("RENDERER_UPSTREAM_PRIVATE_HOSTS")),
		RendererNodePath:           os.Getenv("RENDERER_NODE_PATH"),
		RendererWorkerPath:         os.Getenv("RENDERER_WORKER_PATH"),
		RendererFontDirectory:      os.Getenv("RENDERER_FONT_DIRECTORY"),
		MediaUpstreamPrivateHosts:  splitCSV(os.Getenv("MEDIA_UPSTREAM_PRIVATE_HOSTS")),
		WeChatPayBaseURL:           strings.TrimRight(valueOrDefault("WECHAT_PAY_BASE_URL", "https://api.mch.weixin.qq.com"), "/"),
		WeChatPayMchID:             os.Getenv("WECHAT_PAY_MCH_ID"),
		WeChatPayAppID:             os.Getenv("WECHAT_PAY_APP_ID"),
		WeChatPaySerialNo:          os.Getenv("WECHAT_PAY_SERIAL_NO"),
		WeChatPayPrivateKeyPEM:     secretValue("WECHAT_PAY_PRIVATE_KEY_PEM", "WECHAT_PAY_PRIVATE_KEY_FILE"),
		WeChatPayAPIv3Key:          os.Getenv("WECHAT_PAY_API_V3_KEY"),
		WeChatPayPlatformCertPEM:   secretValue("WECHAT_PAY_PLATFORM_CERT_PEM", "WECHAT_PAY_PLATFORM_CERT_FILE"),
		WeChatPayNotifyURL:         os.Getenv("WECHAT_PAY_NOTIFY_URL"),
		DisableMockPayments:        !boolValue("MOCK_PAYMENTS", environment != "production"),
		WeChatPayAllowInsecureHTTP: boolValue("WECHAT_PAY_ALLOW_INSECURE_HTTP", false),
		ExternalWorker:             boolValue("EXTERNAL_WORKER", false),
		WorkerToken:                os.Getenv("WORKER_TOKEN"),
		WorkerAPIURL:               strings.TrimRight(valueOrDefault("WORKER_API_URL", "http://127.0.0.1:8080"), "/"),
		UploadDir:                  valueOrDefault("UPLOAD_DIR", "data/uploads"),
		ChromePath:                 os.Getenv("CHROME_PATH"),
		FFprobePath:                os.Getenv("FFPROBE_PATH"),
		FFmpegPath:                 os.Getenv("FFMPEG_PATH"),
		GlobalAPILimit:             intValueOrDefault("GLOBAL_API_RATE_LIMIT", 3000, 1),
		GlobalAPIWindow:            time.Duration(intValueOrDefault("GLOBAL_API_RATE_WINDOW_SECONDS", 60, 1)) * time.Second,
	}
}

func (c Config) WeChatPayConfigured() bool {
	return strings.TrimSpace(c.WeChatPayMchID) != "" || strings.TrimSpace(c.WeChatPayPrivateKeyPEM) != "" ||
		strings.TrimSpace(c.WeChatPayAPIv3Key) != "" || strings.TrimSpace(c.WeChatPayNotifyURL) != ""
}

func (c Config) MockPaymentsEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(c.Environment), "production") && !c.DisableMockPayments
}

func (c Config) ValidateSMSProvider() error {
	if c.SMSProviderURL != "" {
		target, err := url.Parse(c.SMSProviderURL)
		policy := upstream.Policy{PrivateHosts: c.NotificationPrivateHosts}
		if err != nil || policy.CheckURL(target) != nil || target.ForceQuery {
			return fmt.Errorf("SMS_PROVIDER_URL must use an allowed address without credentials or query parameters")
		}
		if target.Scheme != "https" && c.Environment != "development" && c.Environment != "test" {
			return fmt.Errorf("SMS_PROVIDER_URL must use HTTPS outside development and test")
		}
	}
	if strings.ContainsAny(c.SMSProviderToken, "\r\n") {
		return fmt.Errorf("SMS_PROVIDER_TOKEN must be a single line")
	}
	return nil
}

// Validate prevents production from silently starting with local demo secrets
// or without the persistence and task infrastructure required by the contracts.
func (c Config) Validate() error {
	for name, hosts := range map[string][]string{"RENDERER_UPSTREAM_PRIVATE_HOSTS": c.RendererPrivateHosts, "MEDIA_UPSTREAM_PRIVATE_HOSTS": c.MediaUpstreamPrivateHosts} {
		if upstream.ValidatePrivateHosts(hosts) != nil {
			return fmt.Errorf("%s must contain exact host names or IP addresses", name)
		}
	}
	if c.RendererURL != "" {
		target, err := url.Parse(c.RendererURL)
		if err != nil || (upstream.Policy{PrivateHosts: c.RendererPrivateHosts}).CheckURL(target) != nil {
			return fmt.Errorf("RENDERER_URL must use an allowed address without embedded credentials or query parameters")
		}
	}
	if err := upstream.ValidatePrivateHosts(c.NotificationPrivateHosts); err != nil {
		return fmt.Errorf("NOTIFICATION_UPSTREAM_PRIVATE_HOSTS must contain exact host names or IP addresses")
	}
	if err := c.ValidateSMSProvider(); err != nil {
		return err
	}
	notificationPolicy := upstream.Policy{PrivateHosts: c.NotificationPrivateHosts}
	for name, value := range map[string]string{"SMS_WEBHOOK_URL": c.SMSWebhookURL, "WECHAT_WEBHOOK_URL": c.WeChatWebhookURL, "EXPRESS_WEBHOOK_URL": c.ExpressWebhookURL, "EXPORT_ARCHIVE_URL": c.ExportArchiveURL} {
		if value == "" {
			continue
		}
		target, err := url.Parse(value)
		if err != nil || notificationPolicy.CheckURL(target) != nil {
			return fmt.Errorf("%s must use an allowed HTTP(S) address without embedded credentials or query parameters", name)
		}
	}
	if err := upstream.ValidatePrivateHosts(c.AIUpstreamPrivateHosts); err != nil {
		return fmt.Errorf("AI_UPSTREAM_PRIVATE_HOSTS must contain exact host names or IP addresses")
	}
	policy := upstream.Policy{PrivateHosts: c.AIUpstreamPrivateHosts}
	for name, value := range map[string]string{"AI_GATEWAY_URL": c.AIGatewayURL, "TTS_PROVIDER_URL": c.TTSProviderURL} {
		if value == "" {
			continue
		}
		target, err := url.Parse(value)
		if err != nil || policy.CheckURL(target) != nil {
			return fmt.Errorf("%s must use an allowed HTTP(S) address without embedded credentials or query parameters", name)
		}
	}
	if !strings.EqualFold(strings.TrimSpace(c.Environment), "production") {
		return nil
	}
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("DATABASE_URL is required in production")
	}
	for name, secret := range map[string]string{
		"SESSION_SECRET":       c.SessionSecret,
		"ADMIN_SESSION_SECRET": c.AdminSessionSecret,
		"ORG_SESSION_SECRET":   c.OrgSessionSecret,
	} {
		if len([]rune(secret)) < 32 || strings.Contains(strings.ToLower(secret), "local") || strings.Contains(strings.ToLower(secret), "replace-with") {
			return fmt.Errorf("%s must be a production-grade secret of at least 32 characters", name)
		}
	}
	if c.SessionSecret == c.AdminSessionSecret || c.AdminSessionSecret == c.OrgSessionSecret || c.SessionSecret == c.OrgSessionSecret {
		return fmt.Errorf("user, admin and organization session secrets must be different")
	}
	if len(c.AdminMFAEncryptionKey) < 32 || strings.Contains(strings.ToLower(c.AdminMFAEncryptionKey), "local") || strings.Contains(strings.ToLower(c.AdminMFAEncryptionKey), "replace-with") {
		return fmt.Errorf("ADMIN_MFA_ENCRYPTION_KEY must be an independent production secret of at least 32 bytes")
	}
	if c.AdminMFAEncryptionKey == c.AdminSessionSecret || c.AdminMFAEncryptionKey == c.SessionSecret || c.AdminMFAEncryptionKey == c.OrgSessionSecret {
		return fmt.Errorf("ADMIN_MFA_ENCRYPTION_KEY must differ from session signing secrets")
	}
	if c.AdminTwoFactorCode != "" && (len(c.AdminTwoFactorCode) != 6 || c.AdminTwoFactorCode == "246810" || strings.IndexFunc(c.AdminTwoFactorCode, func(r rune) bool { return r < '0' || r > '9' }) >= 0) {
		return fmt.Errorf("ADMIN_2FA_CODE may only contain the explicit original migration code in production")
	}
	if len([]rune(c.NotarySigningKey)) < 32 || strings.Contains(strings.ToLower(c.NotarySigningKey), "local") {
		return fmt.Errorf("NOTARY_SIGNING_KEY must be a production-grade secret of at least 32 characters")
	}
	if len([]rune(c.PaymentWebhookKey)) < 32 || strings.Contains(strings.ToLower(c.PaymentWebhookKey), "local") {
		return fmt.Errorf("PAYMENT_WEBHOOK_KEY must be a production-grade secret of at least 32 characters")
	}
	if c.TTSProviderURL != "" && !strings.HasPrefix(c.TTSProviderURL, "https://") {
		return fmt.Errorf("TTS_PROVIDER_URL must use HTTPS in production")
	}
	if c.WeChatPayConfigured() {
		for name, value := range map[string]string{
			"WECHAT_PAY_MCH_ID": c.WeChatPayMchID, "WECHAT_PAY_APP_ID": c.WeChatPayAppID,
			"WECHAT_PAY_SERIAL_NO": c.WeChatPaySerialNo, "WECHAT_PAY_PRIVATE_KEY_PEM": c.WeChatPayPrivateKeyPEM,
			"WECHAT_PAY_API_V3_KEY":        c.WeChatPayAPIv3Key,
			"WECHAT_PAY_PLATFORM_CERT_PEM": c.WeChatPayPlatformCertPEM,
			"WECHAT_PAY_NOTIFY_URL":        c.WeChatPayNotifyURL,
		} {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("%s is required when WeChat Pay is enabled", name)
			}
		}
		if len(c.WeChatPayAPIv3Key) != 32 {
			return fmt.Errorf("WECHAT_PAY_API_V3_KEY must be exactly 32 bytes")
		}
		if !strings.HasPrefix(c.WeChatPayBaseURL, "https://") || !strings.HasPrefix(c.WeChatPayNotifyURL, "https://") {
			return fmt.Errorf("WeChat Pay base and notify URLs must use HTTPS")
		}
		if c.WeChatPayAllowInsecureHTTP {
			return fmt.Errorf("WECHAT_PAY_ALLOW_INSECURE_HTTP cannot be enabled in production")
		}
	}
	if c.ExternalWorker && len(strings.TrimSpace(c.WorkerToken)) < 24 {
		return fmt.Errorf("WORKER_TOKEN must contain at least 24 characters when EXTERNAL_WORKER is enabled")
	}
	if c.AlertWebhookURL != "" && !strings.HasPrefix(c.AlertWebhookURL, "https://") {
		return fmt.Errorf("ALERT_WEBHOOK_URL must use HTTPS in production")
	}
	for name, value := range map[string]string{
		"SMS_WEBHOOK_URL": c.SMSWebhookURL, "WECHAT_WEBHOOK_URL": c.WeChatWebhookURL,
		"EXPRESS_WEBHOOK_URL": c.ExpressWebhookURL, "MODERATION_PROVIDER_URL": c.ModerationProviderURL,
		"IMAGE_TRANSCODER_URL": c.ImageTranscoderURL, "ASSET_CDN_BASE_URL": c.AssetCDNBaseURL,
		"EXPORT_ARCHIVE_URL":        c.ExportArchiveURL,
		"OBJECT_STORAGE_BROKER_URL": c.ObjectStorageBrokerURL,
		"AI_GATEWAY_URL":            c.AIGatewayURL,
		"RENDERER_URL":              c.RendererURL,
	} {
		if value != "" && !strings.HasPrefix(value, "https://") {
			return fmt.Errorf("%s must use HTTPS in production", name)
		}
	}
	return nil
}

func valueOrDefault(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func secretValue(valueKey, fileKey string) string {
	if value := os.Getenv(valueKey); strings.TrimSpace(value) != "" {
		return value
	}
	path := strings.TrimSpace(os.Getenv(fileKey))
	if path == "" {
		return ""
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(body)
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func intValueOrDefault(key string, fallback, minimum int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < minimum {
		return fallback
	}
	return parsed
}

func boolValue(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch value {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
