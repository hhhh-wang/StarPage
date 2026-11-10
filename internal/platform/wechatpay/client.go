package wechatpay

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	BaseURL                string
	MchID                  string
	AppID                  string
	SerialNo               string
	PrivateKeyPEM          string
	APIv3Key               string
	PlatformCertificatePEM string
	NotifyURL              string
	HTTPClient             *http.Client
	AllowInsecureHTTP      bool
}

type Client struct {
	baseURL        string
	mchID          string
	appID          string
	serialNo       string
	privateKey     *rsa.PrivateKey
	apiV3Key       []byte
	platformKey    *rsa.PublicKey
	platformSerial string
	notifyURL      string
	httpClient     *http.Client
}

type NativeInput struct {
	OutTradeNo  string
	Description string
	AmountCents int64
	Attach      string
}

type Notification struct {
	EventType     string
	OrderID       string
	TransactionID string
	RefundID      string
	TradeState    string
	AmountCents   int64
	Currency      string
	SuccessAt     time.Time
	MchID         string
	AppID         string
}

func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.MchID) == "" || strings.TrimSpace(cfg.AppID) == "" ||
		strings.TrimSpace(cfg.SerialNo) == "" || strings.TrimSpace(cfg.PrivateKeyPEM) == "" ||
		strings.TrimSpace(cfg.APIv3Key) == "" || strings.TrimSpace(cfg.PlatformCertificatePEM) == "" ||
		strings.TrimSpace(cfg.NotifyURL) == "" {
		return nil, errors.New("wechat pay configuration is incomplete")
	}
	if len(cfg.APIv3Key) != 32 {
		return nil, errors.New("wechat pay API v3 key must be 32 bytes")
	}
	privateKey, err := parsePrivateKey(cfg.PrivateKeyPEM)
	if err != nil {
		return nil, err
	}
	certificate, err := parseCertificate(cfg.PlatformCertificatePEM)
	if err != nil {
		return nil, err
	}
	publicKey, ok := certificate.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("wechat pay platform certificate must contain an RSA public key")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.mch.weixin.qq.com"
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil || parsedBase.Host == "" ||
		(parsedBase.Scheme != "https" && !(cfg.AllowInsecureHTTP && parsedBase.Scheme == "http")) {
		return nil, errors.New("wechat pay base URL must use HTTPS unless insecure HTTP is explicitly enabled")
	}
	parsedNotify, err := url.Parse(strings.TrimSpace(cfg.NotifyURL))
	if err != nil || parsedNotify.Scheme != "https" || parsedNotify.Host == "" {
		return nil, errors.New("wechat pay notify URL must use HTTPS")
	}
	return &Client{
		baseURL: baseURL, mchID: strings.TrimSpace(cfg.MchID), appID: strings.TrimSpace(cfg.AppID),
		serialNo: strings.TrimSpace(cfg.SerialNo), privateKey: privateKey,
		apiV3Key: []byte(cfg.APIv3Key), platformKey: publicKey,
		platformSerial: strings.ToUpper(certificate.SerialNumber.Text(16)), notifyURL: parsedNotify.String(),
		httpClient: configOrDefaultHTTPClient(cfg.HTTPClient),
	}, nil
}

func configOrDefaultHTTPClient(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) CreateNative(ctx context.Context, input NativeInput) (string, time.Time, error) {
	if c == nil {
		return "", time.Time{}, errors.New("wechat pay client is not configured")
	}
	if input.AmountCents <= 0 {
		return "", time.Time{}, errors.New("payment amount must be positive")
	}
	body, err := json.Marshal(map[string]any{
		"appid": c.appID, "mchid": c.mchID,
		"description":  truncate(input.Description, 127),
		"out_trade_no": input.OutTradeNo,
		"notify_url":   c.notifyURL,
		"attach":       input.Attach,
		"amount":       map[string]any{"total": input.AmountCents, "currency": "CNY"},
	})
	if err != nil {
		return "", time.Time{}, err
	}
	path := "/v3/pay/transactions/native"
	authorization, err := c.authorization(http.MethodPost, path, body)
	if err != nil {
		return "", time.Time{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return "", time.Time{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", authorization)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", time.Time{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return "", time.Time{}, fmt.Errorf("wechat pay returned %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	var result struct {
		CodeURL string `json:"code_url"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&result); err != nil || strings.TrimSpace(result.CodeURL) == "" {
		return "", time.Time{}, errors.New("wechat pay did not return a native payment code")
	}
	return result.CodeURL, time.Now().UTC().Add(2 * time.Hour), nil
}

func (c *Client) VerifyAndDecryptNotification(headers http.Header, body []byte) (*Notification, error) {
	if c == nil {
		return nil, errors.New("wechat pay client is not configured")
	}
	timestamp := strings.TrimSpace(headers.Get("Wechatpay-Timestamp"))
	nonce := strings.TrimSpace(headers.Get("Wechatpay-Nonce"))
	signature := strings.TrimSpace(headers.Get("Wechatpay-Signature"))
	serial := strings.TrimSpace(headers.Get("Wechatpay-Serial"))
	if timestamp == "" || nonce == "" || signature == "" || serial == "" {
		return nil, errors.New("wechat pay signature headers are incomplete")
	}
	if serial != c.certificateSerialHex() {
		return nil, errors.New("wechat pay platform certificate serial mismatch")
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(seconds, 0)) > 5*time.Minute || time.Until(time.Unix(seconds, 0)) > time.Minute {
		return nil, errors.New("wechat pay callback timestamp is outside the allowed window")
	}
	decodedSignature, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return nil, errors.New("wechat pay signature is not valid base64")
	}
	message := timestamp + "\n" + nonce + "\n" + string(body) + "\n"
	hash := sha256.Sum256([]byte(message))
	if err := rsa.VerifyPKCS1v15(c.platformKey, crypto.SHA256, hash[:], decodedSignature); err != nil {
		return nil, errors.New("wechat pay callback signature verification failed")
	}
	var envelope struct {
		ID        string `json:"id"`
		EventType string `json:"event_type"`
		Resource  struct {
			Ciphertext     string `json:"ciphertext"`
			Nonce          string `json:"nonce"`
			AssociatedData string `json:"associated_data"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	if (envelope.EventType != "TRANSACTION.SUCCESS" && envelope.EventType != "REFUND.SUCCESS") || envelope.Resource.Ciphertext == "" {
		return nil, errors.New("unsupported wechat pay callback event")
	}
	plaintext, err := c.decryptResource(envelope.Resource.Ciphertext, envelope.Resource.Nonce, envelope.Resource.AssociatedData)
	if err != nil {
		return nil, err
	}
	var transaction struct {
		MchID         string `json:"mchid"`
		AppID         string `json:"appid"`
		OutTradeNo    string `json:"out_trade_no"`
		TransactionID string `json:"transaction_id"`
		RefundID      string `json:"refund_id"`
		RefundStatus  string `json:"refund_status"`
		TradeState    string `json:"trade_state"`
		SuccessTime   string `json:"success_time"`
		Amount        struct {
			Total    int64  `json:"total"`
			Currency string `json:"currency"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(plaintext, &transaction); err != nil {
		return nil, err
	}
	if transaction.MchID != c.mchID || transaction.AppID != c.appID {
		return nil, errors.New("wechat pay callback merchant identity mismatch")
	}
	tradeState := transaction.TradeState
	if envelope.EventType == "REFUND.SUCCESS" {
		tradeState = transaction.RefundStatus
		if transaction.RefundID == "" {
			return nil, errors.New("wechat pay refund callback is missing refund id")
		}
	}
	successAt, _ := time.Parse(time.RFC3339, transaction.SuccessTime)
	return &Notification{
		EventType: envelope.EventType, OrderID: transaction.OutTradeNo,
		TransactionID: transaction.TransactionID, RefundID: transaction.RefundID,
		TradeState: tradeState, AmountCents: transaction.Amount.Total,
		Currency: transaction.Amount.Currency, SuccessAt: successAt.UTC(),
		MchID: transaction.MchID, AppID: transaction.AppID,
	}, nil
}

func (c *Client) authorization(method, requestPath string, body []byte) (string, error) {
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return "", err
	}
	nonce := strings.ToUpper(hexEncode(nonceBytes))
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	message := method + "\n" + requestPath + "\n" + timestamp + "\n" + nonce + "\n" + string(body) + "\n"
	hash := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, c.privateKey, crypto.SHA256, hash[:])
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",signature="%s",timestamp="%s",serial_no="%s"`,
		c.mchID, nonce, base64.StdEncoding.EncodeToString(signature), timestamp, c.serialNo), nil
}

func (c *Client) decryptResource(ciphertext, nonce, associatedData string) ([]byte, error) {
	encrypted, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(c.apiV3Key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceBytes := []byte(nonce)
	if len(nonceBytes) != gcm.NonceSize() || len(encrypted) < gcm.Overhead() {
		return nil, errors.New("wechat pay resource nonce or ciphertext length is invalid")
	}
	return gcm.Open(nil, nonceBytes, encrypted, []byte(associatedData))
}

func (c *Client) certificateSerialHex() string {
	return c.platformSerial
}

func parsePrivateKey(value string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, errors.New("wechat pay private key PEM is invalid")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rsaKey, ok := key.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, errors.New("wechat pay private key must be RSA PKCS8 or PKCS1")
}

func parseCertificate(value string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, errors.New("wechat pay platform certificate PEM is invalid")
	}
	return x509.ParseCertificate(block.Bytes)
}

func hexEncode(value []byte) string {
	const chars = "0123456789ABCDEF"
	result := make([]byte, len(value)*2)
	for index, b := range value {
		result[index*2] = chars[b>>4]
		result[index*2+1] = chars[b&0x0f]
	}
	return string(result)
}

func truncate(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes)
}
