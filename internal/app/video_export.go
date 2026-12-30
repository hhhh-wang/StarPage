package app

import (
	"context"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/renderer"
	"github.com/hhhh-wang/starpage/internal/video"
)

type videoExportPlan struct {
	Source           video.ExportSource
	Request          editor.RenderRequest
	Scenes           []video.Scene
	Renderer         editor.DocumentRenderer
	Images           map[string]exportResource
	Narration, Music *exportResource
}

func (s *Service) captureVideoExportLocked(owner string, input ai.CreateJobInput) (*video.ExportSource, error) {
	project, err := s.videoProjectLocked(owner, input.WorkID)
	if err != nil {
		return nil, err
	}
	if !s.videoRenderingEnabledLocked(owner) {
		return nil, apperr.Forbidden("当前未开放服务端视频合成")
	}
	if err := videoAgreementError(project); err != nil {
		return nil, err
	}
	params := input.Parameters
	expected, parseErr := time.Parse(time.RFC3339Nano, stringParameter(params, "expectedUpdatedAt", ""))
	if parseErr != nil {
		return nil, apperr.BadRequest("请先保存视频并提交完整项目版本")
	}
	if err := checkCreativeMemoryVersion(&expected, project.UpdatedAt); err != nil {
		return nil, err
	}
	if boolParameter(params, "bleed", false) || boolParameter(params, "includeAudio", false) {
		return nil, apperr.BadRequest("视频合成请直接选择旁白和配乐素材")
	}
	shortSide := 1080
	switch strings.ToLower(stringParameter(params, "resolution", "1080p")) {
	case "720p":
		shortSide = 720
	case "1080p":
	default:
		return nil, apperr.BadRequest("视频仅支持 720p 或 1080p")
	}
	width, height := project.ExportDimensions(shortSide)
	now := time.Now().UTC()
	free, quotaErr := s.checkVideoQuotaLocked(owner, "", now)
	if quotaErr != nil {
		return nil, quotaErr
	}
	source := &video.ExportSource{
		SchemaVersion: 1, Title: s.works[input.WorkID].Title, Project: copyValue(*project),
		Width: width, Height: height, FreeQuota: free,
		Watermark: free || boolParameter(params, "watermark", false), CapturedAt: now,
	}
	if _, _, err := source.Storyboard(); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	var audioErr error
	source.Narration, audioErr = s.captureVideoAudioLocked(owner, stringParameter(params, "narrationAssetId", ""))
	if audioErr != nil {
		return nil, audioErr
	}
	source.Music, audioErr = s.captureVideoAudioLocked(owner, stringParameter(params, "musicAssetId", ""))
	if audioErr != nil {
		return nil, audioErr
	}
	return source, nil
}

func (s *Service) captureVideoAudioLocked(owner, id string) (*video.AudioSource, error) {
	if id == "" {
		return nil, nil
	}
	asset := s.assets[id]
	if !availableVideoAudio(asset, owner) {
		return nil, apperr.BadRequest("请选择本人已通过审核的音频素材")
	}
	return &video.AudioSource{AssetID: asset.ID, Hash: asset.Hash}, nil
}

func availableVideoAudio(asset *media.Asset, owner string) bool {
	return asset != nil && asset.OwnerID == owner && asset.Kind == media.KindAudio && asset.Status == "ready" &&
		asset.StorageKey != "" && asset.Hash != "" && asset.Size > 0 && asset.Size <= 16<<20
}

func (s *Service) videoAudioResourceLocked(owner string, track *video.AudioSource) (*exportResource, error) {
	if track == nil {
		return nil, nil
	}
	asset := s.assets[track.AssetID]
	if !availableVideoAudio(asset, owner) || asset.Hash != track.Hash {
		return nil, apperr.Conflict("视频音轨已变更或不可用，请重新选择")
	}
	return &exportResource{StorageKey: asset.StorageKey, Hash: asset.Hash, Size: asset.Size, MimeType: asset.MimeType}, nil
}

// 入队后仍可继续编辑草稿。执行和结算均校验冻结项目的所属关系、素材可用性及当前权益。
func (s *Service) validateVideoExportLocked(job ai.Job, source video.ExportSource) error {
	if source.SchemaVersion != 1 || source.JobID != job.ID || source.Project.OwnerID != job.OwnerID || source.Project.WorkID != job.WorkID {
		return apperr.Conflict("视频来源与任务不匹配")
	}
	project, workErr := s.videoProjectLocked(job.OwnerID, job.WorkID)
	if workErr != nil {
		return workErr
	}
	if project.OwnerID != job.OwnerID || project.WorkID != job.WorkID {
		return apperr.Conflict("视频项目归属已经变更")
	}
	if !s.videoRenderingEnabledLocked(job.OwnerID) || videoAgreementError(project) != nil || source.Project.AgreementVersion != project.AgreementVersion {
		return apperr.Forbidden("视频导出权限或服务协议已变化，请重新确认")
	}
	free, err := s.checkVideoQuotaLocked(job.OwnerID, job.ID, time.Now().UTC())
	if err != nil {
		return err
	}
	if free && (!source.FreeQuota || !source.Watermark) {
		return apperr.Forbidden("视频合成期间会员权益已变化，请重新确认")
	}
	return nil
}

func (s *Service) prepareVideoExportLocked(job ai.Job, source video.ExportSource) (*videoExportPlan, error) {
	if err := s.validateVideoExportLocked(job, source); err != nil {
		return nil, err
	}
	document, scenes, err := source.Storyboard()
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	options := editor.RenderOptions{Format: "png", Resolution: "2k"}
	if source.Watermark {
		options.WatermarkText = "星页 · AI 创作"
	}
	plan := &videoExportPlan{
		Source: source, Scenes: scenes, Renderer: s.documentRenderer,
		Request: editor.RenderRequest{JobID: job.ID, RequestID: job.RequestID, Document: document, Options: options},
		Images:  make(map[string]exportResource),
	}
	for _, page := range document.Pages {
		if _, ok := plan.Images[page.Background]; ok || strings.HasPrefix(page.Background, "data:image/") {
			continue
		}
		image, err := s.exportResourceLocked(job.OwnerID, page.Background)
		if err != nil {
			return nil, err
		}
		if image.AssetStatus != "" && image.AssetStatus != "ready" {
			return nil, apperr.Forbidden("视频画面尚未通过素材审核")
		}
		plan.Images[page.Background] = image
	}
	plan.Narration, err = s.videoAudioResourceLocked(job.OwnerID, source.Narration)
	if err != nil {
		return nil, err
	}
	plan.Music, err = s.videoAudioResourceLocked(job.OwnerID, source.Music)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Service) executeVideoExport(ctx context.Context, plan *videoExportPlan) *preparedExport {
	source := plan.Source
	result := &preparedExport{Name: safeFilename(source.Title) + ".mp4", MimeType: "video/mp4", CapturedAt: source.CapturedAt}
	result.SourceHash, result.Err = exportSourceHash(source)
	if result.Err != nil {
		return result
	}
	result.Body, result.Err = s.renderVideo(ctx, plan)
	return result
}

func (s *Service) renderVideo(ctx context.Context, plan *videoExportPlan) ([]byte, error) {
	if plan.Renderer == nil {
		return nil, apperr.ServiceUnavailable("视频画面渲染器尚未配置")
	}
	request := plan.Request
	resources, used, err := s.readExportImages(ctx, plan.Images)
	if err != nil {
		return nil, err
	}
	request.Resources = resources
	movie := renderer.VideoRequest{Width: plan.Source.Width, Height: plan.Source.Height, Scenes: plan.Scenes}
	if plan.Source.Project.CoverURL != "" {
		movie.NarrationDelay = time.Duration(video.CoverSeconds * float64(time.Second))
	}
	readTrack := func(track *exportResource) (*renderer.AudioTrack, error) {
		if track == nil {
			return nil, nil
		}
		body, mime, err := s.readExportResource(ctx, *track)
		if err != nil {
			return nil, err
		}
		used += len(body)
		if used > 64<<20 {
			return nil, apperr.BadRequest("视频画面和音轨总量超过 64 MB")
		}
		return &renderer.AudioTrack{Body: body, MimeType: mime}, nil
	}
	movie.Narration, err = readTrack(plan.Narration)
	if err != nil {
		return nil, err
	}
	movie.Music, err = readTrack(plan.Music)
	if err != nil {
		return nil, err
	}
	rendered, err := plan.Renderer.RenderDocument(ctx, request)
	if err != nil {
		return nil, err
	}
	if err := renderer.ValidateResult(request, rendered); err != nil {
		return nil, apperr.ServiceUnavailable("视频画面的数量、顺序或尺寸无效")
	}
	movie.Pages = rendered.Pages
	return renderer.RenderVideo(ctx, s.cfg.FFmpegPath, movie)
}

func (s *Service) applyVideoExportLocked(job ai.Job, plan *videoExportPlan, result *preparedExport) (map[string]any, error) {
	if err := result.validate(); err != nil {
		return nil, err
	}
	source, ok := s.videoExportSources[job.ID]
	if !ok || !source.CapturedAt.Equal(result.CapturedAt) {
		return nil, apperr.Conflict("视频导出来源已经变更")
	}
	hash, err := exportSourceHash(source)
	if err != nil {
		return nil, err
	}
	if hash != result.SourceHash {
		return nil, apperr.Conflict("视频导出来源已经变更")
	}
	if err := s.validateVideoExportLocked(job, source); err != nil {
		return nil, err
	}
	// 只复核已渲染的资源，避免结算期间重新排版、复制整批画面。
	for url, planned := range plan.Images {
		current, err := s.lookupExportResourceLocked(job.OwnerID, url)
		if err != nil {
			return nil, err
		}
		if current.AssetStatus != planned.AssetStatus || current.StorageKey != planned.StorageKey ||
			current.Hash != planned.Hash || current.Size != planned.Size || current.MimeType != planned.MimeType {
			return nil, apperr.Conflict("视频画面已变更或不可用，请重新选择")
		}
	}
	for _, track := range []*video.AudioSource{source.Narration, source.Music} {
		if _, err := s.videoAudioResourceLocked(job.OwnerID, track); err != nil {
			return nil, err
		}
	}
	artifact := s.storeExportArtifactLocked(job, result)
	if source.FreeQuota {
		s.recordVideoQuotaLocked(job.OwnerID, artifact.CreatedAt)
	}
	return map[string]any{
		"artifact": artifact, "workType": "video", "format": "mp4",
		"width": source.Width, "height": source.Height, "watermark": source.Watermark,
		"narration": source.Narration != nil, "music": source.Music != nil, "shotCount": len(source.Project.Shots),
		"sourceUpdatedAt": source.Project.UpdatedAt, "sourceCapturedAt": source.CapturedAt, "sourceHash": result.SourceHash,
	}, nil
}
