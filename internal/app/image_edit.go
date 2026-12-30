package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type editPreview struct {
	Reference media.Asset
	Pictures  [][]byte
}

type editAssets struct {
	Reference media.Asset
	Mask      *media.Asset
}

func (s *Service) localImagePreview() bool {
	return strings.TrimSpace(s.cfg.AIGatewayURL) == "" && s.cfg.Environment != "production"
}

func (s *Service) editAssetsLocked(ownerID, tool string, parameters map[string]any) (*editAssets, error) {
	if !ai.UsesImageCanvas(tool) {
		return nil, nil
	}
	if !s.localImagePreview() && strings.TrimSpace(s.cfg.AIGatewayURL) == "" {
		return nil, apperr.ServiceUnavailable("图像处理通道暂未配置")
	}
	image, err := s.editImageLocked(ownerID, stringParameter(parameters, "referenceUrl", ""))
	if err != nil {
		return nil, err
	}
	assets := &editAssets{Reference: *image}
	if tool != "doodle" {
		mask, err := s.editImageLocked(ownerID, stringParameter(parameters, "maskUrl", ""))
		if err != nil {
			return nil, apperr.BadRequest("请为当前图片重新标记选区")
		}
		if mask.ID == image.ID || mask.MimeType != "image/png" || mask.Width != image.Width || mask.Height != image.Height {
			return nil, apperr.BadRequest("选区须为与原图同尺寸的独立 PNG 图片")
		}
		copy := *mask
		assets.Mask = &copy
	}
	if _, supplied := parameters["count"]; supplied {
		switch floatParameter(parameters, "count", 0) {
		case 1, 2, 4:
		default:
			return nil, apperr.BadRequest("请选择生成 1、2 或 4 张图片")
		}
	}
	return assets, nil
}

// 只从当前作者的素材记录取存储键。任务参数中的 URL 仅用于核对引用。
func (s *Service) editImageLocked(ownerID, raw string) (*media.Asset, error) {
	uri, err := url.Parse(raw)
	if err != nil || !strings.HasSuffix(uri.Path, "/content") {
		return nil, apperr.BadRequest("请先导入原图或绘制线稿")
	}
	asset := s.assets[path.Base(path.Dir(uri.Path))]
	if asset == nil || asset.OwnerID != ownerID || asset.Kind != media.KindImage ||
		(asset.MimeType != "image/png" && asset.MimeType != "image/jpeg" && asset.MimeType != "image/webp") ||
		(asset.Status != "ready" && asset.Status != "pending") || !media.ReferencesURL(raw, asset.URL) {
		return nil, apperr.NotFound("图片不存在或不可使用，请重新导入")
	}
	if asset.Width < 1 || asset.Height < 1 || asset.Width > 4096 || asset.Height > 4096 ||
		asset.Width*asset.Height > 4194304 || asset.Size < 1 || asset.Size > 10<<20 {
		return nil, apperr.BadRequest("请使用 10 MB 以内、总像素不超过 4194304 的有效图片")
	}
	return asset, nil
}

func (s *Service) readGenerationAsset(ctx context.Context, asset media.Asset) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var body []byte
	var err error
	if key, remote := strings.CutPrefix(asset.StorageKey, "object:"); remote {
		query := url.Values{"key": []string{key}}
		body, err = s.requestObjectStorage(ctx, http.MethodGet, "/v1/objects?"+query.Encode(), nil)
	} else {
		body, err = s.readUploadFile(asset.StorageKey, asset.Size)
	}
	if err != nil || !mediaBytesMatch(asset, body) {
		return nil, apperr.ServiceUnavailable("素材读取或完整性检查失败，请重新上传")
	}
	return body, nil
}

func (s *Service) prepareImageEdit(ctx context.Context, assets *editAssets, request *ai.GenerateRequest) ([][]byte, error) {
	parameters := request.Parameters
	input := ai.ImageEditInput{
		Tool: stringParameter(parameters, "tool", ""), Prompt: request.Prompt,
		Style: stringParameter(parameters, "style", ""), Count: intParameter(parameters, "count", 1),
	}
	var err error
	input.Reference, err = s.readGenerationAsset(ctx, assets.Reference)
	if err != nil {
		return nil, err
	}
	if assets.Mask != nil {
		input.Mask, err = s.readGenerationAsset(ctx, *assets.Mask)
		if err != nil {
			return nil, err
		}
	}
	local := s.localImagePreview()
	pictures, err := ai.PrepareImageEdit(ctx, input, local)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, apperr.BadRequest(err.Error())
	}
	if err := s.checkWorkerDispatch(ctx); err != nil {
		return nil, err
	}
	if !local {
		// 原始字节只写入本次网关请求。用户历史、队列和账本保留素材引用。
		parameters["referenceBase64"] = input.Reference
		parameters["referenceMimeType"] = assets.Reference.MimeType
		if assets.Mask != nil {
			parameters["maskBase64"] = input.Mask
			parameters["maskMimeType"] = assets.Mask.MimeType
		}
	}
	return pictures, nil
}

func (s *Service) storeEditedImagesLocked(ownerID string, reference *media.Asset, pictures [][]byte) ([]string, error) {
	user := s.users[ownerID]
	files := make([]*media.Asset, 0, len(pictures))
	for _, body := range pictures {
		id := idgen.New("ast")
		dir := filepath.Join("users", ownerID)
		if user.OrganizationID != "" {
			dir = filepath.Join("organizations", user.OrganizationID, ownerID)
		}
		name := filepath.Join(s.cfg.UploadDir, dir, "image-edits", id+".png")
		uri := s.absoluteURL("/api/public/v1/assets/" + id + "/content")
		if err := s.writeLocalGeneratedFile(ownerID, id, "asset", name, uri, body); err != nil {
			if _, managed := s.stateStore.(media.GeneratedFileRepository); !managed {
				for _, written := range files {
					_ = s.removeUploadFile(written.StorageKey)
				}
			}
			return nil, apperr.ServiceUnavailable("编辑图像暂时无法保存")
		}
		hash := sha256.Sum256(body)
		files = append(files, &media.Asset{
			ID: id, OwnerID: ownerID, OwnerName: user.Nickname, OrganizationID: user.OrganizationID,
			URL: uri, StorageKey: name, Name: "画布预览.png", MimeType: "image/png", Kind: media.KindImage,
			Width: reference.Width, Height: reference.Height, Size: int64(len(body)), Hash: hex.EncodeToString(hash[:]),
			Status: "pending", CreatedAt: time.Now().UTC(),
		})
	}
	urls := make([]string, 0, len(files))
	for _, asset := range files {
		s.registerPendingAssetLocked(asset, "low", "")
		urls = append(urls, asset.URL)
	}
	return urls, nil
}
