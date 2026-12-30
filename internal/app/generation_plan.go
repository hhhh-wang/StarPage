package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type generationPlan struct {
	Capability     string
	EstimatedCost  int64
	Input          map[string]any
	SourceStamp    string
	Gateway        *ai.GenerateRequest
	Edit           *editAssets
	Speech         *ai.SpeechRequest
	SpeechClient   ai.SpeechProvider
	Voice          *personalVoice
	PersonalSpeech bool
	Export         *documentExportPlan
	Video          *videoExportPlan
}

type speechTrack struct {
	Body       []byte
	MimeType   string
	Mode       string
	CostMicros *int64
}

type preparedGeneration struct {
	Gateway     *gatewayResult
	InputErr    error
	Preview     *editPreview
	Speech      *speechTrack
	Cloned      *ai.VoiceCloneResult
	VoiceFailed bool
	Export      *preparedExport
	TimedOut    bool
}

func (p preparedGeneration) contactedProvider() bool {
	if p.Gateway != nil {
		var local ai.SpeechRequestError
		return !errors.As(p.Gateway.Err, &local) && !errors.Is(p.Gateway.Err, context.Canceled)
	}
	return p.VoiceFailed ||
		p.Cloned != nil && p.Cloned.ProviderVoiceID != "" ||
		p.Speech != nil && p.Speech.Mode == "provider"
}

func (p preparedGeneration) upstreamFailed() bool {
	return p.VoiceFailed || p.Gateway != nil && p.Gateway.Err != nil && p.contactedProvider()
}

func (s *Service) prepareGenerationPlanLocked(job ai.Job) (*generationPlan, error) {
	input := copyMap(job.Input)
	input["provider"], input["model"] = job.Provider, job.Model
	parameters, _ := input["parameters"].(map[string]any)
	if parameters == nil {
		parameters = map[string]any{}
	}
	delete(parameters, "creativeSourceStamp")
	delete(parameters, "_creativeSourceStamp")
	parameters["__jobId"] = job.ID
	parameters["__requestId"] = job.RequestID
	input["parameters"] = parameters
	stamp, err := s.generationSourceStampLocked(job, parameters)
	if err != nil {
		return nil, err
	}
	if job.CreativeSourceStamp != "" && job.CreativeSourceStamp != stamp {
		return nil, apperr.Conflict("排队期间目标内容已更新，结果未应用。请确认最新内容后重新生成。")
	}
	plan := &generationPlan{Input: input, SourceStamp: stamp, Capability: job.Capability, EstimatedCost: s.upstreamCostMicrosLocked(job.Model)}
	if job.Provider == localProvider && (jobToolKey(&job) == "voice-clone" || job.Capability == ai.CapTTS && isPersonalVoice(parameters)) {
		return nil, apperr.Conflict("个人音色需要有效的语音通道，请重新提交")
	}
	prompt := stringParameter(input, "prompt", "")
	workID := job.WorkID
	var storyboardLength int
	switch job.Capability {
	case ai.CapStory, ai.CapStoryboard:
		if s.books[workID] == nil {
			return nil, apperr.NotFound("作品设定不存在")
		}
	case ai.CapPageImage:
		characters, _, seed := s.characterConsistencyLocked(workID)
		if characters != "" {
			prompt += "。角色设定：" + characters + fmt.Sprintf("。固定角色种子：%d", seed)
		}
	case ai.CapCard:
		card := s.cardsByID[stringParameter(parameters, "cardId", "")]
		set := s.cardSets[workID]
		if card == nil || set == nil || s.cardThemes[set.ThemeID] == nil {
			return nil, apperr.NotFound("卡牌或主题不存在")
		}
		theme := s.cardThemes[set.ThemeID]
		prompt = strings.Join([]string{card.Name, card.Title, card.Element, theme.Prompt, theme.Faction, "单张卡牌主图，正面构图，无文字"}, "，")
	case ai.CapVideo:
		work := s.works[workID]
		if work == nil || work.Type != content.WorkTypeVideo {
			workID = ""
			break
		}
		project := s.videos[workID]
		if project == nil {
			return nil, apperr.NotFound("视频项目不存在")
		}
		if err := videoAgreementError(project); err != nil {
			return nil, err
		}
		switch strings.ToLower(stringParameter(parameters, "stage", "")) {
		case "shot":
			shotID := stringParameter(parameters, "shotId", "")
			found := false
			for _, shot := range project.Shots {
				if shot.ID == shotID {
					prompt = firstNonEmpty(prompt, shot.Prompt, shot.Visual, shot.Narration)
					found = true
					break
				}
			}
			if !found {
				return nil, apperr.NotFound("视频镜头不存在")
			}
		case "cover":
			prompt = firstNonEmpty(prompt, project.CoverTitle, work.Title)
		case "storyboard":
			storyboardLength = len(videoStoryboardParagraphs(project, prompt, work.Title))
		case "script":
		default:
			workID = ""
		}
	case ai.CapTTS:
		if jobToolKey(&job) == "voice-clone" {
			pending, err := s.pendingVoiceLocked(job)
			if err != nil {
				return nil, err
			}
			voice := *pending
			plan.Voice = &voice
			return plan, nil
		}
		text := strings.TrimSpace(firstNonEmpty(prompt, stringParameter(parameters, "text", "")))
		if text == "" || len([]rune(text)) > 5000 {
			return nil, apperr.BadRequest("语音合成文本须为 1–5000 个字符")
		}
		voice, err := s.speechVoiceLocked(job.OwnerID, stringParameter(parameters, "voice", "star-gentle"))
		if err != nil {
			return nil, err
		}
		plan.PersonalSpeech = isPersonalVoice(parameters)
		speed := floatParameter(parameters, "speed", 1)
		if speed <= 0 {
			speed = 1
		}
		speed = math.Max(0.6, math.Min(1.5, speed))
		plan.Speech = &ai.SpeechRequest{JobID: job.ID, RequestID: job.RequestID, Text: text, Voice: voice, Speed: speed, Format: "wav"}
		if job.Provider != localProvider {
			plan.SpeechClient = s.speechProvider
		}
		return plan, nil
	case ai.CapExport:
		if source, ok := s.videoExportSources[job.ID]; ok {
			plan.Video, err = s.prepareVideoExportLocked(job, source)
		} else {
			plan.Export, err = s.prepareDocumentExportLocked(job)
		}
		if err != nil {
			return nil, err
		}
		return plan, nil
	case ai.CapModeration:
		return plan, nil
	case ai.CapImageEdit:
		plan.Edit, err = s.editAssetsLocked(job.OwnerID, jobToolKey(&job), parameters)
		if err != nil {
			return nil, err
		}
	case ai.CapImage, ai.CapCharacter, ai.CapText:
	default:
		return nil, apperr.BadRequest("不支持的生成能力")
	}
	if job.Provider == localProvider && plan.Edit == nil {
		return plan, nil
	}
	request := gatewayRequest(job.Capability, prompt, job.Provider, job.Model, workID, parameters)
	request.StoryboardLength = storyboardLength
	plan.Gateway = &request
	return plan, nil
}

func (s *Service) executeGenerationPlan(parent context.Context, plan *generationPlan) preparedGeneration {
	ctx, cancel := context.WithTimeout(parent, ai.GenerationTimeout(plan.Capability))
	defer cancel()
	if s.ctx != nil {
		stop := context.AfterFunc(s.ctx, cancel)
		defer stop()
	}
	prepared := preparedGeneration{}
	if plan.Export != nil {
		prepared.Export = s.executeDocumentExport(ctx, plan.Export)
	}
	if plan.Video != nil {
		prepared.Export = s.executeVideoExport(ctx, plan.Video)
	}
	if plan.Edit != nil {
		pictures, editErr := s.prepareImageEdit(ctx, plan.Edit, plan.Gateway)
		if editErr != nil {
			prepared.InputErr = editErr
		} else if len(pictures) > 0 {
			prepared.Preview = &editPreview{Reference: plan.Edit.Reference, Pictures: pictures}
		}
	}
	if plan.Gateway != nil && prepared.InputErr == nil && prepared.Preview == nil && s.aiProvider != nil {
		body, err := s.aiProvider.Generate(ctx, *plan.Gateway)
		prepared.Gateway = prepareGatewayResult(plan.Gateway, body, err)
		prepared.TimedOut = err == context.DeadlineExceeded
	}
	if plan.Voice != nil {
		s.executeVoiceClone(ctx, plan.Voice, &prepared)
	}
	if plan.Speech != nil {
		prepared.executeSpeech(ctx, plan)
	}
	prepared.TimedOut = prepared.TimedOut || ctx.Err() == context.DeadlineExceeded
	return prepared
}

func (s *Service) attemptCost(plan *generationPlan, result preparedGeneration) ai.AttemptCost {
	if plan == nil {
		return ai.AttemptCost{}
	}
	if plan.Voice != nil {
		if result.Cloned != nil {
			return ai.ProviderCost(result.Cloned.CostMicros, plan.EstimatedCost)
		}
		if result.contactedProvider() {
			return ai.AttemptCost{Source: ai.CostFallback}
		}
		return ai.AttemptCost{Source: ai.CostLocal}
	}
	if track := result.Speech; track != nil {
		if track.Mode == "provider" || track.CostMicros != nil {
			return ai.ProviderCost(track.CostMicros, plan.EstimatedCost)
		}
		if track.Mode == "local-fallback" {
			return ai.AttemptCost{Source: ai.CostFallback}
		}
	}
	if response := result.Gateway; response != nil {
		// 调用方取消不参与熔断，但上游已回传的费用仍须保留。
		if response.Err == nil || response.CostMicros != nil {
			return ai.ProviderCost(response.CostMicros, plan.EstimatedCost)
		}
		if result.contactedProvider() {
			return ai.AttemptCost{Source: ai.CostFallback}
		}
	}
	return ai.AttemptCost{Source: ai.CostLocal}
}

func (s *Service) captureCreativeGenerationSourceLocked(ownerID string, input ai.CreateJobInput) (string, error) {
	pageJob := input.Capability == ai.CapPageImage || input.Capability == ai.CapTTS
	if pageJob && input.ExpectedRevision != nil && (input.WorkID == "" || stringParameter(input.Parameters, "pageId", "") == "") {
		return "", apperr.BadRequest("核对页面版本时需要指定作品和页面")
	}
	if ai.UsesImageCanvas(input.Tool) || pageJob && input.ExpectedRevision != nil {
		parameters := copyMap(input.Parameters)
		parameters["tool"] = input.Tool
		job := ai.Job{OwnerID: ownerID, WorkID: input.WorkID, Capability: input.Capability, Input: map[string]any{"parameters": parameters}}
		return s.generationSourceStampLocked(job, parameters)
	}
	work := s.works[input.WorkID]
	if work == nil || input.Capability != ai.CapCard && input.Capability != ai.CapVideo {
		return "", nil
	}
	if input.Capability == ai.CapCard && work.Type == content.WorkTypeCard {
		card := s.cardsByID[stringParameter(input.Parameters, "cardId", "")]
		set := s.cardSets[work.ID]
		if set == nil || card == nil || card.SetID != set.ID || set.OwnerID != ownerID || card.OwnerID != ownerID {
			return "", apperr.NotFound("卡牌或套组不存在")
		}
	} else if input.Capability == ai.CapVideo && work.Type == content.WorkTypeVideo {
		switch strings.ToLower(stringParameter(input.Parameters, "stage", "")) {
		case "script", "storyboard", "shot", "cover":
		default:
			return "", nil
		}
	} else {
		return "", nil
	}
	// 来源独立于客户端参数和原请求摘要，只从创建时的当前创作资料捕获。
	return s.generationSourceStampLocked(ai.Job{OwnerID: ownerID, WorkID: work.ID, Capability: input.Capability}, input.Parameters)
}

// 仅比较本次会覆盖的内容，其他页面或卡牌的并行生成不构成冲突。
func (s *Service) generationSourceStampLocked(job ai.Job, parameters map[string]any) (string, error) {
	user, err := s.currentUserLocked(job.OwnerID)
	if err != nil {
		return "", err
	}
	source := map[string]any{"user": []any{user.ID, user.Status, user.Role, user.OrganizationID, user.Minor, user.KidMode}}
	work := (*content.Work)(nil)
	if job.WorkID != "" {
		var workErr *apperr.Error
		work, workErr = s.currentWorkLocked(job.OwnerID, job.WorkID)
		if workErr != nil {
			return "", workErr
		}
		if _, frozen := s.videoExportSources[job.ID]; job.Capability == ai.CapExport && frozen {
			// 已排队的成片使用冻结项目，后续编辑草稿比例、风格不改变当前任务。
			source["work"] = []any{work.ID, work.OwnerID, work.Type}
		} else {
			source["work"] = []any{work.ID, work.OwnerID, work.Type, work.Style, work.Ratio}
		}
	}
	switch job.Capability {
	case ai.CapStory, ai.CapStoryboard:
		source["book"] = s.books[job.WorkID]
	case ai.CapPageImage, ai.CapImage, ai.CapImageEdit:
		if job.Capability == ai.CapImageEdit {
			assets, editErr := s.editAssetsLocked(job.OwnerID, jobToolKey(&job), parameters)
			if editErr != nil {
				return "", editErr
			}
			if assets != nil {
				source["image"] = assets.Reference.Hash
				source["localPreview"] = s.localImagePreview()
				if assets.Mask != nil {
					source["mask"] = assets.Mask.Hash
				}
			}
		}
		if job.Capability == ai.CapPageImage || stringParameter(parameters, "target", "") == "page" {
			page := generationPage(s.documents[job.WorkID], stringParameter(parameters, "pageId", ""))
			if page == nil {
				return "", apperr.NotFound("生成目标书页不存在")
			}
			source["page"] = []any{page.ID, page.Background, page.Ratio, page.Kind, page.Narration}
			if book := s.books[job.WorkID]; book != nil {
				source["characters"] = book.Characters
			}
		}
	case ai.CapCharacter:
		if job.WorkID == "" {
			source["character"] = s.characters[stringParameter(parameters, "characterId", "")]
		} else if book := s.books[job.WorkID]; book != nil {
			for _, character := range book.Characters {
				if character.ID == stringParameter(parameters, "characterId", "") {
					source["character"] = character
					break
				}
			}
		}
	case ai.CapCard:
		source["card"] = s.cardsByID[stringParameter(parameters, "cardId", "")]
		if set := s.cardSets[job.WorkID]; set != nil {
			source["theme"] = s.cardThemes[set.ThemeID]
			source["set"] = []any{set.ID, set.OwnerID, set.ThemeID, set.Mode}
		}
	case ai.CapVideo:
		if project := s.videos[job.WorkID]; project != nil && work != nil && work.Type == content.WorkTypeVideo {
			source["video"] = []any{project.Style, project.Ratio, project.AgreementVersion, project.AgreementAcceptedAt}
			switch strings.ToLower(stringParameter(parameters, "stage", "")) {
			case "shot":
				for _, shot := range project.Shots {
					if shot.ID == stringParameter(parameters, "shotId", "") {
						source["shot"] = shot
						break
					}
				}
			case "cover":
				source["cover"] = []any{project.CoverURL, project.CoverTitle, work.CoverURL}
			case "script", "storyboard":
				source["project"] = project
			}
		}
	case ai.CapTTS:
		if jobToolKey(&job) == "voice-clone" {
			voice, err := s.pendingVoiceLocked(job)
			if err != nil {
				return "", err
			}
			source["voiceConsent"] = []any{voice.ID, voice.SampleID, voice.SampleHash, voice.AgreementVersion, voice.GuardianConsentID}
			break
		}
		if pageID := stringParameter(parameters, "pageId", ""); job.WorkID != "" && pageID != "" {
			page := generationPage(s.documents[job.WorkID], pageID)
			if page == nil {
				return "", apperr.NotFound("旁白目标书页不存在")
			}
			source["audio"] = []any{page.ID, page.Narration, page.AudioURL, page.AudioVoiceID}
		}
		choice := stringParameter(parameters, "voice", "star-gentle")
		voice, err := s.speechVoiceLocked(job.OwnerID, choice)
		if err != nil {
			return "", err
		}
		source["voice"] = []string{choice, voice}
	}
	body, encodeErr := json.Marshal(source)
	if encodeErr != nil {
		return "", apperr.Internal("无法核对生成内容版本")
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]), nil
}

func generationPage(document *editor.Document, pageID string) *editor.Page {
	if document == nil {
		return nil
	}
	for index := range document.Pages {
		if pageID == "" || document.Pages[index].ID == pageID {
			return &document.Pages[index]
		}
	}
	return nil
}
