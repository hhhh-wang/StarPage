package ai

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type VoiceCloneRequest struct {
	JobID, RequestID, AgreementVersion string
	Audio                              []byte
}

type VoiceCloneResult struct {
	ProviderVoiceID string
	CostMicros      *int64
}

// ValidateVoiceSample 只接受 Studio 录音器生成的固定 44 字节头 WAV。
func ValidateVoiceSample(body []byte) error {
	const header, sampleRate, byteRate = 44, 16000, 32000
	le := binary.LittleEndian
	if len(body) < header || len(body)%2 != 0 ||
		string(body[:4]) != "RIFF" || int(le.Uint32(body[4:])) != len(body)-8 ||
		string(body[8:16]) != "WAVEfmt " || le.Uint32(body[16:]) != 16 ||
		string(body[36:40]) != "data" || int(le.Uint32(body[40:])) != len(body)-header {
		return errors.New("WAV 录音文件不完整或文件头无效，请重新录音")
	}
	if le.Uint16(body[20:]) != 1 || le.Uint16(body[22:]) != 1 ||
		le.Uint32(body[24:]) != sampleRate || le.Uint32(body[28:]) != byteRate ||
		le.Uint16(body[32:]) != 2 || le.Uint16(body[34:]) != 16 {
		return errors.New("请使用单声道、16 kHz、16 位 PCM 格式的 WAV 录音")
	}
	if n := len(body) - header; n < 5*byteRate || n > 30*byteRate {
		return errors.New("录音时长须为 5 至 30 秒，请重新录音")
	}
	low, high := 32767, -32768
	for i := header; i < len(body); i += 2 {
		sample := int(int16(le.Uint16(body[i:])))
		low, high = min(low, sample), max(high, sample)
	}
	// 录音器的 0.001 峰值量化为 33。整段恒定的直流偏移也没有声音。
	if low == high || max(high, -low) < 33 {
		return errors.New("没有录到有效声音，请检查麦克风后重新录音")
	}
	return nil
}

type voiceActionRequest struct {
	Action           string `json:"action"`
	JobID            string `json:"jobId"`
	RequestID        string `json:"requestId"`
	AgreementVersion string `json:"agreementVersion,omitempty"`
	MimeType         string `json:"mimeType,omitempty"`
	Audio            []byte `json:"audioBase64,omitempty"`
	VoiceID          string `json:"voiceId,omitempty"`
}

var voiceIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var voiceHeaderPattern = regexp.MustCompile(`^[!-~]+$`)

func validProviderVoiceID(id string) bool {
	return voiceIDPattern.MatchString(id) && !strings.Contains(id, "..") && !strings.HasPrefix(strings.ToLower(id), "www.")
}

func (g *SpeechGateway) CloneVoice(ctx context.Context, in VoiceCloneRequest) (VoiceCloneResult, error) {
	if err := ctx.Err(); err != nil {
		return VoiceCloneResult{}, err
	}
	if len(in.AgreementVersion) > 200 || strings.TrimSpace(in.AgreementVersion) == "" ||
		strings.IndexFunc(in.AgreementVersion, unicode.IsControl) >= 0 {
		return VoiceCloneResult{}, SpeechRequestError("录音授权版本无效，请重新确认授权")
	}
	if err := ValidateVoiceSample(in.Audio); err != nil {
		return VoiceCloneResult{}, SpeechRequestError(err.Error())
	}
	return g.postVoiceAction(ctx, voiceActionRequest{
		Action: "clone", JobID: in.JobID, RequestID: in.RequestID,
		AgreementVersion: in.AgreementVersion, MimeType: "audio/wav", Audio: in.Audio,
	})
}

func decodeVoiceClone(data []byte, headerCost *int64) (VoiceCloneResult, error) {
	result := VoiceCloneResult{CostMicros: headerCost}
	var reply struct {
		VoiceID    jsontext.Value `json:"voiceId"`
		CostMicros jsontext.Value `json:"costMicros"`
	}
	if json.Unmarshal(data, &reply) != nil {
		return result, errors.New("语音克隆服务未返回有效的音色标识")
	}
	if reply.CostMicros != nil {
		var reported *int64
		if json.Unmarshal(reply.CostMicros, &reported) != nil || reported == nil || *reported < 0 {
			return result, errors.New("语音克隆服务返回的费用无效")
		}
		result.CostMicros = reported
	}
	var id string
	if json.Unmarshal(reply.VoiceID, &id) != nil || !validProviderVoiceID(id) {
		return result, errors.New("语音克隆服务未返回有效的音色标识")
	}
	result.ProviderVoiceID = id
	return result, nil
}

// RevokeVoice 在克隆超时或取消、尚未收到音色标识时，仍可用原任务 ID 撤销。
func (g *SpeechGateway) RevokeVoice(ctx context.Context, jobID, requestID, providerVoiceID string) error {
	if providerVoiceID != "" && !validProviderVoiceID(providerVoiceID) {
		return errors.New("待撤销的音色标识无效")
	}
	_, err := g.postVoiceAction(ctx, voiceActionRequest{
		Action: "revoke", JobID: jobID, RequestID: requestID, VoiceID: providerVoiceID,
	})
	return err
}

func (g *SpeechGateway) postVoiceAction(ctx context.Context, in voiceActionRequest) (VoiceCloneResult, error) {
	var result VoiceCloneResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if g == nil || strings.TrimSpace(g.URL) == "" || !voiceHeaderPattern.MatchString(strings.TrimSpace(g.Token)) {
		return result, SpeechRequestError("语音克隆服务暂未配置")
	}
	target, err := url.Parse(strings.TrimSpace(g.URL))
	if err != nil || (upstream.Policy{PrivateHosts: g.PrivateHosts}).CheckURL(target) != nil {
		return result, SpeechRequestError("语音克隆服务地址不可用")
	}
	if in.RequestID == "" {
		in.RequestID = idgen.New("req")
	}
	if !voiceIDPattern.MatchString(in.JobID) || len(in.RequestID) > 200 || !voiceHeaderPattern.MatchString(in.RequestID) {
		return result, SpeechRequestError("语音克隆任务或请求标识无效")
	}
	body, err := json.Marshal(in)
	if err != nil {
		return result, SpeechRequestError("语音克隆请求编码失败")
	}
	ctx, cancel := context.WithTimeout(ctx, speechTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return result, SpeechRequestError("无法创建语音克隆请求")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(g.Token))
	req.Header.Set("X-Request-ID", in.RequestID)
	req.Header.Set("Idempotency-Key", "voice."+in.Action+"."+in.JobID)
	client := g.Client
	if client == nil {
		created := upstream.NewClient(g.PrivateHosts, speechTimeout)
		defer created.CloseIdleConnections()
		client = created
	}
	// 录音只能发往配置的专属地址。复制客户端以隔离共享合成通道的重定向策略。
	if shared, ok := client.(*http.Client); ok {
		scoped := *shared
		scoped.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		client = &scoped
	}
	response, err := client.Do(req)
	if response != nil && response.Body != nil {
		defer response.Body.Close()
	}
	if err != nil || response == nil {
		return result, speechTransportError(ctx, err, "语音克隆服务请求失败")
	}
	success := response.StatusCode >= 200 && response.StatusCode < 300
	if in.Action == "revoke" {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if !success {
			return result, fmt.Errorf("语音克隆服务返回 HTTP %d", response.StatusCode)
		}
		return result, nil
	}
	if !success {
		result.CostMicros, err = speechHTTPFailure(ctx, response, "语音克隆服务返回")
		return result, err
	}
	result.CostMicros = speechHeaderCost(response.Header)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	const maxReply = 8 << 10
	if response.Body == nil || response.ContentLength > maxReply {
		return result, errors.New("语音克隆服务响应长度无效")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxReply+1))
	if err != nil || ctx.Err() != nil || len(data) == 0 || len(data) > maxReply {
		return result, speechTransportError(ctx, err, "语音克隆服务响应无效")
	}
	return decodeVoiceClone(data, result.CostMicros)
}
