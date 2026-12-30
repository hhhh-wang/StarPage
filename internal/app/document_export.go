package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/renderer"
	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type documentExportPlan struct {
	Source     editor.ExportSource
	Resources  map[string]exportResource
	Renderer   editor.DocumentRenderer
	RequestID  string
	Audio      []plannedExportAudio
	AudioProbe media.AudioProbe
}

type plannedExportAudio struct {
	PageID   string
	ID       string
	Resource exportResource
}

type exportResource struct {
	Body        []byte
	StorageKey  string
	AssetStatus string
	MimeType    string
	Hash        string
	Size        int64
	Remote      string
}

type preparedExport struct {
	Body       []byte
	Name       string
	MimeType   string
	PageCount  int
	Revision   int64
	CapturedAt time.Time
	SourceHash string
	Err        error
}

func (s *Service) documentForExportLocked(ownerID, workID string, parameters map[string]any) (*editor.Document, error) {
	work, err := s.currentWorkLocked(ownerID, workID)
	if err != nil {
		return nil, err
	}
	if work.Type != content.WorkTypeBook || s.documents[workID] == nil {
		return nil, apperr.BadRequest("当前入口导出星页文档，请使用对应视频或卡牌导出入口")
	}
	if err := s.validateExportEntitlementLocked(ownerID, parameters); err != nil {
		return nil, apperr.Forbidden(err.Error())
	}
	document := s.documents[workID]
	if document.SchemaVersion != editor.DocumentSchemaVersion || len(document.Pages) == 0 {
		return nil, apperr.BadRequest("没有可导出的完整文档")
	}
	return document, nil
}

func (s *Service) captureExportSourceLocked(ownerID, workID string, parameters map[string]any) (*editor.ExportSource, error) {
	source, err := s.documentForExportLocked(ownerID, workID, parameters)
	if err != nil {
		return nil, err
	}
	options := editor.RenderOptions{Format: strings.ToLower(stringParameter(parameters, "format", "pdf")), Resolution: strings.ToLower(stringParameter(parameters, "resolution", "1080p")),
		Bleed: boolParameter(parameters, "bleed", false), IncludeAudio: boolParameter(parameters, "includeAudio", false)}
	if err := editor.ValidateRenderOptions(options); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	_, plan := s.activeSubscriptionLocked(ownerID)
	level := 0
	if plan != nil {
		level = plan.Level
	}
	if level < 2 || boolParameter(parameters, "watermark", false) {
		options.WatermarkText = "星页 · AI 创作"
		if level >= 2 && s.users[ownerID] != nil && s.users[ownerID].ExportWatermark != "" {
			options.WatermarkText = s.users[ownerID].ExportWatermark
		}
	}
	brand := s.exportBrandLocked(ownerID)
	options.BrandName = brand.Name
	options.BrandColor = fmt.Sprintf("#%02x%02x%02x", brand.Color.R, brand.Color.G, brand.Color.B)
	encoded, encodeErr := json.Marshal(source)
	if encodeErr != nil {
		return nil, apperr.BadRequest("文档包含无法导出的内容")
	}
	var document editor.Document
	if json.Unmarshal(encoded, &document) != nil {
		return nil, apperr.BadRequest("文档内容无法读取")
	}
	return &editor.ExportSource{SchemaVersion: 1, OwnerID: ownerID, WorkID: workID, Title: s.works[workID].Title, Document: document, Options: options, CapturedAt: time.Now().UTC()}, nil
}

func (s *Service) prepareDocumentExportLocked(job ai.Job) (*documentExportPlan, error) {
	source, exists := s.exportSources[job.ID]
	if !exists {
		parameters, _ := job.Input["parameters"].(map[string]any)
		captured, err := s.captureExportSourceLocked(job.OwnerID, job.WorkID, parameters)
		if err != nil {
			return nil, err
		}
		captured.JobID = job.ID
		if s.exportSources == nil {
			s.exportSources = map[string]editor.ExportSource{}
		}
		source = *captured
		s.exportSources[job.ID] = source
		s.markDirtyLocked()
	}
	if source.SchemaVersion != 1 || source.OwnerID != job.OwnerID || source.WorkID != job.WorkID || source.JobID != job.ID {
		return nil, apperr.Conflict("导出原文档与任务不匹配")
	}
	result := &documentExportPlan{Source: source, Resources: map[string]exportResource{}, Renderer: s.documentRenderer, RequestID: job.RequestID, AudioProbe: s.audioProbe}
	for _, page := range source.Document.Pages {
		urls := []string{page.Background}
		for _, object := range page.Objects {
			if object.Visible && object.Type == "image" {
				value, _ := object.Props["src"].(string)
				urls = append(urls, value)
			}
		}
		for _, source := range urls {
			if source == "" || strings.HasPrefix(source, "data:image/") {
				continue
			}
			if _, exists := result.Resources[source]; exists {
				continue
			}
			resource, err := s.exportResourceLocked(job.OwnerID, source)
			if err != nil {
				return nil, err
			}
			result.Resources[source] = resource
		}
		if source.Options.IncludeAudio && page.AudioURL != "" {
			resource, err := s.exportResourceLocked(job.OwnerID, page.AudioURL)
			if err != nil {
				return nil, err
			}
			result.Audio = append(result.Audio, plannedExportAudio{PageID: page.ID, ID: page.AudioURL, Resource: resource})
		}
	}
	if source.Options.IncludeAudio && source.Document.MusicID != "" {
		music, exists := s.music[source.Document.MusicID]
		if !exists || !music.Enabled || music.PreviewURL == "" {
			return nil, apperr.BadRequest("原背景音乐尚不可读取")
		}
		resource, err := s.exportResourceLocked(job.OwnerID, music.PreviewURL)
		if err != nil {
			return nil, err
		}
		result.Audio = append(result.Audio, plannedExportAudio{ID: music.PreviewURL, Resource: resource})
	}
	return result, nil
}

func (s *Service) exportResourceLocked(ownerID, source string) (exportResource, error) {
	resource, err := s.lookupExportResourceLocked(ownerID, source)
	resource.Body = bytes.Clone(resource.Body)
	return resource, err
}

// 返回的文件内容借用当前状态，只能在锁内读取。异步渲染计划通过 exportResourceLocked 保存副本。
func (s *Service) lookupExportResourceLocked(ownerID, source string) (exportResource, error) {
	for _, asset := range s.assets {
		if media.ReferencesURL(source, asset.URL) {
			if asset.OwnerID != ownerID || asset.Status == "rejected" || asset.Status == "deleted" {
				return exportResource{}, apperr.Forbidden("导出包含无权读取或审核未通过的素材")
			}
			return exportResource{StorageKey: asset.StorageKey, AssetStatus: asset.Status, MimeType: asset.MimeType, Hash: asset.Hash, Size: asset.Size}, nil
		}
	}
	for id, artwork := range s.artworks {
		if media.ReferencesURL(source, s.generatedURL(id)) {
			if artwork.OwnerID != "" && artwork.OwnerID != ownerID && !s.mediaPubliclyReferencedLocked(media.ResourceArtwork, id) {
				return exportResource{}, apperr.Forbidden("导出包含无权使用的私有画面")
			}
			return exportResource{Body: artwork.Body, MimeType: artwork.MimeType, Hash: artwork.Hash, Size: int64(len(artwork.Body))}, nil
		}
	}
	for _, artifact := range s.artifacts {
		if media.ReferencesURL(source, artifact.URL) {
			if artifact.OwnerID != ownerID || artifact.Status != "ready" || !artifact.ExpiresAt.After(time.Now().UTC()) {
				return exportResource{}, apperr.Forbidden("导出音频产物不可用或不属于当前作者")
			}
			return exportResource{Body: artifact.Body, MimeType: artifact.MimeType, Hash: artifact.Hash, Size: artifact.Size}, nil
		}
	}
	target, err := url.Parse(source)
	if err != nil || target.Host == "" || target.Scheme != "http" && target.Scheme != "https" || target.User != nil {
		return exportResource{}, apperr.BadRequest("导出图片地址无效或素材已删除")
	}
	if target.Hostname() == "localhost" || target.Hostname() == "127.0.0.1" || strings.HasPrefix(target.Path, "/api/") {
		return exportResource{}, apperr.Forbidden("导出只能读取已登记的内部素材")
	}
	return exportResource{Remote: source}, nil
}

func (s *Service) readExportImages(ctx context.Context, images map[string]exportResource) (map[string]string, int, error) {
	resources := make(map[string]string, len(images))
	used := 0
	for source, resource := range images {
		body, contentType, err := s.readExportResource(ctx, resource)
		if err != nil {
			return nil, 0, err
		}
		if !strings.HasPrefix(contentType, "image/") {
			return nil, 0, apperr.BadRequest("画布图片引用不是图片素材")
		}
		used += len(body)
		if used > 48<<20 {
			return nil, 0, apperr.BadRequest("导出素材总量超过允许大小")
		}
		resources[source] = "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(body)
	}
	return resources, used, nil
}

func (s *Service) executeDocumentExport(ctx context.Context, plan *documentExportPlan) *preparedExport {
	result := &preparedExport{Revision: plan.Source.Document.Revision, CapturedAt: plan.Source.CapturedAt}
	resources, used, err := s.readExportImages(ctx, plan.Resources)
	if err != nil {
		result.Err = err
		return result
	}
	request := editor.RenderRequest{Document: plan.Source.Document, Options: plan.Source.Options, Resources: resources, JobID: plan.Source.JobID, RequestID: plan.RequestID}
	audio := []exportAudio{}
	for _, track := range plan.Audio {
		body, contentType, err := s.readExportResource(ctx, track.Resource)
		if err != nil {
			result.Err = err
			return result
		}
		used += len(body)
		if used > 64<<20 {
			result.Err = apperr.BadRequest("导出素材及音轨总量超过上限")
			return result
		}
		if plan.AudioProbe == nil {
			result.Err = apperr.ServiceUnavailable("导出音轨验证器尚未配置")
			return result
		}
		duration, err := plan.AudioProbe.Duration(ctx, body, contentType)
		if err != nil {
			result.Err = err
			return result
		}
		audio = append(audio, exportAudio{PageID: track.PageID, ID: track.ID, Body: body, MimeType: contentType, Duration: duration})
	}
	if plan.Renderer == nil {
		result.Err = apperr.ServiceUnavailable("正式文档渲染器尚未配置")
		return result
	}
	rendered, err := plan.Renderer.RenderDocument(ctx, request)
	if err != nil {
		result.Err = err
		return result
	}
	if err := renderer.ValidateResult(request, rendered); err != nil {
		result.Err = apperr.ServiceUnavailable("正式渲染产物的页数、顺序或尺寸无效")
		return result
	}
	pages := make([]renderedPage, 0, len(rendered.Pages))
	for _, page := range rendered.Pages {
		decoded, err := png.Decode(bytes.NewReader(page.PNG))
		if err != nil {
			result.Err = apperr.ServiceUnavailable("导出页面产物无法读取")
			return result
		}
		pages = append(pages, renderedPage{Image: decoded, Width: page.Width, Height: page.Height})
	}
	result.PageCount = len(pages)
	base := safeFilename(plan.Source.Title)
	switch plan.Source.Options.Format {
	case "pdf":
		result.Body, result.Name, result.MimeType = rendered.PDF, base+".pdf", "application/pdf"
	case "saddle":
		result.Body, result.Name, result.MimeType = rendered.PDF, base+"-骑马钉.pdf", "application/pdf"
	case "png":
		result.Body, err = buildPNGArchive(plan.Source.Title, pages)
		result.Name, result.MimeType = base+"-PNG.zip", "application/zip"
	case "ppt":
		result.Body, err = buildPPTX(plan.Source.Title, pages)
		result.Name, result.MimeType = base+".pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case "capcut":
		result.Body, err = buildCapCutDraft(plan.Source.Title, &plan.Source.Document, pages, audio)
		result.Name, result.MimeType = base+"-剪映草稿.zip", "application/zip"
	default:
		err = apperr.BadRequest("不支持的正式导出格式")
	}
	if err != nil {
		result.Err = err
		return result
	}
	result.SourceHash, result.Err = exportSourceHash(plan.Source)
	return result
}

func exportSourceHash(source any) (string, error) {
	encoded, err := json.Marshal(source)
	if err != nil {
		return "", apperr.Internal("导出来源摘要无法计算")
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func (result *preparedExport) validate() error {
	if result == nil {
		return apperr.Internal("导出没有返回渲染结果")
	}
	if result.Err != nil {
		return result.Err
	}
	if len(result.Body) == 0 || len(result.Body) > 128<<20 {
		return apperr.ServiceUnavailable("导出产物为空或超过大小限制")
	}
	return nil
}

func (s *Service) applyDocumentExportLocked(job ai.Job, result *preparedExport) (map[string]any, error) {
	if err := result.validate(); err != nil {
		return nil, err
	}
	source, exists := s.exportSources[job.ID]
	if !exists || source.Document.Revision != result.Revision {
		return nil, apperr.Conflict("导出原文档版本不一致")
	}
	if _, err := s.currentWorkLocked(job.OwnerID, job.WorkID); err != nil {
		return nil, err
	}
	parameters, _ := job.Input["parameters"].(map[string]any)
	if err := s.validateExportEntitlementLocked(job.OwnerID, parameters); err != nil {
		return nil, apperr.Forbidden("导出期间会员权益发生变化，请重新确认")
	}
	artifact := s.storeExportArtifactLocked(job, result)
	return map[string]any{"artifact": artifact, "format": source.Options.Format, "pageCount": result.PageCount, "sourceRevision": result.Revision, "sourceCapturedAt": result.CapturedAt, "sourceHash": result.SourceHash}, nil
}

func (s *Service) storeExportArtifactLocked(job ai.Job, result *preparedExport) media.Artifact {
	id := idgen.New("art")
	now := time.Now().UTC()
	artifact := media.Artifact{ID: id, OwnerID: job.OwnerID, JobID: job.ID, Name: result.Name, MimeType: result.MimeType, Size: int64(len(result.Body)),
		URL: s.absoluteURL("/api/v1/artifacts/" + id + "/download"), Status: "ready", ExpiresAt: now.Add(7 * 24 * time.Hour), CreatedAt: now}
	s.artifacts[id] = &artifactRecord{Artifact: artifact, Body: append([]byte(nil), result.Body...)}
	return artifact
}

func (s *Service) readExportResource(ctx context.Context, resource exportResource) ([]byte, string, error) {
	body, contentType := resource.Body, resource.MimeType
	var err error
	if resource.StorageKey != "" {
		if object, found := strings.CutPrefix(resource.StorageKey, "object:"); found {
			body, err = s.requestObjectStorage(ctx, http.MethodGet, "/v1/objects?"+url.Values{"key": {object}}.Encode(), nil)
		} else {
			body, err = s.readUploadFile(resource.StorageKey, 16<<20)
		}
	} else if resource.Remote != "" {
		transport := upstream.NewClient(s.cfg.MediaUpstreamPrivateHosts, 15*time.Second)
		defer transport.CloseIdleConnections()
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, resource.Remote, nil)
		if requestErr != nil {
			return nil, "", apperr.BadRequest("导出图片地址无法读取")
		}
		response, requestErr := transport.Do(request)
		if requestErr != nil {
			return nil, "", apperr.ServiceUnavailable("导出图片暂时无法读取，请核对图片地址")
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, "", apperr.ServiceUnavailable("导出图片没有返回完整文件")
		}
		body, err = io.ReadAll(io.LimitReader(response.Body, (16<<20)+1))
		contentType = strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0])
	}
	if err != nil || len(body) == 0 || len(body) > 16<<20 {
		return nil, "", apperr.ServiceUnavailable("导出素材文件缺失或读取不完整")
	}
	if resource.Size > 0 && resource.Size != int64(len(body)) {
		return nil, "", apperr.ServiceUnavailable("导出素材大小与登记记录不符")
	}
	if resource.Hash != "" {
		digest := sha256.Sum256(body)
		if hex.EncodeToString(digest[:]) != resource.Hash {
			return nil, "", apperr.ServiceUnavailable("导出素材内容与登记记录不符")
		}
	}
	if !strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "audio/") {
		return nil, "", apperr.BadRequest("导出素材不是支持的图片或音频")
	}
	return body, contentType, nil
}

func (s *Service) readUploadFile(name string, maximum int64) ([]byte, error) {
	return (media.LocalFiles{Directory: s.cfg.UploadDir}).Read(name, maximum)
}
