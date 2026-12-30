package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) pendingVoiceLocked(job ai.Job) (*personalVoice, error) {
	if err := s.voicePermissionLocked(job.OwnerID); err != nil {
		return nil, err
	}
	voice := s.voiceClones[voiceID(job.ID)]
	if voice == nil || voice.OwnerID != job.OwnerID || voice.JobID != job.ID || voice.AgreementVersion != voiceAgreementVersion ||
		voice.RevokedAt != nil || voice.CreatedAt != nil || voice.SampleID == "" || !s.sameVoiceEndpoints(voice) {
		return nil, apperr.Conflict("当前任务缺少有效录音授权，请重新录制")
	}
	if voice.GuardianConsentID != "" || protectedMinor(s.users[job.OwnerID]) {
		consent := s.activeGuardianConsentLocked(job.OwnerID)
		if consent == nil || consent.ID != voice.GuardianConsentID {
			return nil, apperr.Forbidden("监护授权已变更，请重新录制")
		}
	}
	return voice, nil
}

// 只在调用语音接口后分类。请求在本地被拒绝或由调用方取消时，不计入供应商熔断。
func (p *preparedGeneration) recordVoiceFailure(err error) {
	var local ai.SpeechRequestError
	p.VoiceFailed = !errors.As(err, &local) && !errors.Is(err, context.Canceled)
	p.TimedOut = p.TimedOut || errors.Is(err, context.DeadlineExceeded)
}

func (s *Service) executeVoiceClone(ctx context.Context, voice *personalVoice, prepared *preparedGeneration) {
	asset := media.Asset{StorageKey: s.samplePath(voice), Size: voice.SampleSize, Hash: voice.SampleHash}
	contents, err := s.readGenerationAsset(ctx, asset)
	if err != nil {
		prepared.InputErr = err
		return
	}
	if err := ai.ValidateVoiceSample(contents); err != nil {
		prepared.InputErr = apperr.BadRequest(err.Error())
		return
	}
	if err := s.checkWorkerDispatch(ctx); err != nil {
		prepared.InputErr = err
		return
	}
	result, err := s.voiceGateway.CloneVoice(ctx, ai.VoiceCloneRequest{
		JobID: voice.JobID, RequestID: voice.RequestID, AgreementVersion: voice.AgreementVersion, Audio: contents,
	})
	if err == nil || result.CostMicros != nil {
		prepared.Cloned = &result
	}
	if err != nil {
		prepared.recordVoiceFailure(err)
		prepared.InputErr = apperr.ServiceUnavailable("个人音色创建失败，请稍后重试")
	}
}

func (p *preparedGeneration) executeSpeech(ctx context.Context, plan *generationPlan) {
	if err := ctx.Err(); err != nil {
		p.InputErr = err
		return
	}
	track := &speechTrack{MimeType: "audio/wav", Mode: "local-synthesis"}
	p.Speech = track
	if plan.SpeechClient != nil {
		result, err := plan.SpeechClient.Synthesize(ctx, *plan.Speech)
		track.CostMicros = result.CostMicros
		if err == nil {
			track.Body, track.MimeType, track.Mode = result.Body, result.MimeType, "provider"
			return
		}
		p.recordVoiceFailure(err)
		if p.VoiceFailed {
			track.Mode = "local-fallback"
		}
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			p.InputErr = apperr.ServiceUnavailable("语音合成已中断，请稍后重试")
			return
		}
	}
	if plan.PersonalSpeech {
		p.InputErr = apperr.ServiceUnavailable("个人音色合成未完成，请稍后重试")
		return
	}
	track.Body = localNarrationWAV(plan.Speech.Text, plan.Speech.Speed)
}

func (s *Service) voiceOutputLocked(voice *personalVoice, result *ai.VoiceCloneResult) (map[string]any, error) {
	if result == nil || result.ProviderVoiceID == "" {
		return nil, apperr.ServiceUnavailable("语音服务未返回可用的个人音色")
	}
	for _, item := range s.voices {
		if result.ProviderVoiceID == item.ProviderVoiceID || result.ProviderVoiceID == item.ID || result.ProviderVoiceID == item.Name {
			return nil, apperr.Conflict("服务商返回的音色与系统音色重复，请联系平台")
		}
	}
	for _, existing := range s.voiceClones {
		if voice.SpeechEndpoint == existing.SpeechEndpoint && result.ProviderVoiceID == existing.ProviderVoiceID {
			return nil, apperr.Conflict("服务商返回了已使用的音色，请联系平台")
		}
	}
	return map[string]any{"voiceId": voice.ID, "voiceName": voice.Name, "status": "ready", "mode": "voice-clone"}, nil
}

// 与积分结算同一步生效，失败和取消只释放录音及授权，不能激活迟到的上游结果。
func (s *Service) finishVoiceJobLocked(job *ai.Job, result *ai.VoiceCloneResult) {
	if jobToolKey(job) != "voice-clone" {
		return
	}
	voice := s.voiceClones[voiceID(job.ID)]
	if voice == nil || voice.RevokedAt != nil || voice.CreatedAt != nil {
		return
	}
	s.releaseVoiceSampleLocked(voice)
	if job.Status == ai.JobSucceeded && result != nil {
		now := time.Now().UTC()
		voice.CreatedAt = &now
		voice.ProviderVoiceID = result.ProviderVoiceID
		s.auditLocked(voice.actor(), "voice.activate", "voice", voice.ID, "个人音色创建完成")
		return
	}
	s.revokeVoiceLocked(voice, voice.actor(), "任务未完成，终止本次录音授权", job.Attempts > 0)
}

func (s *Service) RevokeVoiceClone(actor identity.Actor, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.currentUserLocked(actor.UserID); err != nil {
		return err
	}
	voice := s.voiceClones[id]
	if voice == nil || voice.OwnerID != actor.UserID || voice.CreatedAt == nil {
		return apperr.NotFound("未找到个人音色")
	}
	s.revokeVoiceLocked(voice, actor, "本人撤销个人音色授权", true)
	return nil
}

func (s *Service) revokeVoiceLocked(voice *personalVoice, actor identity.Actor, reason string, notifyProvider bool) {
	if voice.RevokedAt != nil {
		return
	}
	now := time.Now().UTC()
	voice.RevokedAt = &now
	if notifyProvider {
		voice.RevokeAfter = &now
		select {
		case s.voiceRevokeWake <- struct{}{}:
		default:
		}
	}
	s.auditLocked(actor, "voice.revoke", "voice", voice.ID, reason)
	s.markDirtyLocked()
}

func (s *Service) revokeOwnerVoicesLocked(ownerID, guardianID string) {
	for _, voice := range s.voiceClones {
		if voice.OwnerID != ownerID || voice.RevokedAt != nil || guardianID != "" && voice.GuardianConsentID != guardianID {
			continue
		}
		if voice.CreatedAt == nil {
			job := s.jobsByID[voice.JobID]
			if job != nil && (job.Status == ai.JobQueued || job.Status == ai.JobRunning) {
				if _, err := s.cancelJobLocked(ownerID, job.ID); err == nil {
					continue
				}
			}
			s.releaseVoiceSampleLocked(voice)
		}
		s.revokeVoiceLocked(voice, voice.actor(), "账号或关联监护授权已终止", true)
	}
}

func (s *Service) voiceRevokeLoop() {
	defer s.background.Done()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			if s.stateStore == nil {
				s.retryVoiceSampleCleanup()
			}
		case <-s.voiceRevokeWake:
		}
		for s.ctx.Err() == nil && s.processVoiceRevocation() {
		}
	}
}

func (s *Service) retryVoiceSampleCleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, voice := range s.voiceClones {
		if voice.SampleID != "" && (voice.CreatedAt != nil || voice.RevokedAt != nil) {
			s.releaseVoiceSampleLocked(voice)
		}
	}
}

// 先提交停用和下次重试时间，再在写锁外通知服务商。多个实例使用相同 jobId 重放撤销。
func (s *Service) processVoiceRevocation() bool {
	now := time.Now().UTC()
	endpoint := voiceEndpoint(s.cfg.VoiceCloneProviderURL)
	s.mu.RLock()
	var id string
	for key, v := range s.voiceClones {
		if v.CloneEndpoint == endpoint && v.RevokeAfter != nil && !v.RevokeAfter.After(now) {
			id = key
			break
		}
	}
	s.mu.RUnlock()
	if id == "" {
		return false
	}
	var task personalVoice
	if err := s.runBackgroundStateStep("voice revoke claim", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		v := s.voiceClones[id]
		if v == nil || v.CloneEndpoint != endpoint || v.RevokeAfter == nil || v.RevokeAfter.After(now) {
			return nil
		}
		next := now.Add(2 * time.Minute)
		v.RevokeAfter = &next
		task = *v
		s.markDirtyLocked()
		return nil
	}); err != nil || task.ID == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	if err := s.voiceGateway.RevokeVoice(ctx, task.JobID, task.RequestID, task.ProviderVoiceID); err != nil {
		s.logger.Warn("voice removal pending", "job_id", task.JobID)
		return true
	}
	return s.runBackgroundStateStep("voice revoke confirmation", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		v := s.voiceClones[id]
		if v == nil || v.RevokeAfter == nil || v.JobID != task.JobID {
			return nil
		}
		removed := time.Now().UTC()
		v.ProviderVoiceID = ""
		v.RevokeAfter = nil
		v.RemovedAt = &removed
		s.auditLocked(v.actor(), "voice.remove", "voice", v.ID, "服务商已确认删除个人音色")
		s.markDirtyLocked()
		return nil
	}) == nil
}

func isPersonalVoice(parameters map[string]any) bool {
	return strings.HasPrefix(stringParameter(parameters, "voice", ""), "vcl_")
}
