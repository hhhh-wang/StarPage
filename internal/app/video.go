package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
)

func (s *Service) CreateVideoProject(userID string, input video.CreateProjectInput) (*WorkDetail, error) {
	if !input.AgreementAccepted {
		return nil, apperr.BadRequest("首次使用视频创作前，请阅读并同意视频服务协议")
	}
	theme := strings.TrimSpace(input.Theme)
	if theme == "" {
		return nil, apperr.BadRequest("请先写下视频想讲的故事")
	}
	detail, err := s.CreateWork(userID, content.CreateWorkInput{
		Type:     content.WorkTypeVideo,
		Title:    strings.TrimSpace(input.Title),
		Theme:    theme,
		Genre:    strings.TrimSpace(input.Genre),
		Style:    strings.TrimSpace(input.Style),
		Ratio:    normalizeVideoRatio(input.Ratio),
		Language: "zh-CN",
	})
	if err != nil {
		return nil, err
	}
	agreementVersion := strings.TrimSpace(input.AgreementVersion)
	if agreementVersion == "" {
		agreementVersion = identity.AgreementVersion
	}
	s.mu.Lock()
	project := s.videos[detail.Work.ID]
	if project == nil {
		s.mu.Unlock()
		return nil, apperr.Internal("视频项目初始化失败")
	}
	now := time.Now().UTC()
	project.Step = video.StepStory
	project.Theme = theme
	project.AgreementVersion = agreementVersion
	project.AgreementAcceptedAt = &now
	project.UpdatedAt = now
	result := copyValue(*project)
	s.mu.Unlock()
	detail.Video = &result
	return detail, nil
}

func (s *Service) GetVideoProject(userID, workID string) (*video.Project, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.GetVideoProjectContext(ctx, userID, workID)
}

func (s *Service) cachedVideoProject(userID, workID string) (*video.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	project, appErr := s.videoProjectLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	result := copyValue(*project)
	return &result, nil
}

func (s *Service) PatchVideoProject(userID, workID string, input video.PatchProjectInput) (*video.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, appErr := s.videoProjectLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	work := s.works[workID]
	if work == nil {
		return nil, apperr.NotFound("视频作品不存在")
	}
	if err := video.ValidatePatch(input); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if err := s.checkUserWriteAllowedLocked(userID); err != nil {
		return nil, err
	}
	nextProject, nextWork := copyValue(*project), copyValue(*work)
	project, work = &nextProject, &nextWork
	if input.Step != nil {
		project.Step = *input.Step
	}
	if input.Theme != nil {
		project.Theme = strings.TrimSpace(*input.Theme)
	}
	if input.Genre != nil {
		project.Genre = strings.TrimSpace(*input.Genre)
	}
	if input.Script != nil {
		project.Script = strings.TrimSpace(*input.Script)
	}
	if input.Summary != nil {
		project.Summary = strings.TrimSpace(*input.Summary)
	}
	if input.Moral != nil {
		project.Moral = strings.TrimSpace(*input.Moral)
	}
	if input.Style != nil && strings.TrimSpace(*input.Style) != "" {
		project.Style = strings.TrimSpace(*input.Style)
		work.Style = project.Style
	}
	if input.Ratio != nil {
		project.Ratio = normalizeVideoRatio(*input.Ratio)
		work.Ratio = project.Ratio
	}
	if input.Voice != nil {
		project.Voice = strings.TrimSpace(*input.Voice)
	}
	if input.MusicID != nil {
		project.MusicID = strings.TrimSpace(*input.MusicID)
	}
	if input.MusicTitle != nil {
		project.MusicTitle = strings.TrimSpace(*input.MusicTitle)
	}
	if input.SubtitleStyle != nil {
		project.SubtitleStyle = normalizeSubtitleStyle(*input.SubtitleStyle)
	}
	if input.SubtitleFontSize != nil {
		project.SubtitleFontSize = clampInt(*input.SubtitleFontSize, 28, 64)
	}
	if input.SubtitlePosition != nil {
		project.SubtitlePosition = normalizeSubtitlePosition(*input.SubtitlePosition)
	}
	if input.CoverTitle != nil {
		project.CoverTitle = strings.TrimSpace(*input.CoverTitle)
	}
	if input.CoverSubtitle != nil {
		project.CoverSubtitle = strings.TrimSpace(*input.CoverSubtitle)
	}
	if input.CoverURL != nil {
		project.CoverURL = strings.TrimSpace(*input.CoverURL)
		work.CoverURL = project.CoverURL
	}
	if input.AgreementAccepted != nil {
		now := time.Now().UTC()
		project.AgreementVersion = strings.TrimSpace(valueOr(input.AgreementVersion, identity.AgreementVersion))
		project.AgreementAcceptedAt = &now
	}
	if input.Shots != nil {
		project.Shots = sanitizeVideoShots(*input.Shots)
	}
	project.Duration = 0
	for _, shot := range project.Shots {
		project.Duration += shot.Duration
	}
	if input.Duration != nil && len(project.Shots) == 0 {
		project.Duration = clampFloat(*input.Duration, 1, 300)
	}
	now := time.Now().UTC()
	project.UpdatedAt = now
	work.UpdatedAt = now
	work.PageCount = len(project.Shots)
	s.videos[workID] = project
	s.works[workID] = work
	s.markDirtyLocked()
	result := copyValue(*project)
	return &result, nil
}

func (s *Service) GenerateVideoScript(userID, workID string, requestIDs ...string) (*ai.Job, error) {
	s.mu.RLock()
	project, appErr := s.videoProjectLocked(userID, workID)
	if appErr != nil {
		s.mu.RUnlock()
		return nil, appErr
	}
	if err := videoAgreementError(project); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	theme := firstNonEmpty(project.Theme, s.works[workID].Title)
	parameters := map[string]any{
		"stage": "script",
		"genre": project.Genre,
		"style": project.Style,
		"ratio": project.Ratio,
	}
	s.mu.RUnlock()
	return s.CreateJob(userID, ai.CreateJobInput{
		RequestID:  firstRequestID(requestIDs),
		WorkID:     workID,
		Capability: ai.CapVideo,
		Prompt:     theme,
		Parameters: parameters,
	})
}

func (s *Service) GenerateVideoStoryboard(userID, workID string, requestIDs ...string) (*ai.Job, error) {
	s.mu.RLock()
	project, appErr := s.videoProjectLocked(userID, workID)
	if appErr != nil {
		s.mu.RUnlock()
		return nil, appErr
	}
	if err := videoAgreementError(project); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	if strings.TrimSpace(project.Script) == "" {
		s.mu.RUnlock()
		return nil, apperr.BadRequest("请先生成或填写视频脚本")
	}
	prompt := truncateRunes(project.Script, 800)
	parameters := map[string]any{
		"stage": "storyboard",
		"style": project.Style,
		"ratio": project.Ratio,
	}
	s.mu.RUnlock()
	return s.CreateJob(userID, ai.CreateJobInput{
		RequestID:  firstRequestID(requestIDs),
		WorkID:     workID,
		Capability: ai.CapVideo,
		Prompt:     prompt,
		Parameters: parameters,
	})
}

func (s *Service) GenerateVideoShot(userID, workID, shotID string, requestIDs ...string) (*ai.Job, error) {
	s.mu.RLock()
	project, appErr := s.videoProjectLocked(userID, workID)
	if appErr != nil {
		s.mu.RUnlock()
		return nil, appErr
	}
	if err := videoAgreementError(project); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	var shot *video.Shot
	for i := range project.Shots {
		if project.Shots[i].ID == shotID {
			shot = &project.Shots[i]
			break
		}
	}
	if shot == nil {
		s.mu.RUnlock()
		return nil, apperr.NotFound("视频镜头不存在")
	}
	prompt := firstNonEmpty(shot.Prompt, shot.Visual, shot.Narration)
	parameters := map[string]any{
		"stage":  "shot",
		"shotId": shotID,
		"style":  project.Style,
		"ratio":  project.Ratio,
	}
	s.mu.RUnlock()
	return s.CreateJob(userID, ai.CreateJobInput{
		RequestID:  firstRequestID(requestIDs),
		WorkID:     workID,
		Capability: ai.CapVideo,
		Prompt:     prompt,
		Parameters: parameters,
	})
}

func (s *Service) CreateVideoCoverJob(userID, workID, prompt string, requestIDs ...string) (*ai.Job, error) {
	s.mu.RLock()
	project, appErr := s.videoProjectLocked(userID, workID)
	if appErr != nil {
		s.mu.RUnlock()
		return nil, appErr
	}
	if err := videoAgreementError(project); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = firstNonEmpty(project.CoverTitle, project.Theme, s.works[workID].Title)
	}
	parameters := map[string]any{
		"stage": "cover",
		"style": project.Style,
		"ratio": project.Ratio,
	}
	s.mu.RUnlock()
	return s.CreateJob(userID, ai.CreateJobInput{
		RequestID:  firstRequestID(requestIDs),
		WorkID:     workID,
		Capability: ai.CapVideo,
		Prompt:     prompt,
		Parameters: parameters,
	})
}

func (s *Service) VideoExportTicket(userID, workID string) (*video.ExportTicket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, appErr := s.videoProjectLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	if err := videoAgreementError(project); err != nil {
		return nil, err
	}
	readyShots := make([]video.ExportShot, 0, len(project.Shots))
	for _, shot := range project.Shots {
		if strings.TrimSpace(shot.ImageURL) == "" {
			return nil, apperr.BadRequest("仍有镜头缺少画面，请补齐后再导出，避免遗漏内容")
		}
		readyShots = append(readyShots, video.ExportShot{
			ID:                 shot.ID,
			ImageURL:           shot.ImageURL,
			Narration:          shot.Narration,
			Subtitle:           firstNonEmpty(shot.Subtitle, shot.Narration),
			Duration:           shot.Duration,
			Transition:         shot.Transition,
			TransitionDuration: shot.TransitionDuration,
		})
	}
	if len(readyShots) == 0 {
		return nil, apperr.BadRequest("请先生成至少一个镜头画面")
	}
	now := time.Now().UTC()
	_, plan := s.activeSubscriptionLocked(userID)
	level := 0
	if plan != nil {
		level = plan.Level
	}
	remaining := -1
	if level == 0 {
		recent := make([]time.Time, 0, len(s.videoExports[userID])+1)
		for _, exportedAt := range s.videoExports[userID] {
			if exportedAt.After(now.Add(-24 * time.Hour)) {
				recent = append(recent, exportedAt)
			}
		}
		s.videoExports[userID] = recent
		if len(recent) >= 1 {
			return nil, apperr.Forbidden("免费账户每 24 小时可导出 1 次视频，开通会员后可无限导出")
		}
		remaining = 0
		s.videoExports[userID] = append(s.videoExports[userID], now)
	}
	width, height := videoDimensions(project.Ratio)
	projectCopy := copyValue(*project)
	return &video.ExportTicket{
		Allowed:   true,
		Format:    "webm/mp4",
		Width:     width,
		Height:    height,
		Watermark: level == 0,
		Remaining: remaining,
		ExpiresAt: now.Add(15 * time.Minute),
		Project:   projectCopy,
		Shots:     readyShots,
	}, nil
}

func (s *Service) videoProjectLocked(userID, workID string) (*video.Project, *apperr.Error) {
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	if work.Type != content.WorkTypeVideo {
		return nil, apperr.BadRequest("该作品不是视频")
	}
	project := s.videos[workID]
	if project == nil {
		return nil, apperr.NotFound("视频项目不存在")
	}
	return project, nil
}

func videoAgreementError(project *video.Project) error {
	if project == nil || project.AgreementAcceptedAt == nil {
		return apperr.BadRequest("请先阅读并同意视频服务协议")
	}
	return nil
}

func sanitizeVideoShots(shots []video.Shot) []video.Shot {
	result := make([]video.Shot, 0, len(shots))
	for index, shot := range shots {
		shot.ID = strings.TrimSpace(shot.ID)
		if shot.ID == "" {
			shot.ID = idgen.New("vsh")
		}
		shot.Index = index + 1
		shot.Title = firstNonEmpty(strings.TrimSpace(shot.Title), fmt.Sprintf("镜头 %02d", index+1))
		shot.Narration = strings.TrimSpace(shot.Narration)
		shot.Visual = strings.TrimSpace(shot.Visual)
		shot.Prompt = strings.TrimSpace(shot.Prompt)
		shot.Subtitle = firstNonEmpty(strings.TrimSpace(shot.Subtitle), shot.Narration)
		if shot.Duration <= 0 {
			shot.Duration = 4
		} else {
			shot.Duration = clampFloat(shot.Duration, 1, 30)
		}
		shot.Transition = normalizeTransition(shot.Transition)
		if shot.TransitionDuration <= 0 {
			shot.TransitionDuration = video.DefaultTransitionDuration
		} else {
			shot.TransitionDuration = clampFloat(shot.TransitionDuration, video.MinTransitionDuration, video.MaxTransitionDuration)
		}
		shot.Status = firstNonEmpty(shot.Status, video.ShotDraft)
		if strings.TrimSpace(shot.ImageURL) != "" {
			shot.Status = video.ShotReady
		}
		result = append(result, shot)
	}
	return result
}

func normalizeVideoRatio(ratio string) string {
	switch ratio {
	case content.RatioLandscape, content.RatioPortrait, content.RatioSquare:
		return ratio
	default:
		return content.RatioLandscape
	}
}

func normalizeTransition(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "slide", "zoom", "none", video.TransitionFade:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return video.TransitionFade
	}
}

func normalizeSubtitleStyle(value string) string {
	switch strings.TrimSpace(value) {
	case "minimal", "storybook", "candy":
		return strings.TrimSpace(value)
	default:
		return "candy"
	}
}

func normalizeSubtitlePosition(value string) string {
	switch strings.TrimSpace(value) {
	case "top", "middle", "bottom":
		return strings.TrimSpace(value)
	default:
		return "bottom"
	}
}

func videoDimensions(ratio string) (int, int) {
	switch normalizeVideoRatio(ratio) {
	case content.RatioPortrait:
		return 1080, 1920
	case content.RatioSquare:
		return 1080, 1080
	default:
		return 1920, 1080
	}
}

func videoPublicationPages(project *video.Project) []editor.Page {
	pages := make([]editor.Page, 0, len(project.Shots))
	for index, shot := range project.Shots {
		pages = append(pages, editor.Page{
			ID:              shot.ID,
			Index:           index,
			Kind:            "video_shot",
			Ratio:           project.Ratio,
			Background:      shot.ImageURL,
			BackgroundColor: "#141426",
			Narration:       firstNonEmpty(shot.Subtitle, shot.Narration),
			AudioStatus:     "",
			Objects:         []editor.CanvasObject{},
		})
	}
	return pages
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func clampFloat(value, minValue, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func valueOr(value *string, fallback string) string {
	if value == nil {
		return fallback
	}
	return *value
}

func (s *Service) generateVideoLocked(ownerID, workID, prompt string, parameters map[string]any, prepared *gatewayResult) (map[string]any, error) {
	work := s.works[workID]
	if work == nil || work.Type != content.WorkTypeVideo {
		return s.generateStandaloneVideoImages(ownerID, prompt, parameters, prepared)
	}
	project := s.videos[workID]
	if project == nil {
		return nil, fmt.Errorf("视频项目不存在")
	}
	if err := videoAgreementError(project); err != nil {
		return nil, err
	}
	stage := strings.ToLower(stringParameter(parameters, "stage", ""))
	now := time.Now().UTC()
	switch stage {
	case "script":
		book := &content.Book{
			Theme:    firstNonEmpty(prompt, project.Theme, work.Title),
			Genre:    firstNonEmpty(project.Genre, "成长故事"),
			AgeRange: "6-10岁",
			Language: "zh-CN",
		}
		generated := storyResult{}
		if gateway, gatewayErr := decodeGatewayResult(prepared); gatewayErr == nil {
			generated.Story = gateway.Story
			generated.Synopsis = gateway.Synopsis
			generated.Moral = gateway.Moral
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway video script failed; using local generator", "error", gatewayErr)
		}
		if generated.Story == "" {
			generated = generateStory(firstNonEmpty(prompt, project.Theme), book, project.Style)
		}
		project.Script = generated.Story
		project.Summary = generated.Synopsis
		project.Moral = generated.Moral
		project.Step = video.StepStory
		project.UpdatedAt = now
		work.UpdatedAt = now
		return map[string]any{
			"stage":    "script",
			"script":   project.Script,
			"summary":  project.Summary,
			"moral":    project.Moral,
			"workType": "video",
		}, nil
	case "storyboard":
		paragraphs := splitStoryParagraphs(project.Script)
		if len(paragraphs) == 0 {
			paragraphs = splitStoryParagraphs(prompt)
		}
		if len(paragraphs) == 0 {
			paragraphs = []string{firstNonEmpty(project.Theme, work.Title, "一段新的星光旅程")}
		}
		if len(paragraphs) > 7 {
			paragraphs = paragraphs[:7]
		}
		gatewayShots := []content.Shot{}
		gatewayImages := []string{}
		if gateway, gatewayErr := decodeGatewayResult(prepared); gatewayErr == nil {
			gatewayShots = gateway.Shots
			gatewayImages = gatewayImageURLs(gateway.Images)
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway video storyboard failed; using local generator", "error", gatewayErr)
		}
		shots := make([]video.Shot, 0, len(paragraphs))
		for index, paragraph := range paragraphs {
			outline := content.Shot{}
			if index < len(gatewayShots) {
				outline = gatewayShots[index]
			}
			visual := fmt.Sprintf("%s，第 %d 个镜头，围绕“%s”，统一角色造型，%s，%s风格，电影感构图，柔和自然光",
				project.Theme, index+1, truncateRunes(paragraph, 80), project.Ratio, project.Style)
			if outline.Visual != "" {
				visual = outline.Visual
			}
			imageURL := ""
			if index < len(gatewayImages) {
				imageURL = gatewayImages[index]
			}
			if imageURL == "" {
				imageURL = s.createArtwork(visual, project.Style, project.Ratio, ownerID)
			}
			title := fmt.Sprintf("镜头 %02d · %s", index+1, actTitle(index, len(paragraphs)))
			if outline.Title != "" {
				title = outline.Title
			}
			narration := truncateRunes(paragraph, 180)
			if outline.Narration != "" {
				narration = outline.Narration
			}
			shots = append(shots, video.Shot{
				ID:                 idgen.New("vsh"),
				Index:              index + 1,
				Title:              title,
				Narration:          narration,
				Visual:             visual,
				Prompt:             visual,
				ImageURL:           imageURL,
				Duration:           4,
				Transition:         video.TransitionFade,
				TransitionDuration: video.DefaultTransitionDuration,
				Subtitle:           truncateRunes(narration, 60),
				Status:             video.ShotReady,
			})
		}
		project.Shots = shots
		project.Duration = float64(len(shots)) * 4
		project.Step = video.StepShots
		project.UpdatedAt = now
		work.PageCount = len(shots)
		work.UpdatedAt = now
		return map[string]any{
			"stage":     "storyboard",
			"shots":     shots,
			"pageCount": len(shots),
			"workType":  "video",
		}, nil
	case "shot":
		shotID := stringParameter(parameters, "shotId", "")
		var target *video.Shot
		for index := range project.Shots {
			if project.Shots[index].ID == shotID {
				target = &project.Shots[index]
				break
			}
		}
		if target == nil {
			return nil, fmt.Errorf("视频镜头不存在")
		}
		style := firstNonEmpty(stringParameter(parameters, "style", ""), project.Style)
		ratio := normalizeVideoRatio(firstNonEmpty(stringParameter(parameters, "ratio", ""), project.Ratio))
		imagePrompt := firstNonEmpty(prompt, target.Prompt, target.Visual, target.Narration)
		imageURL := ""
		if gateway, gatewayErr := decodeGatewayResult(prepared); gatewayErr == nil {
			if images := gatewayImageURLs(gateway.Images); len(images) > 0 {
				imageURL = images[0]
			} else if images := gatewayImageURLs([]string{gateway.ImageURL}); len(images) > 0 {
				imageURL = images[0]
			}
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway video shot failed; using local generator", "error", gatewayErr)
		}
		if imageURL == "" {
			imageURL = s.createArtwork(imagePrompt, style, ratio, ownerID)
		}
		target.ImageURL = imageURL
		target.Status = video.ShotReady
		project.UpdatedAt = now
		work.UpdatedAt = now
		return map[string]any{
			"stage":    "shot",
			"images":   []string{imageURL},
			"imageUrl": imageURL,
			"shotId":   shotID,
			"workType": "video",
		}, nil
	case "cover":
		coverPrompt := firstNonEmpty(prompt, project.CoverTitle, work.Title)
		imageURL := ""
		if gateway, gatewayErr := decodeGatewayResult(prepared); gatewayErr == nil {
			if images := gatewayImageURLs(gateway.Images); len(images) > 0 {
				imageURL = images[0]
			} else if images := gatewayImageURLs([]string{gateway.ImageURL}); len(images) > 0 {
				imageURL = images[0]
			}
		} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
			s.logger.Warn("AI gateway video cover failed; using local generator", "error", gatewayErr)
		}
		if imageURL == "" {
			imageURL = s.createArtwork(coverPrompt, project.Style, project.Ratio, ownerID)
		}
		project.CoverURL = imageURL
		project.CoverTitle = firstNonEmpty(project.CoverTitle, work.Title)
		project.UpdatedAt = now
		work.CoverURL = imageURL
		work.UpdatedAt = now
		return map[string]any{
			"stage":    "cover",
			"images":   []string{imageURL},
			"imageUrl": imageURL,
			"workType": "video",
		}, nil
	default:
		return s.generateStandaloneVideoImages(ownerID, prompt, parameters, prepared)
	}
}

func (s *Service) generateStandaloneVideoImages(ownerID, prompt string, parameters map[string]any, prepared *gatewayResult) (map[string]any, error) {
	count := intParameter(parameters, "count", 1)
	count = clampInt(count, 1, 4)
	ratio := normalizeVideoRatio(stringParameter(parameters, "ratio", content.RatioLandscape))
	style := stringParameter(parameters, "style", "治愈手绘")
	images := []string{}
	if gateway, gatewayErr := decodeGatewayResult(prepared); gatewayErr == nil {
		images = gatewayImageURLs(gateway.Images)
		if len(images) == 0 && gateway.ImageURL != "" {
			images = gatewayImageURLs([]string{gateway.ImageURL})
		}
		if len(images) > count {
			images = images[:count]
		}
	} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
		s.logger.Warn("AI gateway standalone video failed; using local generator", "error", gatewayErr)
	}
	if len(images) == 0 {
		images = make([]string, 0, count)
		for index := 0; index < count; index++ {
			imagePrompt := prompt
			if index > 0 {
				imagePrompt = fmt.Sprintf("%s，镜头方案 %d", prompt, index+1)
			}
			images = append(images, s.createArtwork(imagePrompt, style, ratio, ownerID))
		}
	}
	return map[string]any{
		"images":   images,
		"prompt":   prompt,
		"style":    style,
		"workType": "video",
	}, nil
}
