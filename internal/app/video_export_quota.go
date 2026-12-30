package app

import (
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
)

func (s *Service) videoRenderingEnabledLocked(owner string) bool {
	return s.FeatureEnabledLocked("export.video", owner) && strings.TrimSpace(s.cfg.FFmpegPath) != "" && (s.cfg.RendererURL != "" || s.cfg.ChromePath != "")
}

func (s *Service) VideoExportOptions(owner, workID string) (*video.ExportOptions, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.videoProjectLocked(owner, workID); err != nil {
		return nil, err
	}
	result := &video.ExportOptions{Server: s.videoRenderingEnabledLocked(owner), Audio: []video.AudioOption{}}
	if !result.Server {
		return result, nil
	}
	for _, asset := range s.assets {
		if availableVideoAudio(asset, owner) {
			result.Audio = append(result.Audio, video.AudioOption{ID: asset.ID, Name: asset.Name})
		}
	}
	sort.Slice(result.Audio, func(i, j int) bool {
		if result.Audio[i].Name == result.Audio[j].Name {
			return result.Audio[i].ID < result.Audio[j].ID
		}
		return result.Audio[i].Name < result.Audio[j].Name
	})
	return result, nil
}

// 排队和执行中的免费任务临时占位，只有成片提交成功才写入滚动 24 小时记录。
func (s *Service) checkVideoQuotaLocked(owner, exceptJob string, now time.Time) (bool, error) {
	if _, err := s.currentUserLocked(owner); err != nil {
		return false, err
	}
	if err := s.checkUserWriteAllowedLocked(owner); err != nil {
		return false, err
	}
	if _, plan := s.activeSubscriptionLocked(owner); plan != nil && plan.Level > 0 {
		return false, nil
	}
	for _, stamp := range s.videoExports[owner] {
		if stamp.After(now.Add(-24 * time.Hour)) {
			return true, apperr.Forbidden("免费账户每 24 小时可导出 1 次视频，开通会员后可无限导出")
		}
	}
	for id, source := range s.videoExportSources {
		if id == exceptJob || !source.FreeQuota || source.Project.OwnerID != owner {
			continue
		}
		if job := s.jobsByID[id]; job != nil && !ai.IsTerminal(job.Status) {
			return true, apperr.Conflict("已有视频正在合成，请先到任务中心查看")
		}
	}
	return true, nil
}

func (s *Service) recordVideoQuotaLocked(owner string, now time.Time) {
	if s.videoExports == nil {
		s.videoExports = map[string][]time.Time{}
	}
	s.videoExports[owner] = []time.Time{now}
}

func (s *Service) VideoExportTicket(userID, workID string) (*video.ExportTicket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, err := s.videoProjectLocked(userID, workID)
	if err != nil {
		return nil, err
	}
	if err := videoAgreementError(project); err != nil {
		return nil, err
	}
	shots, shotErr := project.ExportShots()
	if shotErr != nil {
		return nil, apperr.BadRequest(shotErr.Error())
	}
	now := time.Now().UTC()
	free, quotaErr := s.checkVideoQuotaLocked(userID, "", now)
	if quotaErr != nil {
		return nil, quotaErr
	}
	if s.videoTickets == nil {
		s.videoTickets = map[string]video.BrowserExport{}
	}
	// 浏览器按实际时长录制，需要为确认和网络重试额外预留时间。
	var duration time.Duration
	for _, shot := range shots {
		duration += time.Duration(max(1, shot.Duration) * float64(time.Second))
	}
	if project.CoverURL != "" {
		duration += time.Duration(video.CoverSeconds * float64(time.Second))
	}
	var id string
	expires := now.Add(duration + 15*time.Minute)
	for key, receipt := range s.videoTickets {
		if !receipt.ExpiresAt.After(now) {
			delete(s.videoTickets, key)
			continue
		}
		if receipt.OwnerID == userID && receipt.WorkID == workID && receipt.Version.Equal(project.UpdatedAt) &&
			receipt.Watermark == free && receipt.CompletedAt == nil {
			id = key
			if receipt.ExpiresAt.Sub(now) < duration+time.Minute {
				receipt.ExpiresAt = expires
				s.videoTickets[key] = receipt
				s.markDirtyLocked()
			}
			expires = receipt.ExpiresAt
		}
	}
	if id == "" {
		id = idgen.New("vxt")
		s.videoTickets[id] = video.BrowserExport{
			OwnerID: userID, WorkID: workID, Version: project.UpdatedAt,
			Watermark: free, ExpiresAt: expires,
		}
		s.markDirtyLocked()
	}
	remaining := -1
	if free {
		remaining = 1
	}
	width, height := project.ExportDimensions(1080)
	return &video.ExportTicket{
		TicketID: id, Allowed: true, Format: "webm/mp4", Width: width, Height: height,
		Watermark: free, Remaining: remaining, ExpiresAt: expires,
		Project: copyValue(*project), Shots: shots,
	}, nil
}

func (s *Service) CompleteBrowserVideoExport(owner, workID, ticketID string) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	ticket, ok := s.videoTickets[ticketID]
	if !ok || ticket.OwnerID != owner || ticket.WorkID != workID || !ticket.ExpiresAt.After(now) {
		return time.Time{}, apperr.NotFound("导出票据不存在或已过期")
	}
	project, err := s.videoProjectLocked(owner, workID)
	if err != nil {
		return time.Time{}, err
	}
	if ticket.CompletedAt != nil {
		return *ticket.CompletedAt, nil
	}
	if !project.UpdatedAt.Equal(ticket.Version) {
		return time.Time{}, apperr.Conflict("视频项目已有更新，请重新核对后导出")
	}
	if err := videoAgreementError(project); err != nil {
		return time.Time{}, err
	}
	free, quotaErr := s.checkVideoQuotaLocked(owner, "", now)
	if quotaErr != nil {
		return time.Time{}, quotaErr
	}
	if free && !ticket.Watermark {
		return time.Time{}, apperr.Forbidden("会员权益已变化，请重新导出")
	}
	if free {
		s.recordVideoQuotaLocked(owner, now)
	}
	ticket.CompletedAt = &now
	ticket.ExpiresAt = now.Add(24 * time.Hour)
	s.videoTickets[ticketID] = ticket
	s.markDirtyLocked()
	return now, nil
}
