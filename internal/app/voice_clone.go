package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

const voiceAgreementVersion = "voice-clone-v1"
const voiceAgreementText = "我确认这段录音来自本人，授权星页将录音交给语音服务商创建个人音色，仅供我的账号合成旁白。任务结束后原始录音进入清理流程。我可以随时撤销授权，撤销即停用音色并请求服务商删除，已合成的音频仍会保留。"

type VoiceCloneInput struct {
	RequestID, RequestKey       string
	VoiceName, AgreementVersion string
	Consent                     bool
	ExpectedCost                int64
	Recording                   []byte
}

type VoiceLibrary struct {
	Enabled          bool                `json:"enabled"`
	Reason           string              `json:"reason,omitempty"`
	AgreementVersion string              `json:"agreementVersion"`
	AgreementText    string              `json:"agreementText"`
	Items            []PersonalVoiceView `json:"items"`
}

type PersonalVoiceView struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	JobID            string    `json:"jobId"`
	AgreementVersion string    `json:"agreementVersion"`
	ConsentedAt      time.Time `json:"consentedAt"`
	CreatedAt        time.Time `json:"createdAt"`
	Available        bool      `json:"available"`
}

// 私有授权记录独立于可删除的任务历史。录音文件没有公开 URL，也不进入通用素材库。
type personalVoice struct {
	ID                string     `json:"id"`
	JobID             string     `json:"jobId"`
	OwnerID           string     `json:"ownerId"`
	Name              string     `json:"name"`
	RequestID         string     `json:"requestId"`
	RequestKey        string     `json:"requestKey"`
	AgreementVersion  string     `json:"agreementVersion"`
	ConsentedAt       time.Time  `json:"consentedAt"`
	GuardianConsentID string     `json:"guardianConsentId,omitempty"`
	CloneEndpoint     string     `json:"cloneEndpoint"`
	SpeechEndpoint    string     `json:"speechEndpoint"`
	SampleID          string     `json:"sampleId,omitempty"`
	SampleHash        string     `json:"sampleHash,omitempty"`
	SampleSize        int64      `json:"sampleSize,omitempty"`
	ProviderVoiceID   string     `json:"providerVoiceId,omitempty"`
	CreatedAt         *time.Time `json:"createdAt,omitempty"`
	RevokedAt         *time.Time `json:"revokedAt,omitempty"`
	RevokeAfter       *time.Time `json:"revokeAfter,omitempty"`
	RemovedAt         *time.Time `json:"removedAt,omitempty"`
}

// 供应商音色标识仅在原服务中有效。凭据轮换不影响已授权的音色。
func voiceEndpoint(raw string) string {
	digest := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(digest[:])
}

func (s *Service) sameVoiceEndpoints(voice *personalVoice) bool {
	return voice.CloneEndpoint == voiceEndpoint(s.cfg.VoiceCloneProviderURL) &&
		voice.SpeechEndpoint == voiceEndpoint(s.cfg.TTSProviderURL)
}

func voiceGatewayConfigured(cfg config.Config) bool {
	target, err := url.Parse(strings.TrimSpace(cfg.VoiceCloneProviderURL))
	if err != nil || strings.TrimSpace(cfg.VoiceCloneProviderToken) == "" {
		return false
	}
	if cfg.Environment == "production" && target.Scheme != "https" {
		return false
	}
	return (upstream.Policy{PrivateHosts: cfg.AIUpstreamPrivateHosts}).CheckURL(target) == nil
}

func (s *Service) voicePermissionLocked(ownerID string) error {
	user, err := s.currentUserLocked(ownerID)
	if err != nil {
		return err
	}
	if err := s.checkUserWriteAllowedLocked(ownerID); err != nil {
		return err
	}
	if err := s.requireGuardianScopeLocked(user, "data_processing", "声音处理"); err != nil {
		return err
	}
	if err := s.requireGuardianScopeLocked(user, "voice_clone", "语音克隆"); err != nil {
		return err
	}
	if protectedMinor(user) {
		policy := s.minorPolicyLocked(user)
		if !policy.AllowVoiceClone || !policy.AllowUpload {
			return apperr.Forbidden("学校当前的未成年人策略未开放声音录制与克隆")
		}
	}
	if !s.tools["voice-clone"].Enabled {
		return apperr.Forbidden("语音克隆已暂停使用")
	}
	target, parseErr := url.Parse(s.cfg.TTSProviderURL)
	if s.voiceGateway == nil || s.speechProvider == nil || parseErr != nil ||
		s.cfg.Environment == "production" && target.Scheme != "https" ||
		(upstream.Policy{PrivateHosts: s.cfg.AIUpstreamPrivateHosts}).CheckURL(target) != nil {
		return apperr.ServiceUnavailable("个人音色服务暂未开放。你可以先用系统音色合成旁白。")
	}
	return nil
}

func (s *Service) voiceUsableLocked(voice *personalVoice) bool {
	if voice == nil || voice.CreatedAt == nil || voice.RevokedAt != nil || voice.ProviderVoiceID == "" ||
		voice.AgreementVersion != voiceAgreementVersion || !s.sameVoiceEndpoints(voice) {
		return false
	}
	if voice.GuardianConsentID != "" {
		consent := s.activeGuardianConsentLocked(voice.OwnerID)
		return consent != nil && consent.ID == voice.GuardianConsentID
	}
	return !protectedMinor(s.users[voice.OwnerID])
}

func (s *Service) VoiceClones(ownerID string) (*VoiceLibrary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.currentUserLocked(ownerID); err != nil {
		return nil, err
	}
	library := &VoiceLibrary{Enabled: true, AgreementVersion: voiceAgreementVersion, AgreementText: voiceAgreementText, Items: []PersonalVoiceView{}}
	if err := s.voicePermissionLocked(ownerID); err != nil {
		library.Enabled, library.Reason = false, err.Error()
	}
	for _, voice := range s.voiceClones {
		if voice.OwnerID != ownerID || voice.CreatedAt == nil || voice.RevokedAt != nil {
			continue
		}
		library.Items = append(library.Items, PersonalVoiceView{
			ID: voice.ID, Name: voice.Name, JobID: voice.JobID, AgreementVersion: voice.AgreementVersion,
			CreatedAt: *voice.CreatedAt, ConsentedAt: voice.ConsentedAt, Available: library.Enabled && s.voiceUsableLocked(voice),
		})
	}
	sort.Slice(library.Items, func(i, j int) bool { return library.Items[i].CreatedAt.After(library.Items[j].CreatedAt) })
	return library, nil
}

func (s *Service) VoiceOptionsContext(ctx context.Context, actor identity.Actor) ([]ai.VoiceOption, error) {
	catalog, err := s.CreativeCatalogContext(ctx, actor)
	if err != nil {
		return nil, err
	}
	items := append([]ai.VoiceOption{}, catalog.Voices...)
	for i := range items {
		items[i].ProviderVoiceID = ""
	}
	library, err := s.VoiceClones(actor.UserID)
	if err != nil {
		return nil, err
	}
	for _, voice := range library.Items {
		if voice.Available {
			items = append(items, ai.VoiceOption{ID: voice.ID, Name: voice.Name, Description: "本人授权的专属音色", Style: "个人音色", Enabled: true, Personal: true})
		}
	}
	return items, nil
}

// 客户端只能选择平台音色或本人授权记录。供应商标识只在 Worker 调用前解析。
func (s *Service) speechVoiceLocked(ownerID, choice string) (string, error) {
	if strings.HasPrefix(choice, "vcl_") {
		voice := s.voiceClones[choice]
		if voice == nil || voice.OwnerID != ownerID || !s.voiceUsableLocked(voice) {
			return "", apperr.NotFound("该个人音色已撤销或不可用，请重新选择")
		}
		if err := s.voicePermissionLocked(ownerID); err != nil {
			return "", err
		}
		return voice.ProviderVoiceID, nil
	}
	if option, ok := s.voices[choice]; ok && option.Enabled {
		return firstNonEmpty(option.ProviderVoiceID, option.ID), nil
	}
	for _, option := range s.voices {
		if option.Enabled && option.Name == choice {
			return firstNonEmpty(option.ProviderVoiceID, option.Name), nil
		}
	}
	return "", apperr.BadRequest("所选音色已停用或不存在，请重新选择")
}

func (s *Service) CreateVoiceClone(ownerID string, input VoiceCloneInput) (*ai.Job, error) {
	name := strings.TrimSpace(input.VoiceName)
	if name == "" || len([]rune(name)) > 24 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, apperr.BadRequest("请填写 1–24 个字符的音色名称")
	}
	if !input.Consent || input.AgreementVersion != voiceAgreementVersion {
		return nil, apperr.BadRequest("请先阅读并确认当前版本的本人声音授权")
	}
	if strings.TrimSpace(input.RequestKey) == "" || input.ExpectedCost < 0 {
		return nil, apperr.BadRequest("请确认本次积分及提交标识")
	}
	if err := ai.ValidateVoiceSample(input.Recording); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest := sha256.Sum256(input.Recording)
	jobInput := ai.CreateJobInput{
		Tool: "voice-clone", Capability: ai.CapTTS, RequestID: input.RequestID, RequestKey: input.RequestKey, Prompt: name,
		Parameters: map[string]any{"voiceName": name, "consent": true, "agreementVersion": voiceAgreementVersion,
			"expectedCost": input.ExpectedCost, "sampleHash": hex.EncodeToString(digest[:])},
	}
	return s.createJob(ownerID, jobInput, &input)
}

func voiceID(jobID string) string { return "vcl_" + strings.TrimPrefix(jobID, "job_") }

func (s *Service) validateVoiceJobLocked(ownerID string, input ai.CreateJobInput, sample *VoiceCloneInput) error {
	if input.Capability != ai.CapTTS {
		return nil
	}
	if input.Tool != "voice-clone" {
		_, err := s.speechVoiceLocked(ownerID, stringParameter(input.Parameters, "voice", "star-gentle"))
		return err
	}
	if err := s.voicePermissionLocked(ownerID); err != nil {
		return err
	}
	if sample == nil {
		return apperr.BadRequest("请在语音克隆页面重新授权并录制本人声音")
	}
	for _, existing := range s.voiceClones {
		if existing.OwnerID != ownerID {
			continue
		}
		if existing.RequestKey == strings.TrimSpace(input.RequestKey) {
			return apperr.Conflict("此录音请求已处理，请核对个人音色和历史任务")
		}
		if existing.RevokedAt == nil && strings.EqualFold(input.Prompt, existing.Name) {
			return apperr.Conflict("已有同名个人音色或创建任务，请更换名称")
		}
	}
	return nil
}

func (s *Service) samplePath(voice *personalVoice) string {
	return filepath.Join(s.cfg.UploadDir, "users", voice.OwnerID, "voice-samples", voice.SampleID+".wav")
}

func (s *Service) storeVoiceSampleLocked(ownerID, jobID string, input ai.CreateJobInput, recording []byte) (*personalVoice, error) {
	voice := &personalVoice{
		ID: voiceID(jobID), JobID: jobID, OwnerID: ownerID, Name: input.Prompt,
		RequestID: input.RequestID, RequestKey: strings.TrimSpace(input.RequestKey),
		ConsentedAt: time.Now().UTC(), AgreementVersion: voiceAgreementVersion,
		CloneEndpoint: voiceEndpoint(s.cfg.VoiceCloneProviderURL), SpeechEndpoint: voiceEndpoint(s.cfg.TTSProviderURL),
		SampleID: idgen.New("vsm"), SampleSize: int64(len(recording)), SampleHash: stringParameter(input.Parameters, "sampleHash", ""),
	}
	if protectedMinor(s.users[ownerID]) {
		consent := s.activeGuardianConsentLocked(ownerID)
		if consent == nil {
			return nil, apperr.Forbidden("监护授权已到期，请确认后重新录制")
		}
		voice.GuardianConsentID = consent.ID
	}
	err := s.writeLocalGeneratedFile(ownerID, voice.SampleID, "asset", s.samplePath(voice), "private:voice/"+voice.SampleID, recording)
	if err != nil {
		return nil, apperr.ServiceUnavailable("录音暂时无法保存，请稍后重试")
	}
	return voice, nil
}

func (s *Service) releaseVoiceSampleLocked(voice *personalVoice) {
	if voice.SampleID == "" {
		return
	}
	// 持久化文件在事务提交并且授权记录不再引用后，由现有文件清理队列回收。
	if _, managed := s.stateStore.(media.GeneratedFileRepository); !managed {
		if err := s.removeUploadFile(s.samplePath(voice)); err != nil {
			s.logger.Warn("voice sample cleanup pending", "job_id", voice.JobID)
			return
		}
	}
	voice.SampleID, voice.SampleHash, voice.SampleSize = "", "", 0
}

func (s *Service) recordVoiceConsentLocked(voice *personalVoice) {
	s.voiceClones[voice.ID] = voice
	s.auditChangeLocked(voice.actor(), "voice.consent", "voice", voice.ID, "本人确认录音授权", nil,
		map[string]any{"agreementVersion": voice.AgreementVersion, "consentedAt": voice.ConsentedAt, "jobId": voice.JobID, "guardianConsentId": voice.GuardianConsentID})
}

func (v *personalVoice) actor() identity.Actor {
	return identity.Actor{UserID: v.OwnerID, RequestID: v.RequestID}
}
