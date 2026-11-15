package app

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type AdminTagInput struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Color    string `json:"color"`
	Enabled  bool   `json:"enabled"`
	Sort     int    `json:"sort"`
}

func (s *Service) AdminTags() []admin.TagDefinition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]admin.TagDefinition, 0, len(s.tags))
	for _, tag := range s.tags {
		item := copyValue(*tag)
		item.UsageCount = s.tagUsageLocked(tag.Name)
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Category != result[j].Category {
			return result[i].Category < result[j].Category
		}
		if result[i].Sort != result[j].Sort {
			return result[i].Sort < result[j].Sort
		}
		return result[i].Name < result[j].Name
	})
	return result
}

func (s *Service) UpsertAdminTag(actor identity.Actor, tagID string, input AdminTagInput) (*admin.TagDefinition, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 20 {
		return nil, apperr.BadRequest("标签名称需为 1-20 个字符")
	}
	category := strings.TrimSpace(input.Category)
	if len([]rune(category)) > 20 {
		return nil, apperr.BadRequest("标签分类最多 20 个字符")
	}
	if category == "" {
		category = "主题"
	}
	color := strings.TrimSpace(input.Color)
	if color == "" {
		color = "#6D4C91"
	}
	if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(color) {
		return nil, apperr.BadRequest("标签颜色需为 #RRGGBB")
	}
	if input.Sort < 0 || input.Sort > 9999 {
		return nil, apperr.BadRequest("标签排序需为 0–9999")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	tag := s.tags[tagID]
	if tagID != "" && tag == nil {
		return nil, apperr.NotFound("标签不存在")
	}
	for _, candidate := range s.tags {
		if candidate.ID != tagID && strings.EqualFold(candidate.Name, name) {
			return nil, apperr.Conflict("标签名称已存在")
		}
	}
	now := time.Now().UTC()
	action := "admin.tag.update"
	before := map[string]any{}
	oldName := ""
	if tag == nil {
		tag = &admin.TagDefinition{ID: idgen.New("tag"), CreatedAt: now}
		action = "admin.tag.create"
	} else {
		oldName = tag.Name
		before = map[string]any{"name": tag.Name, "category": tag.Category, "enabled": tag.Enabled}
	}
	tag.Name = name
	tag.Category = category
	tag.Color = strings.ToUpper(color)
	tag.Enabled = input.Enabled
	tag.Sort = input.Sort
	tag.UpdatedAt = now
	s.tags[tag.ID] = tag
	renamed := 0
	if oldName != "" && oldName != name {
		for _, work := range s.works {
			if !containsString(work.Tags, oldName) {
				continue
			}
			work.Tags = replaceString(work.Tags, oldName, name)
			work.UpdatedAt = now
			renamed++
		}
		for _, series := range s.series {
			if containsString(series.Tags, oldName) {
				series.Tags = replaceString(series.Tags, oldName, name)
				series.UpdatedAt = now
			}
		}
	}
	tag.UsageCount = s.tagUsageLocked(tag.Name)
	s.auditChangeLocked(actor, action, "tag", tag.ID,
		fmt.Sprintf("保存标签《%s》，重命名传播 %d 部作品", tag.Name, renamed),
		before, map[string]any{"name": tag.Name, "category": tag.Category, "enabled": tag.Enabled, "sort": tag.Sort})
	s.markDirtyLocked()
	result := copyValue(*tag)
	return &result, nil
}

func (s *Service) DeleteAdminTag(actor identity.Actor, tagID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return err
	}
	tag := s.tags[tagID]
	if tag == nil {
		return apperr.NotFound("标签不存在")
	}
	if usage := s.tagUsageLocked(tag.Name); usage > 0 {
		return apperr.Conflict(fmt.Sprintf("标签仍被 %d 部作品使用，请先停用或改名", usage))
	}
	for _, series := range s.series {
		if containsString(series.Tags, tag.Name) {
			return apperr.Conflict("标签仍被系列使用，请先停用或修改引用")
		}
	}
	delete(s.tags, tagID)
	s.auditLocked(actor, "admin.tag.delete", "tag", tagID, "删除标签《"+tag.Name+"》")
	s.markDirtyLocked()
	return nil
}

func (s *Service) AdminTagSuggestedWorks(tagID string, limit int) ([]content.Work, error) {
	if limit <= 0 || limit > 30 {
		limit = 8
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	tag := s.tags[tagID]
	if tag == nil {
		return nil, apperr.NotFound("标签不存在")
	}
	result := make([]content.Work, 0)
	publications := s.latestPublicationsLocked()
	for _, work := range s.works {
		publication := publications[work.ID]
		if work.DeletedAt != nil || publication == nil || publication.AuthorID != work.OwnerID || !containsString(work.Tags, tag.Name) {
			continue
		}
		item := copyValue(*work)
		item.Status = content.StatusPublished
		item.LikeCount, item.FavoriteCount, item.ViewCount = publication.LikeCount, publication.FavoriteCount, publication.ViewCount
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool {
		left := result[i].LikeCount*3 + result[i].FavoriteCount*4 + result[i].ViewCount
		right := result[j].LikeCount*3 + result[j].FavoriteCount*4 + result[j].ViewCount
		if left != right {
			return left > right
		}
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func (s *Service) tagUsageLocked(name string) int {
	count := 0
	for _, work := range s.works {
		if work.DeletedAt == nil && containsString(work.Tags, name) {
			count++
		}
	}
	return count
}

func replaceString(values []string, oldValue, newValue string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if value == oldValue {
			value = newValue
		}
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func (s *Service) seedTags(now time.Time) {
	colors := []string{"#6D4C91", "#2D6A4F", "#B56576", "#8B6B27", "#466B8B", "#A65A55"}
	for _, work := range s.works {
		for _, name := range work.Tags {
			if strings.TrimSpace(name) == "" {
				continue
			}
			exists := false
			for _, tag := range s.tags {
				if tag.Name == name {
					exists = true
					break
				}
			}
			if exists {
				continue
			}
			tag := &admin.TagDefinition{
				ID: idgen.New("tag"), Name: name, Category: tagCategory(name),
				Color: colors[len(s.tags)%len(colors)], Enabled: true,
				Sort: len(s.tags), CreatedAt: now, UpdatedAt: now,
			}
			s.tags[tag.ID] = tag
		}
	}
}

func tagCategory(name string) string {
	switch {
	case containsAny([]string{name}, "儿童", "亲子", "成长", "家庭"):
		return "儿童与成长"
	case containsAny([]string{name}, "自然", "科学", "探索"):
		return "科学与自然"
	case containsAny([]string{name}, "奇幻", "想象", "诗意"):
		return "想象与艺术"
	case containsAny([]string{name}, "友谊", "勇气", "情感"):
		return "情感与关系"
	default:
		return "生活与文化"
	}
}
