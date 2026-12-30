package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) mediaResourceContext(ctx context.Context, principal media.AccessPrincipal, kind, id string) (*media.StoredResource, error) {
	s.mu.RLock()
	repository := s.mediaAccessStore
	s.mu.RUnlock()
	if repository != nil {
		value, err := repository.LoadMediaResource(ctx, principal, kind, id)
		return value, repositoryReadError(err)
	}
	s.mu.RLock()
	state := s.mediaStateLocked()
	payload, err := json.Marshal(state)
	if err != nil {
		s.mu.RUnlock()
		return nil, apperr.ServiceUnavailable("媒体访问范围暂时无法核对")
	}
	actor := principal.Actor
	visibleMembers := map[string]bool{}
	switch principal.Kind {
	case media.AccessUser:
		if _, userErr := s.currentUserLocked(actor.UserID); userErr != nil {
			err = userErr
		}
	case media.AccessAdmin:
		account := s.admins[actor.AdminID]
		if account == nil || account.Status != identity.StatusActive || actor.OrganizationID != "" {
			err = apperr.Forbidden("平台管理员不可用")
		} else {
			actor.Role = account.Role
		}
	case media.AccessOrg:
		actor, err = s.orgActorLocked(actor, "")
		if err == nil {
			visibleMembers = s.orgVisibleMembersLocked(actor)
		}
	}
	s.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	projection, err := media.BuildAccessProjection(payload)
	if err != nil {
		return nil, apperr.ServiceUnavailable("媒体访问范围暂时无法核对")
	}
	var value *media.StoredResource
	for _, resource := range projection.Resources {
		if resource.Kind == kind && resource.Asset.ID == id && resource.Asset.Status != "rejected" && resource.Asset.Status != "deleted" {
			copy := resource
			value = &copy
			break
		}
	}
	if value == nil {
		return nil, apperr.NotFound("媒体不存在或当前无读取权限")
	}
	allowed := false
	for _, ref := range projection.References {
		if ref.Kind != kind || ref.ID != id {
			continue
		}
		if ref.Scope == media.AccessPublic && value.Asset.Status == "ready" {
			value.Public, allowed = true, true
		}
		switch principal.Kind {
		case media.AccessUser:
			allowed = allowed || ref.Scope == media.AccessUser && ref.SubjectID == actor.UserID && (value.Asset.OwnerID == actor.UserID || ref.SourceType == "courses" || value.Kind == media.ResourceArtwork && value.Asset.OwnerID == "")
		case media.AccessAdmin:
			allowed = allowed || ref.Scope == media.AccessAdmin && identity.HasAdminPermission(actor.Role, ref.Permission)
		case media.AccessOrg:
			ownedScope := value.Asset.OrganizationID == actor.OrganizationID || value.Asset.OrganizationID == "" && (value.Kind == media.ResourceArtwork || ref.SourceType == "courses")
			wide := identity.OrgRoleCanManage(actor.Role) || ref.SourceType == "orgExhibitions"
			if ref.SourceType == "orgTemplates" {
				s.mu.RLock()
				template := s.orgTemplates[ref.SourceID]
				wide = wide || template != nil && template.OrganizationID == actor.OrganizationID && template.Status == "published"
				s.mu.RUnlock()
			}
			allowed = allowed || ownedScope && ref.Scope == media.AccessOrg && ref.OrganizationID == actor.OrganizationID && identity.HasOrgPermission(actor.Role, ref.Permission) && (ref.OwnerID != "" && visibleMembers[ref.OwnerID] || ref.OwnerID == "" && wide)
			allowed = allowed || ref.Scope == media.AccessUser && actor.UserID != "" && ref.SubjectID == actor.UserID
		}
	}
	if !allowed {
		return nil, apperr.NotFound("媒体不存在或当前无读取权限")
	}
	return value, nil
}

func (s *Service) mediaReferencesLocked() ([]media.AccessReference, error) {
	body, err := json.Marshal(s.mediaStateLocked())
	if err != nil {
		return nil, err
	}
	projection, err := media.BuildAccessProjection(body)
	if err != nil {
		return nil, err
	}
	return projection.References, nil
}

func (s *Service) mediaPubliclyReferencedLocked(kind, resourceID string) bool {
	refs, err := s.mediaReferencesLocked()
	if err != nil {
		return false
	}
	for _, ref := range refs {
		if ref.Kind == kind && ref.ID == resourceID && ref.Scope == media.AccessPublic {
			return true
		}
	}
	return false
}

// 已批准的快照可以继续展示，但只有素材作者的公开引用和有效公共目录可以授权再次发布。
func (s *Service) ensurePublicMediaLocked(ownerID string, values []any) error {
	type resource struct{ kind, id string }
	borrowed := make(map[resource]string)
	for _, asset := range s.assets {
		if !media.ReferencesAsset(values, *asset) {
			continue
		}
		if asset.OwnerID != ownerID {
			if asset.Status != "ready" {
				return apperr.Forbidden("作品包含无权公开的私有素材，请重新选择素材")
			}
			borrowed[resource{media.ResourceAsset, asset.ID}] = asset.OwnerID
			continue
		}
		switch asset.Status {
		case "ready":
		case "pending":
			return apperr.Conflict("素材《" + asset.Name + "》仍在内容审核中，审核通过后才能公开发布")
		case "rejected":
			return apperr.Conflict("素材《" + asset.Name + "》审核未通过，请替换后再发布")
		case "deleted":
			return apperr.Conflict("素材《" + asset.Name + "》已删除，请替换后再发布")
		default:
			return apperr.Conflict("请核对素材审核状态后再发布")
		}
	}
	for id, artwork := range s.artworks {
		if artwork.OwnerID != ownerID && media.ReferencesAsset(values, media.Asset{ID: id, URL: s.generatedURL(id)}) {
			borrowed[resource{media.ResourceArtwork, id}] = artwork.OwnerID
		}
	}
	if len(borrowed) == 0 {
		return nil
	}
	refs, err := s.mediaReferencesLocked()
	if err != nil {
		return apperr.ServiceUnavailable("媒体公开来源暂时无法核对")
	}
	for _, ref := range refs {
		if ref.Scope != media.AccessPublic {
			continue
		}
		key := resource{ref.Kind, ref.ID}
		if ref.SourceType == "publications" || ref.SourceType == "series" {
			if ref.OwnerID == "" || ref.OwnerID != borrowed[key] {
				continue
			}
		}
		delete(borrowed, key)
	}
	if len(borrowed) > 0 {
		return apperr.Forbidden("素材当前未公开，请更换素材后重新发布")
	}
	return nil
}

func (s *Service) AssetContentContext(ctx context.Context, principal media.AccessPrincipal, assetID string) (*media.Asset, []byte, error) {
	resource, err := s.mediaResourceContext(ctx, principal, media.ResourceAsset, assetID)
	if err != nil {
		return nil, nil, err
	}
	body, err := s.readStorageKey(resource.StorageKey)
	if err != nil {
		return nil, nil, apperr.NotFound("素材文件不存在")
	}
	if !mediaBytesMatch(resource.Asset, body) {
		return nil, nil, apperr.ServiceUnavailable("素材文件完整性核验失败")
	}
	if _, err := s.mediaResourceContext(ctx, principal, media.ResourceAsset, assetID); err != nil {
		return nil, nil, err
	}
	return &resource.Asset, body, nil
}

func (s *Service) AssetThumbnailContext(ctx context.Context, principal media.AccessPrincipal, assetID string) (*media.Asset, []byte, error) {
	resource, err := s.mediaResourceContext(ctx, principal, media.ResourceAsset, assetID)
	if err != nil {
		return nil, nil, err
	}
	if resource.Asset.ThumbURL == "" || !safeStateFileID(assetID) {
		return nil, nil, apperr.NotFound("该素材没有缩略图")
	}
	for _, extension := range []string{".avif", ".webp", ".jpg"} {
		key := filepath.Join(s.cfg.UploadDir, "generated-thumbnails", assetID+"-thumb"+extension)
		body, err := s.readUploadFile(key, 16<<20)
		if err != nil {
			continue
		}
		if _, err := s.mediaResourceContext(ctx, principal, media.ResourceAsset, assetID); err != nil {
			return nil, nil, err
		}
		resource.Asset.MimeType = map[string]string{".avif": "image/avif", ".webp": "image/webp", ".jpg": "image/jpeg"}[extension]
		resource.Asset.Size = int64(len(body))
		return &resource.Asset, body, nil
	}
	return nil, nil, apperr.NotFound("缩略图不存在")
}

func (s *Service) ArtworkContext(ctx context.Context, principal media.AccessPrincipal, id string) (*media.Asset, []byte, error) {
	if !safeStateFileID(id) {
		return nil, nil, apperr.NotFound("图片不存在")
	}
	resource, err := s.mediaResourceContext(ctx, principal, media.ResourceArtwork, id)
	if err != nil {
		return nil, nil, err
	}
	var body []byte
	if s.mediaAccessStore != nil {
		body, err = s.readUploadFile(filepath.Join(s.cfg.UploadDir, filepath.FromSlash(resource.StorageKey)), 16<<20)
	} else {
		s.mu.RLock()
		if value := s.artworks[id]; value != nil {
			body = append([]byte(nil), value.Body...)
		}
		s.mu.RUnlock()
	}
	if err != nil || len(body) == 0 {
		return nil, nil, apperr.NotFound("图片文件不存在")
	}
	if !mediaBytesMatch(resource.Asset, body) {
		return nil, nil, apperr.ServiceUnavailable("图片文件完整性核验失败")
	}
	if _, err := s.mediaResourceContext(ctx, principal, media.ResourceArtwork, id); err != nil {
		return nil, nil, err
	}
	return &resource.Asset, body, nil
}

func mediaBytesMatch(asset media.Asset, body []byte) bool {
	if asset.Size > 0 && int64(len(body)) != asset.Size {
		return false
	}
	if asset.Hash != "" {
		digest := sha256.Sum256(body)
		return hex.EncodeToString(digest[:]) == asset.Hash
	}
	return true
}

func (s *Service) OrgAssetsContext(ctx context.Context, actor identity.Actor) ([]media.Asset, error) {
	if s.mediaAccessStore == nil {
		return s.OrgAssets(actor), nil
	}
	values, err := s.mediaAccessStore.LoadOrgMediaAssets(ctx, actor)
	if err != nil {
		return nil, repositoryReadError(err)
	}
	sort.Slice(values, func(i, j int) bool {
		if values[i].CreatedAt.Equal(values[j].CreatedAt) {
			return values[i].ID < values[j].ID
		}
		return values[i].CreatedAt.After(values[j].CreatedAt)
	})
	return values, nil
}

func publicMediaContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}
