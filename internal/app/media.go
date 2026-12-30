package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

var allowedUploadTypes = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"image/gif":       ".gif",
	"audio/mpeg":      ".mp3",
	"audio/wav":       ".wav",
	"audio/x-wav":     ".wav",
	"audio/mp4":       ".m4a",
	"application/pdf": ".pdf",
	"text/plain":      ".txt",
	"text/markdown":   ".md",
}

func (s *Service) UploadAsset(ownerID, filename, contentType string, data []byte) (*media.Asset, error) {
	if len(data) == 0 {
		return nil, apperr.BadRequest("上传文件为空")
	}
	maxBytes := int64(10 * 1024 * 1024)
	if s.settings != nil && s.settings.UploadMaxMB > 0 {
		maxBytes = int64(s.settings.UploadMaxMB) * 1024 * 1024
	}
	if int64(len(data)) > maxBytes {
		return nil, apperr.BadRequest(fmt.Sprintf("单个文件不能超过 %dMB", maxBytes/(1024*1024)))
	}
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	extension, allowed := allowedUploadTypes[contentType]
	if !allowed {
		return nil, apperr.BadRequest("不支持的文件类型")
	}
	kind := media.KindFile
	switch {
	case strings.HasPrefix(contentType, "image/"):
		kind = media.KindImage
	case strings.HasPrefix(contentType, "audio/"):
		kind = media.KindAudio
	case strings.HasPrefix(contentType, "video/"):
		kind = media.KindVideo
	}
	externalRisk, externalReason, moderationErr := s.moderateExternal(kind, "", filename, contentType, data)
	if moderationErr != nil {
		s.logger.Warn("external media moderation unavailable", "error", moderationErr, "mime_type", contentType)
	}
	if externalRisk == "blocked" {
		return nil, apperr.Forbidden("内容安全审核未通过：" + firstNonEmpty(externalReason, "文件已被安全策略拒绝"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(ownerID)
	if appErr != nil {
		return nil, appErr
	}
	if err := s.checkUserWriteAllowedLocked(ownerID); err != nil {
		return nil, err
	}
	if err := s.requireGuardianScopeLocked(user, "data_processing", "素材上传与数据处理"); err != nil {
		return nil, err
	}
	if protectedMinor(user) && !s.minorPolicyLocked(user).AllowUpload {
		return nil, apperr.Forbidden("学校当前未成年人策略不允许学生自行上传素材")
	}
	if protectedMinor(user) && moderationRiskRank(externalRisk) >= moderationRiskRank("high") {
		return nil, apperr.Forbidden("儿童安全审核未通过：" + firstNonEmpty(externalReason, "供应商检测到高风险素材"))
	}
	assetID := idgen.New("ast")
	storageParts := []string{"users", ownerID}
	if strings.TrimSpace(user.OrganizationID) != "" {
		storageParts = []string{"organizations", user.OrganizationID, ownerID}
	}
	relative := filepath.Join(append(storageParts, assetID+extension)...)
	fullPath := filepath.Join(s.cfg.UploadDir, relative)
	if err := s.writeLocalGeneratedFile(ownerID, assetID, "asset", fullPath, s.absoluteURL("/api/public/v1/assets/"+assetID+"/content"), data); err != nil {
		return nil, apperr.ServiceUnavailable("上传文件尚未完成保存，请稍后重试")
	}
	asset, createErr := s.createUploadedAssetLocked(user, assetID, filename, fullPath, contentType, data, externalRisk, externalReason)
	if createErr != nil {
		_ = os.Remove(fullPath)
		return nil, createErr
	}
	return asset, nil
}

func (s *Service) createUploadedAssetLocked(user *identity.User, assetID, filename, storageKey, contentType string, data []byte, externalRisk, externalReason string) (*media.Asset, error) {
	extension := allowedUploadTypes[contentType]
	kind := uploadMediaKind(contentType)
	name := strings.TrimSpace(filename)
	if name == "" {
		extensions, _ := mime.ExtensionsByType(contentType)
		ext := extension
		if len(extensions) > 0 {
			ext = extensions[0]
		}
		name = "上传素材" + ext
	}
	hash := sha256.Sum256(data)
	width, height, thumbPath := 0, 0, ""
	if kind == media.KindImage {
		width, height, thumbPath = s.writeImageThumbnailLocked(user.ID, assetID, contentType, data)
	}
	asset := &media.Asset{
		ID:             assetID,
		OwnerID:        user.ID,
		OwnerName:      user.Nickname,
		OrganizationID: user.OrganizationID,
		Name:           name,
		URL:            s.absoluteURL("/api/public/v1/assets/" + assetID + "/content"),
		MimeType:       contentType,
		Size:           int64(len(data)),
		Kind:           kind,
		Width:          width,
		Height:         height,
		Hash:           fmt.Sprintf("%x", hash[:]),
		Status:         "pending",
		StorageKey:     storageKey,
		CreatedAt:      time.Now().UTC(),
	}
	if thumbPath != "" {
		asset.ThumbURL = s.absoluteURL("/api/public/v1/assets/" + assetID + "/thumb")
	}
	s.registerPendingAssetLocked(asset, externalRisk, externalReason)
	result := copyValue(*asset)
	return &result, nil
}

func (s *Service) registerPendingAssetLocked(asset *media.Asset, externalRisk, externalReason string) {
	s.assets[asset.ID] = asset
	risk := "low"
	if asset.Kind == media.KindAudio || asset.Kind == media.KindVideo {
		risk = "medium"
	}
	if moderationRiskRank(externalRisk) > moderationRiskRank(risk) {
		risk = externalRisk
	}
	moderation := &admin.ModerationItem{
		ID:        idgen.New("mod"),
		AssetID:   asset.ID,
		OwnerID:   asset.OwnerID,
		OwnerName: asset.OwnerName,
		Kind:      asset.Kind,
		Name:      asset.Name,
		URL:       asset.URL,
		MimeType:  asset.MimeType,
		Size:      asset.Size,
		Risk:      risk,
		Reason:    externalReason,
		Status:    "pending",
		CreatedAt: time.Now().UTC(),
	}
	s.moderation[moderation.ID] = moderation
	s.markDirtyLocked()
}

// writeImageThumbnailLocked decodes the upload, records its pixel size and
// writes a max-512px JPEG thumbnail next to the original. Undecodable images
// are kept as-is so a corrupt file still surfaces through manual moderation.
func (s *Service) writeImageThumbnailLocked(ownerID, assetID, contentType string, data []byte) (int, int, string) {
	metadata, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || metadata.Width < 1 || metadata.Height < 1 || metadata.Width > (32<<20)/metadata.Height || contentType != "image/"+format {
		return 0, 0, ""
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, ""
	}
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return 0, 0, ""
	}
	targetWidth, targetHeight := width, height
	if width > 512 || height > 512 {
		scale := 512.0 / float64(maxInt(width, height))
		targetWidth = maxInt(1, int(float64(width)*scale))
		targetHeight = maxInt(1, int(float64(height)*scale))
	}
	thumbnail := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	draw.CatmullRom.Scale(thumbnail, thumbnail.Bounds(), decoded, bounds, draw.Over, nil)
	var jpegBuffer bytes.Buffer
	if err := jpeg.Encode(&jpegBuffer, thumbnail, &jpeg.Options{Quality: 82}); err != nil {
		return width, height, ""
	}
	thumbBody, _, extension := jpegBuffer.Bytes(), "image/jpeg", ".jpg"
	if strings.TrimSpace(s.cfg.ImageTranscoderURL) != "" {
		if transcoded, _, transcodedExtension, err := s.transcodeImageThumbnail(jpegBuffer.Bytes()); err == nil {
			thumbBody, extension = transcoded, transcodedExtension
		} else {
			s.logger.Warn("image transcoder unavailable; keeping JPEG thumbnail", "error", err)
		}
	}
	thumbDirectory := filepath.Join(s.cfg.UploadDir, "generated-thumbnails")
	thumbPath := filepath.Join(thumbDirectory, assetID+"-thumb"+extension)
	if err := s.writeLocalGeneratedFile(ownerID, assetID, "thumbnail", thumbPath, s.absoluteURL("/api/public/v1/assets/"+assetID+"/thumb"), thumbBody); err != nil {
		return width, height, ""
	}
	return width, height, thumbPath
}

func (s *Service) AssetThumbnail(assetID string) (*media.Asset, []byte, error) {
	ctx, cancel := publicMediaContext()
	defer cancel()
	return s.AssetThumbnailContext(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, assetID)
}

// assetWithStorageKey returns a copy that keeps the private storage path for
// internal file lookups; public responses must keep using AssetContent.
func (s *Service) assetWithStorageKey(assetID string) (*media.Asset, []byte, error) {
	s.mu.RLock()
	asset := s.assets[assetID]
	if asset == nil {
		s.mu.RUnlock()
		return nil, nil, apperr.NotFound("素材不存在")
	}
	if asset.Status == "rejected" {
		s.mu.RUnlock()
		return nil, nil, apperr.NotFound("素材审核未通过")
	}
	meta := copyValue(*asset)
	storageKey := asset.StorageKey
	s.mu.RUnlock()
	body, err := s.readStorageKey(storageKey)
	if err != nil {
		return nil, nil, apperr.NotFound("素材文件不存在")
	}
	return &meta, body, nil
}

func (s *Service) Assets(ownerID string) ([]media.Asset, error) {
	if s.mediaStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.mediaStore.LoadOwnedAssets(ctx, ownerID, false)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]media.Asset, 0)
	for _, asset := range s.assets {
		if asset.OwnerID == ownerID && asset.Status != "deleted" {
			item := copyValue(*asset)
			item.Favorited = !s.assetFavorites[asset.ID][ownerID].IsZero()
			result = append(result, item)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result, nil
}

func (s *Service) OrgAssets(actor identity.Actor) []media.Asset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]media.Asset, 0)
	actor, err := s.orgActorLocked(actor, "works.read")
	if err != nil {
		return result
	}
	memberUsers := s.orgVisibleMembersLocked(actor)
	for _, asset := range s.assets {
		if asset == nil || asset.OrganizationID != actor.OrganizationID || !memberUsers[asset.OwnerID] || asset.Status == "rejected" || asset.Status == "deleted" {
			continue
		}
		item := copyValue(*asset)
		if item.OwnerName == "" {
			if owner := s.users[asset.OwnerID]; owner != nil {
				item.OwnerName = owner.Nickname
			}
		}
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) AssetContent(assetID string) (*media.Asset, []byte, error) {
	ctx, cancel := publicMediaContext()
	defer cancel()
	return s.AssetContentContext(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, assetID)
}

func (s *Service) DeleteAsset(ownerID, assetID string) error {
	if s.mediaStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		references, err := s.mediaStore.LoadAssetReferences(ctx, ownerID, assetID)
		if err != nil {
			return apperr.ServiceUnavailable("素材引用暂时无法核对，请稍后重试")
		}
		if len(references) > 0 {
			return apperr.Conflict("素材正在被已保存内容或历史版本引用，不能删除")
		}
	}
	s.mu.Lock()
	asset := s.assets[assetID]
	if asset == nil || asset.OwnerID != ownerID {
		s.mu.Unlock()
		return apperr.NotFound("素材不存在")
	}
	if s.assetReferencedLocked(asset) {
		s.mu.Unlock()
		return apperr.Conflict("素材正在被作品、页面或任务引用，不能删除")
	}
	storageKey := asset.StorageKey
	if s.mediaStore == nil {
		var err error
		if strings.HasPrefix(storageKey, "object:") {
			err = s.deleteStorageKey(storageKey)
		} else {
			err = s.removeUploadFile(storageKey)
		}
		if err != nil {
			s.mu.Unlock()
			return apperr.ServiceUnavailable("文件删除失败，素材记录已保留，请稍后重试")
		}
	}
	delete(s.assets, assetID)
	delete(s.assetFavorites, assetID)
	for moderationID, item := range s.moderation {
		if item.AssetID == assetID {
			delete(s.moderation, moderationID)
		}
	}
	s.mu.Unlock()
	if s.mediaStore != nil {
		s.MarkDirty()
		return nil
	}
	for _, extension := range []string{".avif", ".webp", ".jpg"} {
		_ = s.removeUploadFile(filepath.Join(s.cfg.UploadDir, "generated-thumbnails", asset.ID+"-thumb"+extension))
	}
	return nil
}

func (s *Service) ToggleAssetFavorite(userID, assetID string) (*community.ToggleResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	asset := s.assets[assetID]
	if asset == nil || asset.OwnerID != userID {
		return nil, apperr.NotFound("素材不存在")
	}
	if asset.Status == "rejected" || asset.Status == "deleted" {
		return nil, apperr.BadRequest("该素材当前不可收藏")
	}
	if asset.Kind != media.KindImage && asset.Kind != media.KindVideo {
		return nil, apperr.BadRequest("仅图片和视频素材支持收藏")
	}
	if s.assetFavorites == nil {
		s.assetFavorites = map[string]map[string]time.Time{}
	}
	if s.assetFavorites[assetID] == nil {
		s.assetFavorites[assetID] = map[string]time.Time{}
	}
	active := false
	if _, exists := s.assetFavorites[assetID][userID]; exists {
		delete(s.assetFavorites[assetID], userID)
	} else {
		s.assetFavorites[assetID][userID] = time.Now().UTC()
		active = true
	}
	return &community.ToggleResult{Active: active, Count: int64(len(s.assetFavorites[assetID]))}, nil
}

func (s *Service) FavoriteAssets(userID string) ([]media.Asset, error) {
	if s.mediaStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.mediaStore.LoadOwnedAssets(ctx, userID, true)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]media.Asset, 0)
	for assetID, users := range s.assetFavorites {
		if users[userID].IsZero() {
			continue
		}
		asset := s.assets[assetID]
		if asset == nil || asset.OwnerID != userID || asset.Status == "rejected" || asset.Status == "deleted" {
			continue
		}
		item := copyValue(*asset)
		item.Favorited = true
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result, nil
}

func (s *Service) assetReferencedLocked(asset *media.Asset) bool {
	state := s.mediaStateLocked()
	if payload, err := json.Marshal(state); err != nil {
		return true
	} else if references, err := media.FindSnapshotReferences(payload, *asset); err != nil || len(references) > 0 {
		return true
	}
	// 作品封面、系列封面、发布快照与卡面同样属于引用，遗漏会导致线上图片失效。
	for _, work := range s.works {
		if media.ReferencesURL(work.CoverURL, asset.URL) {
			return true
		}
	}
	for _, series := range s.series {
		if media.ReferencesURL(series.CoverURL, asset.URL) {
			return true
		}
	}
	for _, publication := range s.publications {
		if media.ReferencesURL(publication.CoverURL, asset.URL) || media.ReferencesURL(publication.Pages, asset.URL) {
			return true
		}
	}
	for _, card := range s.cardsByID {
		if media.ReferencesURL(card.ImageURL, asset.URL) {
			return true
		}
	}
	for _, character := range s.characters {
		if media.ReferencesURL([]string{character.ImageURL, character.RefImageURL}, asset.URL) {
			return true
		}
	}
	for _, book := range s.books {
		for _, character := range book.Characters {
			if media.ReferencesURL([]string{character.ImageURL, character.RefImageURL}, asset.URL) {
				return true
			}
		}
	}
	for _, document := range s.documents {
		if media.ReferencesURL(document.Pages, asset.URL) {
			return true
		}
	}
	for _, revisions := range s.revisions {
		for _, revision := range revisions {
			if media.ReferencesURL(revision.Document.Pages, asset.URL) {
				return true
			}
		}
	}
	for _, versions := range s.characterVersions {
		for _, version := range versions {
			if media.ReferencesURL([]string{version.Snapshot.ImageURL, version.Snapshot.RefImageURL}, asset.URL) {
				return true
			}
		}
	}
	for _, video := range s.videos {
		if media.ReferencesURL(video.CoverURL, asset.URL) || media.ReferencesURL(video.Shots, asset.URL) {
			return true
		}
	}
	for _, theme := range s.cardThemes {
		if media.ReferencesURL(theme.CoverURL, asset.URL) {
			return true
		}
	}
	for _, versions := range s.cardThemeVersions {
		for _, version := range versions {
			if media.ReferencesURL(version.Snapshot.CoverURL, asset.URL) {
				return true
			}
		}
	}
	for _, job := range s.jobsByID {
		if media.ReferencesURL(job.Input, asset.URL) || media.ReferencesURL(job.Output, asset.URL) {
			return true
		}
	}
	return false
}

func (s *Service) CreateUploadTicket(ownerID string) (*media.UploadTicket, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, appErr := s.currentUserLocked(ownerID)
	if appErr != nil {
		return nil, appErr
	}
	if err := s.checkUserWriteAllowedLocked(ownerID); err != nil {
		return nil, err
	}
	if err := s.requireGuardianScopeLocked(user, "data_processing", "素材上传与数据处理"); err != nil {
		return nil, err
	}
	return s.uploadTickets.issue(ownerID, s.absoluteURL("/api/v1/media/uploads/ticket")), nil
}

// UploadWithTicket consumes a single-use upload ticket. The ticket is bound to
// the owner and to the declared content type/size, so a leaked URL cannot be
// reused to push arbitrary content after the first upload.
func (s *Service) UploadWithTicket(ownerID, ticketID, signature, filename, contentType string, data []byte) (*media.Asset, error) {
	claim, appErr := s.uploadTickets.consume(ticketID, signature)
	if appErr != nil {
		return nil, appErr
	}
	if claim.OwnerID != ownerID {
		return nil, apperr.Forbidden("上传凭证与当前账号不匹配")
	}
	if claim.MaxBytes > 0 && int64(len(data)) > claim.MaxBytes {
		return nil, apperr.BadRequest(fmt.Sprintf("文件不能超过 %d MB", claim.MaxBytes/(1024*1024)))
	}
	if len(claim.ContentTypes) > 0 {
		allowed := false
		for _, candidate := range claim.ContentTypes {
			if strings.EqualFold(candidate, strings.TrimSpace(strings.Split(contentType, ";")[0])) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, apperr.BadRequest("文件类型与上传凭证不一致")
		}
	}
	return s.UploadAsset(ownerID, filename, contentType, data)
}
