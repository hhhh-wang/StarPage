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
	return s.CreateVideoProjectContext(context.Background(), identity.Actor{UserID: userID}, input, "")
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
	return s.PatchVideoProjectContext(context.Background(), identity.Actor{UserID: userID}, workID, input, "")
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
		ratio := video.NormalizeProjectRatio(firstNonEmpty(stringParameter(parameters, "ratio", ""), project.Ratio))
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
	count := max(1, min(4, intParameter(parameters, "count", 1)))
	ratio := video.NormalizeProjectRatio(stringParameter(parameters, "ratio", content.RatioLandscape))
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
