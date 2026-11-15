package app

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/hhhh-wang/starpage/internal/editor"
)

type renderedPage struct {
	Image  image.Image
	Width  int
	Height int
}

type exportBrand struct {
	Name  string
	Color color.RGBA
}

func (s *Service) validateExportEntitlementLocked(ownerID string, parameters map[string]any) error {
	format := strings.ToLower(stringParameter(parameters, "format", "pdf"))
	resolution := strings.ToLower(stringParameter(parameters, "resolution", "1080p"))
	_, plan := s.activeSubscriptionLocked(ownerID)
	level := 0
	if plan != nil {
		level = plan.Level
	}
	switch format {
	case "pdf", "png":
	case "ppt", "saddle":
		if level < 2 {
			return fmt.Errorf("PPT 与骑马钉导出需要畅享版或更高会员权益")
		}
	case "capcut":
		if level < 3 {
			return fmt.Errorf("剪映草稿导出需要全能版会员权益")
		}
	default:
		return fmt.Errorf("暂不支持导出格式：%s", format)
	}
	if resolution == "4k" && level < 3 {
		return fmt.Errorf("4K 导出需要全能版会员权益")
	}
	return editor.ValidateRenderOptions(editor.RenderOptions{Format: format, Resolution: resolution, IncludeAudio: boolParameter(parameters, "includeAudio", false)})
}

func (s *Service) exportBrandLocked(ownerID string) exportBrand {
	user := s.users[ownerID]
	if user == nil || user.OrganizationID == "" {
		return exportBrand{}
	}
	organization := s.organizations[user.OrganizationID]
	if organization == nil || organization.Status != "active" {
		return exportBrand{}
	}
	return exportBrand{Name: organization.Name, Color: parseExportColor(organization.BrandColor)}
}

func parseExportColor(value string) color.RGBA {
	var parsed uint32
	value = strings.TrimPrefix(strings.TrimSpace(value), "#")
	if len(value) == 6 {
		if _, err := fmt.Sscanf(value, "%06x", &parsed); err == nil {
			return color.RGBA{R: byte(parsed >> 16), G: byte(parsed >> 8), B: byte(parsed), A: 255}
		}
	}
	return color.RGBA{R: 112, G: 72, B: 246, A: 255}
}

func boolParameter(values map[string]any, key string, fallback bool) bool {
	if value, ok := values[key].(bool); ok {
		return value
	}
	return fallback
}

func safeFilename(title string) string {
	title = strings.TrimSpace(strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-").Replace(title))
	if title == "" {
		title = "starpage-export"
	}
	if len([]rune(title)) > 60 {
		title = string([]rune(title)[:60])
	}
	return title
}
