package media

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
)

const (
	ResourceAsset   = "asset"
	ResourceArtwork = "artwork"
	AccessPublic    = "public"
	AccessUser      = "user"
	AccessAdmin     = "admin"
	AccessOrg       = "organization"
)

type AccessPrincipal struct {
	Kind  string
	Actor identity.Actor
}

type StoredResource struct {
	Kind       string
	Asset      Asset
	StorageKey string
	Public     bool
}

type AccessRepository interface {
	LoadMediaResource(context.Context, AccessPrincipal, string, string) (*StoredResource, error)
	LoadOrgMediaAssets(context.Context, identity.Actor) ([]Asset, error)
}

type AccessReference struct {
	Kind           string `json:"kind"`
	ID             string `json:"id"`
	Scope          string `json:"scope"`
	SubjectID      string `json:"subjectId"`
	OrganizationID string `json:"organizationId"`
	OwnerID        string `json:"ownerId"`
	Permission     string `json:"permission"`
	SourceType     string `json:"sourceType"`
	SourceID       string `json:"sourceId"`
}

type AccessProjection struct {
	Resources  []StoredResource
	References []AccessReference
}

type accessSource struct {
	ID                string          `json:"id"`
	WorkID            string          `json:"workId"`
	SeriesID          string          `json:"seriesId"`
	OwnerID           string          `json:"ownerId"`
	UserID            string          `json:"userId"`
	AuthorID          string          `json:"authorId"`
	ReporterID        string          `json:"reporterId"`
	OrganizationID    string          `json:"organizationId"`
	SchoolID          string          `json:"schoolId"`
	Status            string          `json:"status"`
	Role              string          `json:"role"`
	Enabled           bool            `json:"enabled"`
	DeletedAt         *time.Time      `json:"deletedAt"`
	CoverURL          string          `json:"coverUrl"`
	ImageURL          string          `json:"imageUrl"`
	RefImageURL       string          `json:"refImageUrl"`
	AvatarURL         string          `json:"avatarUrl"`
	AuthorAvatar      string          `json:"authorAvatar"`
	PreviewURL        string          `json:"previewUrl"`
	LogoURL           string          `json:"logoUrl"`
	WechatQRCodeURL   string          `json:"wechatQrCodeUrl"`
	CustomerServiceQR string          `json:"customerServiceQr"`
	ShareImageURL     string          `json:"shareImageUrl"`
	Content           string          `json:"content"`
	Live              *accessSource   `json:"live"`
	Images            []string        `json:"images"`
	Evidence          []string        `json:"evidence"`
	ClassIDs          []string        `json:"classIds"`
	TeacherID         string          `json:"teacherId"`
	CourseIDs         []string        `json:"courseIds"`
	ClassID           string          `json:"classId"`
	Document          json.RawMessage `json:"document"`
	Snapshot          json.RawMessage `json:"snapshot"`
	Pages             json.RawMessage `json:"pages"`
	Characters        json.RawMessage `json:"characters"`
	Shots             json.RawMessage `json:"shots"`
	Lessons           json.RawMessage `json:"lessons"`
	Parameters        json.RawMessage `json:"parameters"`
	Output            json.RawMessage `json:"output"`
}

// 访问引用只包含会实际加载的媒体字段；正文里提到地址不授予读取权限。
func sourceMediaValues(value accessSource) []any {
	result := []any{value.CoverURL, value.ImageURL, value.RefImageURL, value.AvatarURL, value.AuthorAvatar, value.PreviewURL,
		value.LogoURL, value.WechatQRCodeURL, value.CustomerServiceQR, value.ShareImageURL, value.Images, value.Evidence}
	if strings.Contains(value.Content, "<") {
		result = append(result, value.Content)
	} else if strings.HasPrefix(strings.TrimSpace(value.Content), "{") || strings.HasPrefix(strings.TrimSpace(value.Content), "[") {
		var content any
		if json.Unmarshal([]byte(value.Content), &content) == nil {
			result = append(result, structuredMediaValues(content)...)
		}
	}
	for _, body := range []json.RawMessage{value.Document, value.Snapshot, value.Pages, value.Characters, value.Shots, value.Lessons, value.Parameters, value.Output} {
		if len(body) == 0 || string(body) == "null" {
			continue
		}
		var decoded any
		if json.Unmarshal(body, &decoded) == nil {
			result = append(result, structuredMediaValues(decoded)...)
		}
	}
	return result
}

func structuredMediaValues(value any) []any {
	result := []any{}
	switch value := value.(type) {
	case []any:
		for _, child := range value {
			result = append(result, structuredMediaValues(child)...)
		}
	case map[string]any:
		for key, child := range value {
			switch key {
			case "src", "background", "audioUrl", "imageUrl", "refImageUrl", "clipUrl", "coverUrl", "videoUrl", "previewUrl", "thumbUrl", "referenceUrl", "maskUrl", "referenceImage", "referenceImageUrl", "url":
				if text, ok := child.(string); ok {
					result = append(result, text)
				}
			case "images", "imageUrls":
				if values, ok := child.([]any); ok {
					for _, value := range values {
						if text, ok := value.(string); ok {
							result = append(result, text)
						}
					}
				}
			case "content":
				if text, ok := child.(string); ok && strings.Contains(text, "<") {
					result = append(result, text)
				}
			default:
				result = append(result, structuredMediaValues(child)...)
			}
		}
	}
	return result
}

func HistoricalMediaValues(value any) []any {
	return structuredMediaValues(value)
}

func AddAccessReferences(projection *AccessProjection, value any, reference AccessReference) {
	for _, resource := range projection.Resources {
		if ReferencesAsset(value, resource.Asset) {
			reference.Kind, reference.ID = resource.Kind, resource.Asset.ID
			projection.References = append(projection.References, reference)
		}
	}
}

func BuildAccessProjection(payload []byte) (*AccessProjection, error) {
	var state map[string]json.RawMessage
	if err := json.Unmarshal(payload, &state); err != nil {
		return nil, errors.New("media access state is invalid")
	}
	collections := map[string]map[string]accessSource{}
	for _, name := range []string{"users", "orgMembers", "classes", "works", "series", "books", "documents", "characters", "publications", "videos", "cardsById", "cardThemes", "jobsById", "articles", "banners", "topics", "activities", "courses", "orgTemplates", "orgExhibitions", "feedbacks", "reports", "presets", "music", "voices", "styles", "printProducts", "printOrders", "organizations"} {
		values := map[string]accessSource{}
		if body := state[name]; len(body) > 0 && string(body) != "null" {
			if err := json.Unmarshal(body, &values); err != nil {
				return nil, errors.New("media access source collection is invalid")
			}
		}
		collections[name] = values
	}
	result := &AccessProjection{Resources: []StoredResource{}, References: []AccessReference{}}
	var assets map[string]struct {
		Asset      Asset  `json:"asset"`
		StorageKey string `json:"storageKey"`
	}
	if body := state["assets"]; len(body) > 0 && string(body) != "null" {
		if err := json.Unmarshal(body, &assets); err != nil {
			return nil, err
		}
	}
	for _, id := range accessIDs(assets) {
		value := assets[id]
		if value.Asset.ID != id || value.Asset.OwnerID == "" {
			return nil, errors.New("media access resource ownership is invalid")
		}
		result.Resources = append(result.Resources, StoredResource{Kind: ResourceAsset, Asset: value.Asset, StorageKey: value.StorageKey})
	}
	var artworks map[string]struct {
		ID             string    `json:"id"`
		OwnerID        string    `json:"ownerId"`
		OrganizationID string    `json:"organizationId"`
		URL            string    `json:"url"`
		MimeType       string    `json:"mimeType"`
		Hash           string    `json:"hash"`
		Size           int64     `json:"size"`
		CreatedAt      time.Time `json:"createdAt"`
	}
	if body := state["artworks"]; len(body) > 0 && string(body) != "null" {
		if err := json.Unmarshal(body, &artworks); err != nil {
			return nil, err
		}
	}
	for _, id := range accessIDs(artworks) {
		value := artworks[id]
		if value.ID != id {
			return nil, errors.New("generated artwork identity is invalid")
		}
		result.Resources = append(result.Resources, StoredResource{Kind: ResourceArtwork, Asset: Asset{ID: id, OwnerID: value.OwnerID, OrganizationID: value.OrganizationID, Name: "starpage-" + id + ".svg", URL: value.URL, MimeType: value.MimeType, Hash: value.Hash, Size: value.Size, Status: "ready", CreatedAt: value.CreatedAt}, StorageKey: "state/artworks/" + id + ".svg"})
	}
	seen := map[AccessReference]bool{}
	add := func(value any, ref AccessReference) {
		for _, resource := range result.Resources {
			if !ReferencesAsset(value, resource.Asset) {
				continue
			}
			ref.Kind, ref.ID = resource.Kind, resource.Asset.ID
			if !seen[ref] {
				seen[ref] = true
				result.References = append(result.References, ref)
			}
		}
	}
	for _, resource := range result.Resources {
		if resource.Asset.OwnerID != "" {
			ref := AccessReference{Kind: resource.Kind, ID: resource.Asset.ID, Scope: AccessUser, SubjectID: resource.Asset.OwnerID, OwnerID: resource.Asset.OwnerID, SourceType: "resource", SourceID: resource.Asset.ID}
			seen[ref] = true
			result.References = append(result.References, ref)
		}
		if resource.Kind == ResourceAsset {
			ref := AccessReference{Kind: resource.Kind, ID: resource.Asset.ID, Scope: AccessAdmin, Permission: "works.preview", SourceType: "assets", SourceID: resource.Asset.ID}
			seen[ref] = true
			result.References = append(result.References, ref)
			if resource.Asset.OrganizationID != "" {
				ref.Scope, ref.OrganizationID, ref.OwnerID, ref.Permission = AccessOrg, resource.Asset.OrganizationID, resource.Asset.OwnerID, "works.read"
				seen[ref] = true
				result.References = append(result.References, ref)
			}
		}
	}
	ownerRef := func(collection, id, owner, permission string, value any) {
		add(value, AccessReference{Scope: AccessAdmin, Permission: permission, SourceType: collection, SourceID: id})
		if owner == "" {
			return
		}
		add(value, AccessReference{Scope: AccessUser, SubjectID: owner, OwnerID: owner, SourceType: collection, SourceID: id})
		if user := collections["users"][owner]; user.OrganizationID != "" {
			add(value, AccessReference{Scope: AccessOrg, OrganizationID: user.OrganizationID, OwnerID: owner, Permission: "works.read", SourceType: collection, SourceID: id})
		}
	}
	for _, name := range []string{"works", "series", "books", "documents", "characters", "videos", "cardsById", "jobsById", "printOrders"} {
		for _, id := range accessIDs(collections[name]) {
			value := collections[name][id]
			if value.DeletedAt != nil {
				continue
			}
			owner := value.OwnerID
			if owner == "" && value.WorkID != "" {
				owner = collections["works"][value.WorkID].OwnerID
			}
			permission := "works.preview"
			if name == "jobsById" {
				permission = "jobs.read"
			}
			if name == "printOrders" {
				owner, permission = value.UserID, "billing.read"
			}
			ownerRef(name, id, owner, permission, sourceMediaValues(value))
		}
	}
	for _, name := range []string{"revisions", "characterVersions", "cardThemeVersions"} {
		var groups map[string][]accessSource
		if body := state[name]; len(body) == 0 || string(body) == "null" {
			continue
		} else if err := json.Unmarshal(body, &groups); err != nil {
			return nil, err
		}
		for _, parent := range accessIDs(groups) {
			for _, value := range groups[parent] {
				if name == "cardThemeVersions" {
					add(sourceMediaValues(value), AccessReference{Scope: AccessAdmin, Permission: "ai.read", SourceType: name, SourceID: value.ID})
					continue
				}
				owner := collections["works"][parent].OwnerID
				if name == "characterVersions" {
					owner = collections["characters"][parent].OwnerID
				}
				ownerRef(name, value.ID, owner, "works.preview", sourceMediaValues(value))
			}
		}
	}
	for _, id := range accessIDs(collections["publications"]) {
		value := collections["publications"][id]
		work, exists := collections["works"][value.WorkID]
		ownerRef("publications", id, value.AuthorID, "works.preview", sourceMediaValues(value))
		if exists && work.OwnerID == value.AuthorID && work.DeletedAt == nil && value.Status == "published" {
			add(sourceMediaValues(value), AccessReference{Scope: AccessPublic, OwnerID: value.AuthorID, SourceType: "publications", SourceID: id})
		}
	}
	for _, id := range accessIDs(collections["series"]) {
		value := collections["series"][id]
		if value.Status != "published" {
			continue
		}
		for _, publication := range collections["publications"] {
			work, exists := collections["works"][publication.WorkID]
			if exists && work.DeletedAt == nil && work.OwnerID == value.OwnerID &&
				publication.SeriesID == id && publication.AuthorID == value.OwnerID && publication.Status == "published" {
				add([]any{value.CoverURL}, AccessReference{Scope: AccessPublic, OwnerID: value.OwnerID, SourceType: "series", SourceID: id})
				break
			}
		}
	}
	for _, name := range []string{"articles", "banners", "topics", "activities", "courses", "cardThemes", "presets", "music", "voices", "styles", "printProducts"} {
		for _, id := range accessIDs(collections[name]) {
			value := collections[name][id]
			permission := "cms.read"
			public := value.Status == "published"
			switch name {
			case "banners", "topics":
				public = value.Enabled
			case "cardThemes", "presets", "music", "voices", "styles":
				permission, public = "ai.read", value.Enabled
			case "printProducts":
				permission, public = "billing.read", value.Enabled
			case "courses":
				permission, public = "courses.read", value.Status == "published" && value.SchoolID == ""
			}
			values := sourceMediaValues(value)
			add(values, AccessReference{Scope: AccessAdmin, Permission: permission, SourceType: name, SourceID: id})
			// 文章分稿后，编辑稿只供后台预览，公开授权仅取仍在线的封面与正文。
			if name == "articles" && !public && value.Live != nil && value.Live.Status == "published" && value.Live.ID == id {
				values = sourceMediaValues(*value.Live)
				public = true
			}
			if public {
				add(values, AccessReference{Scope: AccessPublic, SourceType: name, SourceID: id})
			}
			if name == "courses" && value.SchoolID != "" {
				add(values, AccessReference{Scope: AccessOrg, OrganizationID: value.SchoolID, Permission: "courses.read", SourceType: name, SourceID: id})
			}
		}
	}
	for _, id := range accessIDs(collections["orgMembers"]) {
		member := collections["orgMembers"][id]
		user := collections["users"][member.UserID]
		if member.Status != identity.StatusActive || user.Status != identity.StatusActive || user.OrganizationID != member.OrganizationID || user.Role != member.Role {
			continue
		}
		classIDs := append([]string(nil), member.ClassIDs...)
		if member.Role == "teacher" {
			for _, classID := range accessIDs(collections["classes"]) {
				if collections["classes"][classID].OrganizationID == member.OrganizationID && collections["classes"][classID].TeacherID == member.UserID {
					classIDs = append(classIDs, classID)
				}
			}
		}
		seenClasses := map[string]bool{}
		for _, classID := range classIDs {
			if seenClasses[classID] {
				continue
			}
			seenClasses[classID] = true
			class := collections["classes"][classID]
			if class.OrganizationID != member.OrganizationID {
				continue
			}
			for _, courseID := range class.CourseIDs {
				course := collections["courses"][courseID]
				if course.Status != "published" || (course.SchoolID != "" && course.SchoolID != member.OrganizationID) {
					continue
				}
				add(sourceMediaValues(course), AccessReference{Scope: AccessUser, SubjectID: member.UserID, OrganizationID: member.OrganizationID, SourceType: "courses", SourceID: courseID})
			}
		}
	}
	for _, name := range []string{"feedbacks", "reports"} {
		for _, id := range accessIDs(collections[name]) {
			value := collections[name][id]
			owner, permission := value.UserID, "cms.read"
			if name == "reports" {
				owner, permission = value.ReporterID, "reports.read"
			}
			add(sourceMediaValues(value), AccessReference{Scope: AccessAdmin, Permission: permission, SourceType: name, SourceID: id})
			if owner != "" {
				add(sourceMediaValues(value), AccessReference{Scope: AccessUser, SubjectID: owner, OwnerID: owner, SourceType: name, SourceID: id})
			}
		}
	}
	for _, name := range []string{"orgTemplates", "orgExhibitions"} {
		for _, id := range accessIDs(collections[name]) {
			value := collections[name][id]
			permission := "courses.read"
			if name == "orgExhibitions" {
				permission = "works.read"
			}
			add(sourceMediaValues(value), AccessReference{Scope: AccessOrg, OrganizationID: value.OrganizationID, Permission: permission, SourceType: name, SourceID: id})
		}
	}
	for _, id := range accessIDs(collections["users"]) {
		value := collections["users"][id]
		ownerRef("users", id, id, "users.read", []any{value.AvatarURL})
	}
	for _, body := range []json.RawMessage{state["settings"]} {
		if len(body) == 0 || string(body) == "null" {
			continue
		}
		var value accessSource
		if err := json.Unmarshal(body, &value); err != nil {
			return nil, err
		}
		add(sourceMediaValues(value), AccessReference{Scope: AccessPublic, SourceType: "settings", SourceID: "public"})
	}
	return result, nil
}

func accessIDs[T any](values map[string]T) []string {
	result := make([]string, 0, len(values))
	for id := range values {
		result = append(result, id)
	}
	sort.Strings(result)
	return result
}
