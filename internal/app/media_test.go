package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/video"
)

func mediaFixture(t *testing.T) (*Service, *media.Asset) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test-image.png")
	if err := os.WriteFile(path, []byte("test file"), 0o600); err != nil {
		t.Fatal(err)
	}
	asset := &media.Asset{ID: "asset-test", OwnerID: "owner-test", OrganizationID: "org-one", URL: "https://assets.example.invalid/api/public/v1/assets/asset-test/content", Kind: media.KindImage, Status: "ready", StorageKey: path}
	s := &Service{assets: map[string]*media.Asset{asset.ID: asset}, assetFavorites: map[string]map[string]time.Time{asset.ID: {asset.OwnerID: time.Now()}}, moderation: map[string]*admin.ModerationItem{"review": {AssetID: asset.ID}}}
	s.cfg.UploadDir = dir
	return s, asset
}

func TestDeleteAssetProtectsHistoricalAndNestedReferences(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*Service, *media.Asset)
	}{
		{"draft-props", func(s *Service, a *media.Asset) {
			s.documents = map[string]*editor.Document{"work": {Pages: []editor.Page{{Objects: []editor.CanvasObject{{Props: map[string]any{"src": a.URL + "?size=original"}}}}}}}
		}},
		{"historical-page", func(s *Service, a *media.Asset) {
			s.revisions = map[string][]*editor.Revision{"work": {{Document: editor.Document{Pages: []editor.Page{{Background: a.URL}}}}}}
		}},
		{"video-clip", func(s *Service, a *media.Asset) {
			s.videos = map[string]*video.Project{"video": {Shots: []video.Shot{{ClipURL: a.URL}}}}
		}},
		{"character-reference", func(s *Service, a *media.Asset) {
			s.characters = map[string]*content.LibraryCharacter{"character": {RefImageURL: a.URL}}
		}},
		{"historical-character", func(s *Service, a *media.Asset) {
			s.characterVersions = map[string][]*content.CharacterVersion{"character": {{Snapshot: content.LibraryCharacter{ImageURL: a.URL}}}}
		}},
		{"historical-card-theme", func(s *Service, a *media.Asset) {
			s.cardThemeVersions = map[string][]*cards.ThemeVersion{"theme": {{Snapshot: cards.Theme{CoverURL: a.URL}}}}
		}},
		{"nested-job-input", func(s *Service, a *media.Asset) {
			s.jobsByID = map[string]*ai.Job{"job": {Status: ai.JobQueued, Input: map[string]any{"parameters": map[string]any{"references": []string{a.URL}}}}}
		}},
		{"completed-job-output", func(s *Service, a *media.Asset) {
			s.jobsByID = map[string]*ai.Job{"job": {Status: ai.JobSucceeded, Output: map[string]any{"images": []string{a.URL}}}}
		}},
		{"recycled-work", func(s *Service, a *media.Asset) {
			now := time.Now()
			s.works = map[string]*content.Work{"work": {CoverURL: a.URL, DeletedAt: &now}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, asset := mediaFixture(t)
			tc.setup(s, asset)
			err := s.DeleteAsset(asset.OwnerID, asset.ID)
			var business *apperr.Error
			if !errors.As(err, &business) || business.Status != 409 {
				t.Fatalf("未阻止删除引用素材: %v", err)
			}
			if s.assets[asset.ID] == nil || len(s.assetFavorites[asset.ID]) != 1 || len(s.moderation) != 1 {
				t.Fatal("失败修改了元信息或收藏")
			}
			if _, err := os.Stat(asset.StorageKey); err != nil {
				t.Fatal("被引用文件遭删除", err)
			}
		})
	}
}

func TestDeleteAssetChecksOwnershipAndAllowsUnreferencedFile(t *testing.T) {
	s, asset := mediaFixture(t)
	if err := s.DeleteAsset("other-owner", asset.ID); err == nil {
		t.Fatal("允许越权删除")
	}
	if _, err := os.Stat(asset.StorageKey); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAsset(asset.OwnerID, asset.ID); err != nil {
		t.Fatal(err)
	}
	if s.assets[asset.ID] != nil || len(s.assetFavorites) != 0 || len(s.moderation) != 0 {
		t.Fatal("素材关联记录未删除")
	}
	if _, err := os.Stat(asset.StorageKey); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("未删除未引用文件")
	}
}

func TestOrgAssetsRequiresAssetTenantAndMembership(t *testing.T) {
	s, asset := mediaFixture(t)
	s.orgMembers = map[string]*identity.OrgMember{"member": {UserID: asset.OwnerID, OrganizationID: "org-two", Role: identity.RoleTeacher, Status: identity.StatusActive}}
	s.users = map[string]*identity.User{asset.OwnerID: {ID: asset.OwnerID, OrganizationID: "org-two", Role: identity.RoleTeacher, Status: identity.StatusActive}}
	s.organizations = map[string]*identity.Organization{"org-two": {ID: "org-two", Status: identity.StatusActive}}
	s.orgAdmins = map[string]*identity.OrgAdmin{"principal": {ID: "principal", OrganizationID: "org-two", Role: "org_admin", Status: identity.StatusActive}}
	actor := identity.Actor{OrganizationID: "org-two", AdminID: "principal"}
	if got := s.OrgAssets(actor); len(got) != 0 {
		t.Fatal("转校后的成员暴露了旧机构素材")
	}
	asset.OrganizationID = "org-two"
	if got := s.OrgAssets(actor); len(got) != 1 {
		t.Fatal("本机构素材未返回")
	}
}
